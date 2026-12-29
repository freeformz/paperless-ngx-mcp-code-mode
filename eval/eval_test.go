package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/policy"
)

// The checked-in config, tasks and seed must load: this is what CI checks
// in place of running the suite, which needs models and credentials.
func TestConfigLoads(t *testing.T) {
	c, err := LoadConfig("config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.selectNames("haiku", "code-mode"); err != nil {
		t.Fatal(err)
	}
	if len(c.Agents) != 1 || len(c.Servers) != 1 {
		t.Errorf("selectNames kept %d agents, %d servers", len(c.Agents), len(c.Servers))
	}
	if err := c.selectNames("nope", ""); err == nil {
		t.Error("selectNames accepted an unknown agent")
	}
}

// The processing tasks' policy parses, lets through what Hermes's
// processing does, and refuses permanent deletes.
func TestProcessingPolicy(t *testing.T) {
	c, err := LoadConfig("config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(c.Servers, func(s Server) bool { return s.Name == "code-mode" })
	if i < 0 {
		t.Fatal("no code-mode server")
	}
	set, err := policy.Parse(c.Servers[i].TagEnv["processing"]["PAPERLESS_MCP_POLICIES"])
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id, method, path string
		body             any
		allowed          bool
	}{
		{"documents_list", "GET", "/api/documents/", nil, true},
		{"documents_partial_update", "PATCH", "/api/documents/{id}/", map[string]any{"tags": []any{1}}, true},
		{"documents_notes_create", "POST", "/api/documents/{id}/notes/", map[string]any{"note": "x"}, true},
		{"documents_destroy", "DELETE", "/api/documents/{id}/", nil, true},
		{"documents_merge", "POST", "/api/documents/merge/", map[string]any{"documents": []any{1, 2}}, true},
		{"bulk_edit", "POST", "/api/documents/bulk_edit/", map[string]any{"method": "delete"}, true},
		{"correspondents_create", "POST", "/api/correspondents/", map[string]any{"name": "x"}, true},
		{"bulk_edit", "POST", "/api/documents/bulk_edit/", map[string]any{"method": "delete", "all": false, "documents": []any{1}}, true},
		{"bulk_edit", "POST", "/api/documents/bulk_edit/", map[string]any{"method": "reprocess"}, false},
		{"bulk_edit", "POST", "/api/documents/bulk_edit/", map[string]any{"method": "delete", "all": true}, false},
		{"trash_create", "POST", "/api/trash/", map[string]any{"action": "empty"}, false},
		{"documents_notes_destroy", "DELETE", "/api/documents/{id}/notes/", nil, false},
		{"tags_destroy", "DELETE", "/api/tags/{id}/", nil, false},
		{"custom_fields_create", "POST", "/api/custom_fields/", map[string]any{"name": "x"}, false},
	} {
		op := policy.NewOp(tc.id, tc.method, tc.path, nil, tc.method != "GET")
		refused := set.Check(op, map[string]any{}, tc.body, true)
		if got := len(refused) == 0; got != tc.allowed {
			t.Errorf("%s %v: allowed = %v, want %v (%v)", tc.id, tc.body, got, tc.allowed, refused)
		}
	}
}

func TestConfigErrors(t *testing.T) {
	for name, yaml := range map[string]string{
		"no servers":      "agents: [{name: a, kind: claude}]",
		"unknown kind":    "agents: [{name: a, kind: gemini}]\nservers: [{name: s, command: [x]}]",
		"no command":      "agents: [{name: a, kind: claude}]\nservers: [{name: s}]",
		"duplicate agent": "agents: [{name: a, kind: claude}, {name: a, kind: codex}]\nservers: [{name: s, command: [x]}]",
		"repo w/o ref":    "agents: [{name: a, kind: claude}]\nservers: [{name: s, repo: r, command: [x]}]",
		"sets the token":  "agents: [{name: a, kind: claude}]\nservers: [{name: s, command: [x], env: {PAPERLESS_TOKEN: t}}]",
		"bad template":    "agents: [{name: a, kind: claude}]\nservers: [{name: s, command: ['{{.Nope}}']}]",
		"unknown field":   "agents: [{name: a, kind: claude, modle: x}]\nservers: [{name: s, command: [x]}]",
		"bad name":        "agents: [{name: 'a b', kind: claude}]\nservers: [{name: s, command: [x]}]",
		"hermes, nothing": "agents: [{name: a, kind: hermes}]\nservers: [{name: s, command: [x]}]",
		"hermes, both":    "agents: [{name: a, kind: hermes, profile: default, model: m, provider: p}]\nservers: [{name: s, command: [x]}]",
		"hermes, no prov": "agents: [{name: a, kind: hermes, model: m}]\nservers: [{name: s, command: [x]}]",
		"hermes, path":    "agents: [{name: a, kind: hermes, profile: ../x}]\nservers: [{name: s, command: [x]}]",
		"claude profile":  "agents: [{name: a, kind: claude, profile: default}]\nservers: [{name: s, command: [x]}]",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "c.yaml")
			if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadConfig(path); err == nil {
				t.Error("loaded")
			}
		})
	}
}

