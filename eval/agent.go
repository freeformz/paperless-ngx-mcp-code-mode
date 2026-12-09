package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

// mcpName is what every server is called in the agent's MCP config, so
// tool names don't give away which server is behind them.
const mcpName = "paperless"

// AgentRun is one agent invocation.
type AgentRun struct {
	Agent    Agent
	Prompt   string
	WorkDir  string
	Command  []string          // the MCP server's command line
	Env      map[string]string // the MCP server's environment
	MaxTurns int
	// Transcript receives the CLI's raw JSON events.
	Transcript io.Writer
}

// Metrics are what a run cost, from the CLI's own events.
type Metrics struct {
	// InputTokens counts every input token the model processed, cached or
	// not; CachedInputTokens is the part read from the prompt cache.
	InputTokens       int64   `json:"input_tokens"`
	CachedInputTokens int64   `json:"cached_input_tokens"`
	OutputTokens      int64   `json:"output_tokens"`
	CostUSD           float64 `json:"cost_usd,omitempty"`
	// ToolCalls are calls to the MCP server; OtherToolCalls are anything
	// else the CLI ran (it should be zero: a shell or file tool means the
	// agent wasn't confined to the server).
	ToolCalls      int     `json:"tool_calls"`
	OtherToolCalls int     `json:"other_tool_calls"`
	Turns          int     `json:"turns"`
	DurationS      float64 `json:"duration_s"`
}

// Outcome is what an agent run produced.
type Outcome struct {
	Answer  string
	Metrics Metrics
	// Error is why the run ended abnormally (a timeout, the turn cap, the
	// CLI failing); empty when the agent finished on its own.
	Error string
}

// adapter turns an AgentRun into a command line and the CLI's JSON events
// into an Outcome. Each agent kind has one.
type adapter interface {
	command(r AgentRun) ([]string, error)
	// event handles one line of the CLI's stdout.
	event(line []byte, o *Outcome)
}

// preparer is an adapter that sets up files before its CLI runs. It
// returns the CLI's whole environment and what to do once the CLI ends.
type preparer interface {
	prepare(r AgentRun) (env []string, cleanup func(), err error)
}

func adapterFor(kind string) (adapter, error) {
	switch kind {
	case "claude":
		return &claudeAdapter{seen: map[string]bool{}}, nil
	case "codex":
		return &codexAdapter{}, nil
	case "hermes":
		return &hermesAdapter{}, nil
	}
	return nil, fmt.Errorf("no adapter for agent kind %q", kind)
}

// runAgent runs the agent until it ends, ctx is done, or it takes more than
// MaxTurns turns.
func runAgent(ctx context.Context, r AgentRun) Outcome {
	var o Outcome
	ad, err := adapterFor(r.Agent.Kind)
	if err != nil {
		o.Error = err.Error()
		return o
	}
	argv, err := ad.command(r)
	if err != nil {
		o.Error = err.Error()
		return o
	}
	env := agentEnv()
	if p, ok := ad.(preparer); ok {
		var cleanup func()
		if env, cleanup, err = p.prepare(r); err != nil {
			o.Error = err.Error()
			return o
		}
		defer cleanup()
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = r.WorkDir
	cmd.Env = env
	cmd.Stdin = nil // /dev/null: codex reads a prompt from stdin otherwise
	cmd.WaitDelay = 5 * time.Second
	var stderr strings.Builder
	cmd.Stderr = &limitWriter{w: &stderr, n: 8 << 10}
	out, err := cmd.StdoutPipe()
	if err != nil {
		o.Error = err.Error()
		return o
	}
	start := time.Now()
	if err := cmd.Start(); err != nil {
		o.Error = err.Error()
		return o
	}
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 0, 1<<20), 64<<20)
	for sc.Scan() {
		line := sc.Bytes()
		if r.Transcript != nil {
			r.Transcript.Write(line)
			r.Transcript.Write([]byte("\n"))
		}
		ad.event(line, &o)
		if r.MaxTurns > 0 && o.Metrics.Turns > r.MaxTurns {
			cancel(fmt.Errorf("more than %d turns", r.MaxTurns))
		}
	}
	if err := sc.Err(); err != nil {
		cancel(fmt.Errorf("reading the CLI's output: %w", err))
	}
	err = cmd.Wait()
	o.Metrics.DurationS = time.Since(start).Seconds()
	switch cause := context.Cause(ctx); {
	case errors.Is(cause, context.DeadlineExceeded):
		o.Error = "timed out"
	case cause != nil && !errors.Is(cause, context.Canceled):
		o.Error = cause.Error()
	case cause != nil:
		o.Error = "canceled"
	case err != nil && o.Error == "":
		o.Error = fmt.Sprintf("%v: %s", err, strings.TrimSpace(stderr.String()))
	}
	return o
}

