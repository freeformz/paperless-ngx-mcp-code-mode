//go:build unix

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/paperlesstest"
)

// runMainEnv makes the test binary run main instead of the tests, so a test
// can drive the real mcp command over stdio. It doesn't start with
// PAPERLESS_MCP_, so the command doesn't warn about it.
const runMainEnv = "CODE_MODE_TEST_RUN_MAIN"

// processTimeout bounds every wait on the subprocess.
const processTimeout = 60 * time.Second

func TestMain(m *testing.M) {
	if os.Getenv(runMainEnv) == "1" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// mcpProcess is the mcp command running as a subprocess.
type mcpProcess struct {
	t      *testing.T
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	lines  chan string // stdout, line by line; closed at EOF
	stderr *bytes.Buffer
	done   chan error
	nextID int
}

// startMCP starts the mcp command against p, with env (KEY=value) added to
// its environment.
func startMCP(t *testing.T, p *paperlesstest.Instance, cacheDir string, env ...string) *mcpProcess {
	t.Helper()
	cmd := exec.Command(os.Args[0], "mcp")
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "PAPERLESS_") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, runMainEnv+"=1", "PAPERLESS_URL="+p.URL, "PAPERLESS_TOKEN="+p.Token,
		"PAPERLESS_MCP_CACHE_DIR="+cacheDir)
	cmd.Env = append(cmd.Env, env...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	mp := &mcpProcess{t: t, cmd: cmd, stdin: stdin, lines: make(chan string, 16), stderr: &bytes.Buffer{}, done: make(chan error, 1)}
	cmd.Stderr = mp.stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	go func() {
		sc := bufio.NewScanner(stdout)
		sc.Buffer(nil, 1<<20)
		for sc.Scan() {
			mp.lines <- sc.Text()
		}
		if err := sc.Err(); err != nil {
			mp.lines <- "reading stdout: " + err.Error() // not JSON-RPC, so it fails the test
		}
		close(mp.lines)
		mp.done <- cmd.Wait()
	}()
	return mp
}