func TestSeedLoads(t *testing.T) {
	s, err := LoadSeed("seed")
	if err != nil {
		t.Fatal(err)
	}
	files, err := s.Files()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := files["lease-agreement.pdf"]; !ok {
		t.Errorf("seed files: %v", files)
	}
}

// Every task loads and has cases.json: inputs its checks must accept and
// reject. A check that passes an untouched library proves nothing, so each
// task needs at least one failing case as well as a passing one.
func TestTaskChecks(t *testing.T) {
	tasks, err := LoadTasks("tasks")
	if err != nil {
		t.Fatal(err)
	}
	s, err := LoadSeed("seed")
	if err != nil {
		t.Fatal(err)
	}
	seedFiles, err := s.Files()
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range tasks {
		t.Run(task.Name, func(t *testing.T) {
			seedFiles := seedFiles
			if task.Overlay != nil {
				ts, err := task.seed(s)
				if err != nil {
					t.Fatal(err)
				}
				if seedFiles, err = ts.Files(); err != nil {
					t.Fatal(err)
				}
			}
			b, err := os.ReadFile(filepath.Join(task.Dir, "cases.json"))
			if err != nil {
				t.Fatal(err)
			}
			// "{{name}}" stands for the sha256 of a seed file.
			for name, info := range seedFiles {
				b = []byte(strings.ReplaceAll(string(b), "{{"+name+"}}", info.(map[string]any)["sha256"].(string)))
			}
			var cases []struct {
				Name string
				Pass bool
				Vars map[string]any
			}
			if err := json.Unmarshal(b, &cases); err != nil {
				t.Fatal(err)
			}
			var pass, fail bool
			for _, c := range cases {
				vars := map[string]any{"answer": "", "downloads": []any{}, "files": seedFiles}
				for k, v := range c.Vars {
					vars[k] = normalizeFloats(v)
				}
				reasons := runChecks(task.Checks, vars)
				if got := len(reasons) == 0; got != c.Pass {
					t.Errorf("%s: passed = %v, want %v (reasons: %v)", c.Name, got, c.Pass, reasons)
				}
				pass, fail = pass || c.Pass, fail || !c.Pass
			}
			if !pass || !fail {
				t.Error("cases.json needs at least one passing and one failing case")
			}
		})
	}
}

// normalizeFloats makes whole JSON numbers ints, as decodeJSON does for API
// responses.
func normalizeFloats(v any) any {
	b, _ := json.Marshal(v)
	out, _ := decodeJSON(b)
	return out
}

func TestTaskErrors(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"no prompt":      {"task.yaml": "tags: [read]", "check.cel": "true"},
		"no checks":      {"task.yaml": "prompt: x", "check.cel": "// only a comment"},
		"bad check":      {"task.yaml": "prompt: x", "check.cel": "nope == 1"},
		"not bool":       {"task.yaml": "prompt: x", "check.cel": "answer"},
		"reserved query": {"task.yaml": "prompt: x\nqueries: {answer: /api/x/}", "check.cel": "true"},
		"bad query path": {"task.yaml": "prompt: x\nqueries: {q: /x/}", "check.cel": "true"},
		"unknown field":  {"task.yaml": "prompt: x\nwrite: true", "check.cel": "true"},
		"bad template":   {"task.yaml": "prompt: '{{.Nope}}'", "check.cel": "true"},
		"bad timeout":    {"task.yaml": "prompt: x\ntimeout: -1s", "check.cel": "true"},
		"missing checks": {"task.yaml": "prompt: x"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "t")
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			for f, body := range files {
				if err := os.WriteFile(filepath.Join(dir, f), []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := LoadTask(dir); err == nil {
				t.Error("loaded")
			}
		})
	}
}

func TestCheckNamesAndReasons(t *testing.T) {
	checks, err := compileChecks("// first\nanswer == 'a'\n\n// only a comment\n\nanswer.size() == 1 // trailing\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(checks) != 2 || checks[0].Name != "first" || checks[1].Name != "check 2" {
		t.Fatalf("checks: %+v", checks)
	}
	got := runChecks(checks, map[string]any{"answer": "bb", "downloads": []any{}, "files": map[string]any{}})
	want := []string{"first: false", "check 2: false"}
	if !slices.Equal(got, want) {
		t.Errorf("reasons = %q, want %q", got, want)
	}
}