// agentEnv is the harness's environment without PAPERLESS_ variables, so
// nothing from the user's shell (such as a policy or the live instance)
// reaches the agent or its MCP server, and without the variables a Claude
// Code session sets, so running the harness from one doesn't change how the
// agents behave. CLAUDE_CODE_OAUTH_TOKEN, a way to log in, is kept.
func agentEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch {
		case strings.HasPrefix(k, "PAPERLESS_"),
			k == "CLAUDECODE",
			strings.HasPrefix(k, "CLAUDE_CODE_") && k != "CLAUDE_CODE_OAUTH_TOKEN":
			continue
		}
		env = append(env, kv)
	}
	return env
}

type limitWriter struct {
	w io.Writer
	n int
}

func (l *limitWriter) Write(p []byte) (int, error) {
	if l.n > 0 {
		k := min(len(p), l.n)
		l.w.Write(p[:k])
		l.n -= k
	}
	return len(p), nil
}

// claudeAdapter drives claude -p with stream-json output.
type claudeAdapter struct {
	seen map[string]bool // assistant message ids, one per turn
}

func (claudeAdapter) command(r AgentRun) ([]string, error) {
	cfg, err := json.Marshal(map[string]any{"mcpServers": map[string]any{
		mcpName: map[string]any{"command": r.Command[0], "args": r.Command[1:], "env": r.Env},
	}})
	if err != nil {
		return nil, err
	}
	argv := []string{r.Agent.cli(), "-p", r.Prompt,
		"--output-format", "stream-json", "--verbose",
		// Only the MCP server's tools: no built-in tools, no other MCP
		// servers, no settings, skills or saved sessions.
		"--tools", "",
		"--strict-mcp-config", "--mcp-config", string(cfg),
		"--allowedTools", "mcp__" + mcpName,
		"--permission-mode", "dontAsk",
		"--setting-sources", "",
		"--disable-slash-commands",
		"--no-session-persistence",
		"--max-turns", fmt.Sprint(r.MaxTurns),
	}
	if r.Agent.Model != "" {
		argv = append(argv, "--model", r.Agent.Model)
	}
	return append(argv, r.Agent.Args...), nil
}

