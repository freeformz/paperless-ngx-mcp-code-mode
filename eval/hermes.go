package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// hermesAdapter drives Hermes Agent's one-shot chat (hermes chat -q
// --format stream-json). Each run gets a throwaway HERMES_HOME whose only
// MCP server is the one under test, so no profile, memory, skill or
// credential of the user's is read or changed. The provider's API key must
// be in the environment (GOOGLE_API_KEY for gemini, say): a home outside
// ~/.hermes doesn't fall back to the user's auth.json, and copying that
// file would fork its OAuth tokens.
//
// A one-shot chat starts a gateway for its home, which outlives the CLI, so
// the run ends with hermes gateway stop and removes the home (Hermes fills
// it with several hundred MB of installs and caches).
type hermesAdapter struct{}

func (hermesAdapter) command(r AgentRun) ([]string, error) {
	argv := []string{r.Agent.cli(), "chat", "-q", r.Prompt,
		"--format", "stream-json",
		// Only the server's toolset; no AGENTS.md, SOUL.md, memory or
		// preloaded skills; kept out of the user's session lists.
		"-t", "mcp-" + mcpName,
		"--ignore-rules",
		"--source", "tool",
		"--max-turns", fmt.Sprint(r.MaxTurns),
	}
	return append(argv, r.Agent.Args...), nil
}

// prepare writes the run's HERMES_HOME. Its cleanup stops the gateway the
// chat started and removes the home.
func (hermesAdapter) prepare(r AgentRun) (env []string, cleanup func(), err error) {
	model, err := r.Agent.hermesModelConfig()
	if err != nil {
		return nil, nil, err
	}
	home, err := os.MkdirTemp("", "eval-hermes-")
	if err != nil {
		return nil, nil, err
	}
	cfg := map[string]any{
		"model": model,
		"mcp_servers": map[string]any{mcpName: map[string]any{
			"command": r.Command[0], "args": r.Command[1:], "env": r.Env,
		}},
		// The backstop if gateway stop fails: Hermes's default is 600s.
		"gateway": map[string]any{"unmanaged_idle_exit_seconds": 30},
	}
	b, err := yaml.Marshal(cfg)
	if err == nil {
		err = os.WriteFile(filepath.Join(home, "config.yaml"), b, 0o600)
	}
	if err != nil {
		os.RemoveAll(home)
		return nil, nil, err
	}
	for _, kv := range agentEnv() {
		if !strings.HasPrefix(kv, "HERMES_") {
			env = append(env, kv)
		}
	}
	env = append(env, "HERMES_HOME="+home)
	cleanup = func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		stop := exec.CommandContext(ctx, r.Agent.cli(), "gateway", "stop")
		stop.Env = env
		stop.Run()
		removeFinishedGatewayJobs(ctx)
		os.RemoveAll(home)
	}
	return env, cleanup, nil
}

// gatewayJobPrefix labels the launchd jobs Hermes starts on-demand
// gateways in (macOS). The job's entry stays after the gateway exits, until
// Hermes's next start removes it.
const gatewayJobPrefix = "com.nousresearch.hermes.runtime."

// removeFinishedGatewayJobs does what Hermes does before it starts a
// gateway: removes the entries of on-demand gateway jobs that have exited.
// A running one is never touched.
func removeFinishedGatewayJobs(ctx context.Context) {
	out, err := exec.CommandContext(ctx, "launchctl", "list").Output()
	if err != nil {
		return // not macOS, or no launchd
	}
	for line := range strings.Lines(string(out)) {
		f := strings.Fields(line)
		if len(f) == 3 && f[0] == "-" && strings.HasPrefix(f[2], gatewayJobPrefix) {
			exec.CommandContext(ctx, "launchctl", "remove", f[2]).Run()
		}
	}
}

func (hermesAdapter) event(line []byte, o *Outcome) {
	var ev struct {
		Type     string          `json:"type"`
		Name     string          `json:"name"`
		Input    json.RawMessage `json:"input"`
		Text     string          `json:"text"`
		ExitCode int             `json:"exit_code"`
		Error    string          `json:"error"`
		Tokens   struct {
			Input      int64 `json:"input"`
			Output     int64 `json:"output"`
			CacheRead  int64 `json:"cache_read"`
			CacheWrite int64 `json:"cache_write"`
		} `json:"tokens"`
	}
	if json.Unmarshal(line, &ev) != nil {
		return
	}
	m := &o.Metrics
	switch ev.Type {
	case "tool_use":
		m.Turns++
		name := ev.Name
		if name == "tool_call" { // Tool Search's bridge to a deferred tool
			name = bridgedName(ev.Input)
		}
		switch {
		case strings.HasPrefix(name, "mcp__"+mcpName+"__"):
			m.ToolCalls++
		case name == "tool_search" || name == "tool_describe":
			// Tool Search reading its own catalog: neither the server
			// nor a way around it.
		default:
			m.OtherToolCalls++
		}
	case "result":
		o.Answer = ev.Text
		// Hermes's input count excludes the cache reads and writes.
		m.InputTokens = ev.Tokens.Input + ev.Tokens.CacheRead + ev.Tokens.CacheWrite
		m.CachedInputTokens = ev.Tokens.CacheRead
		m.OutputTokens = ev.Tokens.Output
		m.Turns++ // the final answer
		switch {
		case ev.Error != "":
			o.Error = "hermes: " + ev.Error
		case ev.ExitCode != 0:
			o.Error = fmt.Sprintf("hermes: exit code %d", ev.ExitCode)
		}
	}
}

// bridgedName is the tool a tool_call bridges to: its name, or for a
// batch of calls (which Hermes refuses for local tools, but models send),
// the one name every call in it shares. A batch of different tools, or
// one naming none, is "".
func bridgedName(input json.RawMessage) string {
	var in struct {
		Name, Tool string
		Calls      []struct{ Name string }
	}
	json.Unmarshal(input, &in)
	if len(in.Calls) == 0 {
		return in.Name + in.Tool
	}
	name := in.Calls[0].Name
	for _, c := range in.Calls {
		if c.Name != name {
			return ""
		}
	}
	return name
}

// hermesModelConfig is the model section of the run's config.yaml: the
// profile's, read by resolveProfiles, or the agent's model and provider.
func (a Agent) hermesModelConfig() (map[string]any, error) {
	if a.Profile != "" {
		if a.hermesModel == nil {
			return nil, fmt.Errorf("agent %s: profile %s wasn't read", a.Name, a.Profile)
		}
		return a.hermesModel, nil
	}
	return map[string]any{"default": a.Model, "provider": a.Provider}, nil
}

// resolveProfiles reads the model section of each hermes agent's profile
// from ~/.hermes, so the eval runs whatever model the profile runs now, and
// records it as the agent's model.
func (c *Config) resolveProfiles() error {
	for i := range c.Agents {
		a := &c.Agents[i]
		if a.Profile == "" {
			continue
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		path := filepath.Join(home, ".hermes", "config.yaml")
		if a.Profile != "default" {
			path = filepath.Join(home, ".hermes", "profiles", a.Profile, "config.yaml")
		}
		m, err := readHermesModel(path)
		if err != nil {
			return fmt.Errorf("agent %s: profile %s: %w", a.Name, a.Profile, err)
		}
		a.hermesModel = m
		a.Model, _ = m["default"].(string)
		a.Provider, _ = m["provider"].(string)
	}
	return nil
}

func readHermesModel(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg struct {
		Model map[string]any `yaml:"model"`
	}
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if s, _ := cfg.Model["default"].(string); s == "" {
		return nil, fmt.Errorf("%s: no model.default", path)
	}
	return cfg.Model, nil
}