func TestSelectTasks(t *testing.T) {
	all := []*Task{{Name: "a", Tags: []string{"read"}}, {Name: "b", Tags: []string{"write"}}, {Name: "c", Tags: []string{"read", "binary"}}}
	got, err := selectTasks(all, "", "binary,write")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "b" || got[1].Name != "c" {
		t.Errorf("by tag: %v", names(got))
	}
	if _, err := selectTasks(all, "a", "write"); err == nil {
		t.Error("an empty selection is not an error")
	}
	if _, err := selectTasks(all, "zzz", ""); err == nil {
		t.Error("an unknown task is not an error")
	}
}

func names(ts []*Task) []string {
	var out []string
	for _, t := range ts {
		out = append(out, t.Name)
	}
	return out
}

// The adapters' parsers, over the event streams in testdata. Those are minimal, hand-written synthetic events that
// follow each CLI's output format: they aren't recordings of a session, so the ids and numbers in them are made up.
func TestClaudeEvents(t *testing.T) {
	o := replay(t, "testdata/claude-stream.jsonl", &claudeAdapter{seen: map[string]bool{}})
	want := Metrics{InputTokens: 1210, CachedInputTokens: 1000, OutputTokens: 50, ToolCalls: 2, Turns: 3, CostUSD: 0.0012}
	if o.Metrics != want {
		t.Errorf("metrics = %+v, want %+v", o.Metrics, want)
	}
	if o.Error != "" || o.Answer == "" {
		t.Errorf("error %q, answer %q", o.Error, o.Answer)
	}
}

func TestCodexEvents(t *testing.T) {
	o := replay(t, "testdata/codex-events.jsonl", &codexAdapter{})
	want := Metrics{InputTokens: 1200, CachedInputTokens: 1000, OutputTokens: 40, ToolCalls: 3, Turns: 4}
	if o.Metrics != want {
		t.Errorf("metrics = %+v, want %+v", o.Metrics, want)
	}
	if o.Error != "" || o.Answer != "11" {
		t.Errorf("error %q, answer %q", o.Error, o.Answer)
	}
	var bad Outcome
	(&codexAdapter{}).event([]byte(`{"type":"item.completed","item":{"type":"command_execution"}}`), &bad)
	(&codexAdapter{}).event([]byte(`{"type":"turn.failed","error":{"message":"boom"}}`), &bad)
	if bad.Metrics.OtherToolCalls != 1 || bad.Error != "codex: boom" {
		t.Errorf("outcome = %+v", bad)
	}
}

func TestHermesEvents(t *testing.T) {
	o := replay(t, "testdata/hermes-stream.jsonl", &hermesAdapter{})
	replayed := Metrics{InputTokens: 400, CachedInputTokens: 300, OutputTokens: 20, ToolCalls: 2, Turns: 4}
	if o.Error != "" || o.Answer != "11" || o.Metrics != replayed {
		t.Errorf("outcome = %+v, want metrics %+v", o, replayed)
	}
	var bad Outcome
	for _, line := range []string{
		`{"type":"tool_use","name":"terminal","input":{"command":"ls"}}`,
		`{"type":"tool_use","name":"tool_describe","input":{"names":["x"]}}`,
		`{"type":"tool_use","name":"tool_call","input":{"name":"mcp__paperless__execute","arguments":{}}}`,
		`{"type":"tool_use","name":"tool_call","input":{"calls":[{"name":"mcp__paperless__describe","arguments":{}},{"name":"mcp__paperless__describe","arguments":{}}]}}`,
		`{"type":"tool_use","name":"tool_call","input":{"calls":[{"name":"mcp__paperless__describe"},{"name":"terminal"}]}}`,
		`{"type":"tool_use","name":"mcp__paperless__search","input":"not an object"}`,
		`{"type":"result","exit_code":1,"text":"","error":"boom","tokens":{"input":10,"output":2,"cache_read":5,"cache_write":1}}`,
	} {
		(&hermesAdapter{}).event([]byte(line), &bad)
	}
	want := Metrics{InputTokens: 16, CachedInputTokens: 5, OutputTokens: 2, ToolCalls: 3, OtherToolCalls: 2, Turns: 7}
	if bad.Metrics != want || bad.Error != "hermes: boom" {
		t.Errorf("outcome = %+v, want metrics %+v", bad, want)
	}
}

