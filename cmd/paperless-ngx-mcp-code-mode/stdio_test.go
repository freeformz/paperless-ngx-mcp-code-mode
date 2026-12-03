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

func startMCP(t *testing.T, p *paperlesstest.Instance, cacheDir string) *mcpProcess {
	t.Helper()
	cmd := exec.Command(os.Args[0], "mcp")
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "PAPERLESS_") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, runMainEnv+"=1", "PAPERLESS_URL="+p.URL, "PAPERLESS_TOKEN="+p.Token,
		"PAPERLESS_MCP_CACHE_DIR="+cacheDir)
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

func (mp *mcpProcess) initialize() {
	mp.t.Helper()
	mp.request("initialize", map[string]any{
		"protocolVersion": "2025-06-18",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "test", "version": "0"},
	})
	mp.send(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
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
	first.initialize()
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