// request sends a JSON-RPC request and returns its result, failing t on a
// JSON-RPC error. Every stdout line must be a JSON-RPC message.
func (mp *mcpProcess) request(method string, params any) json.RawMessage {
	mp.t.Helper()
	mp.nextID++
	id := mp.nextID
	mp.send(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	timeout := time.After(processTimeout)
	for {
		select {
		case line, ok := <-mp.lines:
			if !ok {
				mp.t.Fatalf("%s: stdout closed; stderr:\n%s", method, mp.stderr)
			}
			var msg struct {
				JSONRPC string          `json:"jsonrpc"`
				ID      *int            `json:"id"`
				Result  json.RawMessage `json:"result"`
				Error   json.RawMessage `json:"error"`
			}
			if err := json.Unmarshal([]byte(line), &msg); err != nil || msg.JSONRPC != "2.0" {
				mp.t.Fatalf("stdout line isn't JSON-RPC: %q", line)
			}
			if msg.ID == nil || *msg.ID != id {
				continue // a notification
			}
			if msg.Error != nil {
				mp.t.Fatalf("%s: %s", method, msg.Error)
			}
			return msg.Result
		case <-timeout:
			mp.t.Fatalf("%s: no response in %v; stderr:\n%s", method, processTimeout, mp.stderr)
		}
	}
}

func (mp *mcpProcess) send(msg any) {
	mp.t.Helper()
	b, err := json.Marshal(msg)
	if err != nil {
		mp.t.Fatal(err)
	}
	if _, err := mp.stdin.Write(append(b, '\n')); err != nil {
		mp.t.Fatal(err)
	}
}

// initialize does the MCP handshake and returns the version the server reports.
func (mp *mcpProcess) initialize() string {
	mp.t.Helper()
	res := mp.request("initialize", map[string]any{
		"protocolVersion": "2025-06-18",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "test", "version": "0"},
	})
	mp.send(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
	var init struct {
		ServerInfo struct {
			Version string `json:"version"`
		} `json:"serverInfo"`
	}
	if err := json.Unmarshal(res, &init); err != nil {
		mp.t.Fatal(err)
	}
	return init.ServerInfo.Version
}

// wait waits for the process to exit and fails t unless it exits 0 with
// nothing more on stdout.
func (mp *mcpProcess) wait() {
	mp.t.Helper()
	for line := range mp.lines {
		mp.t.Errorf("unexpected stdout line: %q", line)
	}
	select {
	case err := <-mp.done:
		if err != nil {
			mp.t.Fatalf("exit: %v; stderr:\n%s", err, mp.stderr)
		}
	case <-time.After(processTimeout):
		mp.t.Fatalf("still running after %v; stderr:\n%s", processTimeout, mp.stderr)
	}
}

// TestServeStdio runs the mcp command against the real image: describe works
// over stdio, a second start is served from the cache, and closing stdin or
// SIGTERM ends the server with exit status 0.
func TestServeStdio(t *testing.T) {
	p := paperlesstest.Start(t)
	cache := t.TempDir()

	first := startMCP(t, p, cache)
	// The subprocess is this test binary, so its build info is this process's.
	if got, want := first.initialize(), buildVersion(); got != want {
		t.Errorf("MCP server version = %q, want %q", got, want)
	}
	res := first.request("tools/call", map[string]any{"name": "describe", "arguments": map[string]any{"operation": "documents_list"}})
	var call struct {
		IsError bool `json:"isError"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(res, &call); err != nil {
		t.Fatal(err)
	}
	if call.IsError || len(call.Content) != 1 || !strings.Contains(call.Content[0].Text, "documents_list(params?: {") {
		t.Errorf("describe: %s", res)
	}
	res = first.request("tools/call", map[string]any{"name": "search", "arguments": map[string]any{"query": "add tag"}})
	call.IsError, call.Content = false, nil
	if err := json.Unmarshal(res, &call); err != nil {
		t.Fatal(err)
	}
	if call.IsError || len(call.Content) != 1 || !strings.Contains(call.Content[0].Text, "bulk_edit POST") {
		t.Errorf("search: %s", res)
	}
	if err := first.stdin.Close(); err != nil {
		t.Fatal(err)
	}
	first.wait()
	if log := first.stderr.String(); !strings.Contains(log, "cache miss; rebuilt") {
		t.Errorf("first start didn't rebuild:\n%s", log)
	}
	if strings.Contains(first.stderr.String(), p.Token) {
		t.Error("the log contains the token")
	}

	second := startMCP(t, p, cache)
	second.initialize()
	if err := second.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	second.wait()
	if log := second.stderr.String(); !strings.Contains(log, "cache hit") || !strings.Contains(log, "stopped") {
		t.Errorf("second start: want a cache hit and a clean stop:\n%s", log)
	}
}

// execute calls the execute tool and returns its text and isError.
func (mp *mcpProcess) execute(code string) (string, bool) {
	mp.t.Helper()
	res := mp.request("tools/call", map[string]any{"name": "execute", "arguments": map[string]any{"code": code}})
	var call struct {
		IsError bool `json:"isError"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(res, &call); err != nil || len(call.Content) != 1 {
		mp.t.Fatalf("execute: %s (%v)", res, err)
	}
	return call.Content[0].Text, call.IsError
}

// executeFailure calls execute with code that must fail, and returns the
// failure.
func (mp *mcpProcess) executeFailure(code string) (failure struct {
	Error string `json:"error"`
	Logs  string `json:"logs"`
	Calls int    `json:"calls"`
}) {
	mp.t.Helper()
	text, isErr := mp.execute(code)
	if !isErr {
		mp.t.Fatalf("execute succeeded: %s", text)
	}
	if err := json.Unmarshal([]byte(text), &failure); err != nil {
		mp.t.Fatalf("execute failure isn't JSON: %s", text)
	}
	return failure
}

// TestExecuteStdio runs execute through the real mcp command against the
// real image: with writes allowed, in the default read-only mode, and with
// tight limits.
func TestExecuteStdio(t *testing.T) {
	p := paperlesstest.Start(t)
	p.UploadText(t, "note.txt", "a note")
	cache := t.TempDir()

	t.Run("writes allowed", func(t *testing.T) {
		mp := startMCP(t, p, cache, "PAPERLESS_MCP_POLICIES=NONE")
		mp.initialize()
		text, isErr := mp.execute(`
for (const name of ["alpha", "beta", "gamma"]) await api.tags_create({}, { name });
const names = [];
for await (const t of api.paginate("tags_list", { page_size: 2, ordering: "name" })) names.push(t.name);
console.log("found", names.length);
return names;
`)
		if want := `{"result":["alpha","beta","gamma"],"logs":"found 3","calls":5}`; isErr || text != want {
			t.Errorf("execute = %s (isError %v), want %s", text, isErr, want)
		}

		f := mp.executeFailure("console.log(\"before\");\nawait api.tags_retrieve({ id: 99999 });")
		if !strings.HasPrefix(f.Error, "ApiError: tags_retrieve: 404 Not Found") || !strings.Contains(f.Error, "at script.ts:2:") ||
			f.Logs != "before" || f.Calls != 1 {
			t.Errorf("uncaught 404: %+v", f)
		}

		if f := mp.executeFailure("const x = 1;\nconst y = ;"); !strings.HasPrefix(f.Error, "SyntaxError") || !strings.Contains(f.Error, "const y = ;") ||
			!strings.Contains(f.Error, "at script.ts:2:11") {
			t.Errorf("syntax error: %+v", f)
		}

		if err := mp.stdin.Close(); err != nil {
			t.Fatal(err)
		}
		mp.wait()
		log := mp.stderr.String()
		for _, w := range []string{"msg=execute outcome=ok calls=5", "msg=execute outcome=ApiError calls=1", "msg=execute outcome=SyntaxError"} {
			if !strings.Contains(log, w) {
				t.Errorf("log lacks %q:\n%s", w, log)
			}
		}
		if strings.Contains(log, p.Token) || strings.Contains(log, "alpha") {
			t.Errorf("the log leaks the token or a result:\n%s", log)
		}
	})

	t.Run("read-only by default", func(t *testing.T) {
		mp := startMCP(t, p, cache)
		mp.initialize()
		text, isErr := mp.execute(`
const out = [];
try { await api.tags_create({}, { name: "zeta" }); } catch (e) { out.push(e instanceof RefusedError && e.refusals[0].policy); }
const doc = (await api.documents_list({ fields: ["id"] })).results[0].id;
out.push(typeof (await api.storage_paths_test({}, { document: doc, path: "{{ title }}" })));
return out;
`)
		if want := `{"result":["read-only","string"],"calls":3}`; isErr || text != want {
			t.Errorf("execute = %s (isError %v), want %s", text, isErr, want)
		}
	})

	t.Run("empty optional settings", func(t *testing.T) {
		// An MCPB bundle passes "" for every optional setting the user left
		// blank. An empty policy list must mean the default, never none.
		mp := startMCP(t, p, cache, "PAPERLESS_MCP_POLICIES=", "PAPERLESS_MCP_DOWNLOAD_DIR=", "PAPERLESS_MCP_UPLOAD_DIRS=")
		mp.initialize()
		text, isErr := mp.execute(`
try { await api.tags_create({}, { name: "empty" }); } catch (e) { return e.refusals.map((r) => r.policy); }
`)
		if want := `{"result":["read-only"],"calls":1}`; isErr || text != want {
			t.Errorf("execute = %s (isError %v), want %s", text, isErr, want)
		}
	})

	t.Run("custom policies", func(t *testing.T) {
		mp := startMCP(t, p, cache, "PAPERLESS_MCP_POLICIES=# tags only, and never a delete\n"+
			"allow-tags|op.onlyReads || op.operationId == \"tags_create\"\n"+
			"no-delete|op.method != \"DELETE\"")
		mp.initialize()
		text, isErr := mp.execute(`
const t = await api.tags_create({}, { name: "policy-kept" });
const out = [];
try { await api.tags_destroy({ id: t.id }); } catch (e) { out.push(e.name, e.refusals.map((r) => r.policy)); }
try { await api.correspondents_create({}, { name: "nope" }); } catch (e) { out.push(e.refusals.map((r) => r.policy)); }
out.push((await api.tags_list({ name__iexact: "policy-kept" })).count);
return out;
`)
		if want := `{"result":["RefusedError",["allow-tags","no-delete"],["allow-tags"],1],"calls":4}`; isErr || text != want {
			t.Errorf("execute = %s (isError %v), want %s", text, isErr, want)
		}
		if err := mp.stdin.Close(); err != nil {
			t.Fatal(err)
		}
		mp.wait()
		log := mp.stderr.String()
		for _, w := range []string{"msg=\"call policy\" name=allow-tags", "msg=\"call policy\" name=no-delete", "policies=2"} {
			if !strings.Contains(log, w) {
				t.Errorf("log lacks %q:\n%s", w, log)
			}
		}
	})

	t.Run("tight limits", func(t *testing.T) {
		mp := startMCP(t, p, cache, "PAPERLESS_MCP_EXEC_TIMEOUT=1s", "PAPERLESS_MCP_EXEC_RESULT_MAX_BYTES=8KiB", "PAPERLESS_MCP_EXEC_MAX_CALLS=3")
		mp.initialize()
		if f := mp.executeFailure("await sleep(5000);"); f.Error != "the script ran out of time (limit 1s)" {
			t.Errorf("timeout: %+v", f)
		}
		text, isErr := mp.execute(`return Array.from({ length: 3000 }, (_, i) => "item " + i);`)
		var big struct {
			Result    []any  `json:"result"`
			Truncated bool   `json:"truncated"`
			Hint      string `json:"hint"`
		}
		if err := json.Unmarshal([]byte(text), &big); err != nil || isErr || !big.Truncated || big.Hint == "" || len(text) > 8<<10+1024 {
			t.Errorf("large result (%d bytes, isError %v): %.300s", len(text), isErr, text)
		}
		if f := mp.executeFailure("for (let i = 0; i < 4; i++) await api.tags_list({ page_size: 1 });"); !strings.Contains(f.Error, "too many API calls (limit 3)") || f.Calls < 3 {
			t.Errorf("call limit: %+v", f)
		}
	})
}