func TestHermesProfile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("model:\n  default: m1\n  provider: p1\n  base_url: http://x\ntoolsets: [a]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := readHermesModel(path)
	if err != nil {
		t.Fatal(err)
	}
	if m["default"] != "m1" || m["provider"] != "p1" || m["base_url"] != "http://x" || len(m) != 3 {
		t.Errorf("model = %v", m)
	}
	if err := os.WriteFile(path, []byte("toolsets: [a]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readHermesModel(path); err == nil {
		t.Error("read a config without a model")
	}
}

func replay(t *testing.T, path string, ad adapter) Outcome {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var o Outcome
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 64<<20)
	for sc.Scan() {
		ad.event(sc.Bytes(), &o)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return o
}

func TestCommands(t *testing.T) {
	r := AgentRun{
		Agent:    Agent{Kind: "claude", Model: "m", Args: []string{"--effort", "low"}},
		Prompt:   "do it",
		Command:  []string{"/bin/srv", "mcp"},
		Env:      map[string]string{"PAPERLESS_URL": "http://x", "A B": "say \"hi\""},
		MaxTurns: 7,
	}
	argv, err := claudeAdapter{}.command(r)
	if err != nil {
		t.Fatal(err)
	}
	line := strings.Join(argv, " ")
	for _, want := range []string{"--tools  ", "--strict-mcp-config", "--allowedTools mcp__paperless", "--max-turns 7", "--model m", "--effort low", "--setting-sources  "} {
		if !strings.Contains(line, want) {
			t.Errorf("claude command lacks %q: %s", want, line)
		}
	}
	argv, err = hermesAdapter{}.command(r)
	if err != nil {
		t.Fatal(err)
	}
	line = strings.Join(argv, " ")
	for _, want := range []string{"chat -q do it", "--format stream-json", "-t mcp-paperless", "--ignore-rules", "--source tool", "--max-turns 7"} {
		if !strings.Contains(line, want) {
			t.Errorf("hermes command lacks %q: %s", want, line)
		}
	}
	argv, err = codexAdapter{}.command(r)
	if err != nil {
		t.Fatal(err)
	}
	line = strings.Join(argv, " ")
	for _, want := range []string{
		`mcp_servers.paperless.command="/bin/srv"`,
		`mcp_servers.paperless.args=["mcp"]`,
		`"A B"="say \"hi\""`,
		`PAPERLESS_URL="http://x"`,
		"--sandbox read-only",
		"--disable shell_tool --disable unified_exec",
		`web_search="disabled"`,
		`mcp_servers.paperless.default_tools_approval_mode="approve"`,
		"-- do it",
	} {
		if !strings.Contains(line, want) {
			t.Errorf("codex command lacks %q: %s", want, line)
		}
	}
}

func TestAgentEnv(t *testing.T) {
	t.Setenv("PAPERLESS_TOKEN", "secret")
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_ENTRYPOINT", "cli")
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "keep")
	env := strings.Join(agentEnv(), "\n")
	for _, gone := range []string{"PAPERLESS_TOKEN=", "CLAUDECODE=", "CLAUDE_CODE_ENTRYPOINT="} {
		if strings.Contains(env, gone) {
			t.Errorf("agentEnv keeps %s", gone)
		}
	}
	if !strings.Contains(env, "CLAUDE_CODE_OAUTH_TOKEN=keep") {
		t.Error("agentEnv drops CLAUDE_CODE_OAUTH_TOKEN")
	}
}

func TestSummary(t *testing.T) {
	defs := &ToolDefs{Tools: 3, ToolBytes: 2400, InstructionBytes: 1000, Tokens: 850}
	recs := []Record{
		{ID: "t.a.s.1", Task: "t", Agent: "a", Server: "s", Pass: true, Metrics: Metrics{InputTokens: 100, ToolCalls: 2}, ToolDefs: defs},
		{ID: "t.a.s.2", Task: "t", Agent: "a", Server: "s", Pass: false, Error: "timed out", Metrics: Metrics{InputTokens: 300, ToolCalls: 4}},
		{ID: "t.a.s.3", Task: "t", Agent: "a", Server: "s", Pass: true, Metrics: Metrics{InputTokens: 200, ToolCalls: 3}},
	}
	base := []Record{{Task: "t", Agent: "a", Server: "s", Pass: true, Metrics: Metrics{InputTokens: 150}}}
	var b strings.Builder
	if err := writeSummary(&b, "x", recs, base); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{
		"| s | 3 | 2400 + 1000 | 850 |",
		"| t | a | s | 2/3 | 200 | 0 | 3 | 0 | 1/1 | +50 |",
		"| a | s | 2/3 |",
		"- t.a.s.2: timed out",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("summary lacks %q:\n%s", want, out)
		}
	}
}

func TestExpand(t *testing.T) {
	got, err := expand("{{.UploadDir}}/x", Vars{UploadDir: "/u"})
	if err != nil || got != "/u/x" {
		t.Errorf("expand = %q, %v", got, err)
	}
	if _, err := expand("{{.Nope}}", Vars{}); err == nil {
		t.Error("an unknown variable expands")
	}
}

func TestMedian(t *testing.T) {
	for _, c := range []struct {
		in   []float64
		want float64
	}{{nil, 0}, {[]float64{3}, 3}, {[]float64{3, 1, 2}, 2}, {[]float64{4, 1, 3, 2}, 2.5}} {
		if got := median(c.in); got != c.want {
			t.Errorf("median(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}