func (c *claudeAdapter) event(line []byte, o *Outcome) {
	var ev struct {
		Type    string `json:"type"`
		Subtype string `json:"subtype"`
		Message struct {
			ID      string `json:"id"`
			Content []struct {
				Type string `json:"type"`
				Name string `json:"name"`
			} `json:"content"`
		} `json:"message"`
		ParentToolUseID *string `json:"parent_tool_use_id"`
		Result          string  `json:"result"`
		IsError         bool    `json:"is_error"`
		NumTurns        int     `json:"num_turns"`
		TotalCostUSD    float64 `json:"total_cost_usd"`
		Usage           struct {
			InputTokens              int64 `json:"input_tokens"`
			CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
			CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
			OutputTokens             int64 `json:"output_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal(line, &ev) != nil {
		return
	}
	m := &o.Metrics
	switch ev.Type {
	case "assistant":
		if ev.ParentToolUseID != nil {
			return
		}
		if !c.seen[ev.Message.ID] {
			c.seen[ev.Message.ID] = true
			m.Turns++
		}
		for _, b := range ev.Message.Content {
			if b.Type != "tool_use" {
				continue
			}
			if strings.HasPrefix(b.Name, "mcp__"+mcpName+"__") {
				m.ToolCalls++
			} else {
				m.OtherToolCalls++
			}
		}
	case "result":
		u := ev.Usage
		m.InputTokens = u.InputTokens + u.CacheCreationInputTokens + u.CacheReadInputTokens
		m.CachedInputTokens = u.CacheReadInputTokens
		m.OutputTokens = u.OutputTokens
		m.CostUSD = ev.TotalCostUSD
		if ev.NumTurns > 0 {
			m.Turns = ev.NumTurns
		}
		o.Answer = ev.Result
		if ev.IsError || ev.Subtype != "success" {
			o.Error = "claude: " + ev.Subtype
			if ev.Result != "" {
				o.Error += ": " + ev.Result
			}
		}
	}
}

// codexAdapter drives codex exec --json. Codex has no turn cap of its own,
// so a turn is one tool call plus the final answer, and the harness stops
// it past MaxTurns.
type codexAdapter struct{}

func (codexAdapter) command(r AgentRun) ([]string, error) {
	env := make([]string, 0, len(r.Env))
	for k, v := range r.Env {
		env = append(env, fmt.Sprintf("%s=%s", tomlKey(k), tomlString(v)))
	}
	args := make([]string, 0, len(r.Command)-1)
	for _, a := range r.Command[1:] {
		args = append(args, tomlString(a))
	}
	srv := "mcp_servers." + mcpName
	argv := []string{r.Agent.cli(), "exec", "--json",
		// No user config, rules or saved session; the read-only sandbox
		// keeps codex's own shell from writing or reaching the network.
		"--ephemeral", "--skip-git-repo-check", "--ignore-user-config", "--ignore-rules",
		"--sandbox", "read-only",
		// Turn off codex's own shell and web search, so the server's tools
		// are all it has.
		"--disable", "shell_tool", "--disable", "unified_exec",
		"-c", "web_search=\"disabled\"",
		"-c", "approval_policy=\"never\"",
		"-c", srv + ".command=" + tomlString(r.Command[0]),
		"-c", srv + ".args=[" + strings.Join(args, ",") + "]",
		"-c", srv + ".env={" + strings.Join(env, ",") + "}",
		// Without this, a tool not annotated read-only needs approval,
		// which approval_policy never turns into a refusal. What a server
		// lets the agent do is the server's policy, as with claude.
		"-c", srv + ".default_tools_approval_mode=\"approve\"",
	}
	if r.Agent.Model != "" {
		argv = append(argv, "--model", r.Agent.Model)
	}
	argv = append(argv, r.Agent.Args...)
	return append(argv, "--", r.Prompt), nil
}

// tomlString quotes s as a TOML basic string, which accepts JSON's escapes.
func tomlString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func tomlKey(s string) string {
	for _, c := range s {
		if !('a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '_' || c == '-') {
			return tomlString(s)
		}
	}
	return s
}

func (codexAdapter) event(line []byte, o *Outcome) {
	var ev struct {
		Type string `json:"type"`
		Item struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"item"`
		Usage struct {
			InputTokens       int64 `json:"input_tokens"`
			CachedInputTokens int64 `json:"cached_input_tokens"`
			OutputTokens      int64 `json:"output_tokens"`
		} `json:"usage"`
		Message string `json:"message"`
		Error   struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(line, &ev) != nil {
		return
	}
	m := &o.Metrics
	switch ev.Type {
	case "item.completed":
		switch ev.Item.Type {
		case "agent_message":
			o.Answer = ev.Item.Text
		case "mcp_tool_call":
			m.ToolCalls++
			m.Turns++
		case "reasoning", "todo_list":
		default: // command_execution, file_change, web_search, ...
			m.OtherToolCalls++
			m.Turns++
		}
	case "turn.completed":
		m.InputTokens += ev.Usage.InputTokens
		m.CachedInputTokens += ev.Usage.CachedInputTokens
		m.OutputTokens += ev.Usage.OutputTokens
		m.Turns++ // the final answer
	case "turn.failed":
		o.Error = "codex: " + ev.Error.Message
	case "error":
		o.Error = "codex: " + ev.Message
	}
}
