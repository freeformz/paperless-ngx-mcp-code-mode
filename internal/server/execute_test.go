package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/policy"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/sandbox"
)

// stubRuntime stands in for the sandbox: it returns res and err, and
// records the code it was given.
type stubRuntime struct {
	res  *sandbox.Result
	err  error
	code string
}

func (s *stubRuntime) Run(_ context.Context, code string) (*sandbox.Result, error) {
	s.code = code
	return s.res, s.err
}

var testLimits = sandbox.Limits{Timeout: 30 * time.Second, MaxCalls: 200, ResultMaxBytes: 24 << 10, LogMaxBytes: 8 << 10}

func execute(t *testing.T, rt sandbox.Runtime, code string) (string, bool) {
	t.Helper()
	c := connect(t, Options{Runtime: rt, Limits: testLimits})
	return call(t, c, "execute", map[string]any{"code": code})
}

func TestExecuteResult(t *testing.T) {
	for name, tc := range map[string]struct {
		res  *sandbox.Result
		want string
	}{
		"plain": {&sandbox.Result{Result: json.RawMessage(`{"a":"<b>&c"}`), Calls: 2}, `{"result":{"a":"<b>&c"},"calls":2}`},
		"logs":  {&sandbox.Result{Result: json.RawMessage(`[1, 2]`), Logs: "one\ntwo", Calls: 0}, `{"result":[1,2],"logs":"one\ntwo","calls":0}`},
		"truncated": {&sandbox.Result{Result: json.RawMessage(`["x"]`), Calls: 1, Truncated: true, Hint: "filter in code"},
			`{"result":["x"],"calls":1,"truncated":true,"hint":"filter in code"}`},
		"no result": {&sandbox.Result{}, `{"result":null,"calls":0}`},
	} {
		t.Run(name, func(t *testing.T) {
			rt := &stubRuntime{res: tc.res}
			text, isErr := execute(t, rt, "return 1")
			if isErr || text != tc.want {
				t.Errorf("execute = %s (isError %v), want %s", text, isErr, tc.want)
			}
			if rt.code != "return 1" {
				t.Errorf("Run got %q", rt.code)
			}
		})
	}
}

func TestExecuteError(t *testing.T) {
	se := &sandbox.ScriptError{Name: "ApiError", Message: "tags_retrieve: 404 Not Found", Frames: []sandbox.Frame{{Line: 2, Col: 7}}}
	for name, tc := range map[string]struct {
		res  *sandbox.Result
		err  error
		want string
	}{
		"script error": {&sandbox.Result{Logs: "before", Calls: 1}, se,
			`{"error":"ApiError: tags_retrieve: 404 Not Found\n    at script.ts:2:7","logs":"before","calls":1}`},
		"limit": {&sandbox.Result{Calls: 3}, fmt.Errorf("%w (limit 3)", sandbox.ErrCallLimit),
			`{"error":"the script made too many API calls (limit 3)","calls":3}`},
		"nil result": {nil, sandbox.ErrStalled, `{"error":"the script is waiting on a promise that nothing will ever settle","calls":0}`},
	} {
		t.Run(name, func(t *testing.T) {
			text, isErr := execute(t, &stubRuntime{res: tc.res, err: tc.err}, "x")
			if !isErr || text != tc.want {
				t.Errorf("execute = %s (isError %v), want %s", text, isErr, tc.want)
			}
		})
	}
}

func TestExecuteWithoutRuntime(t *testing.T) {
	c := connect(t, Options{})
	if text, isErr := call(t, c, "execute", map[string]any{"code": "return 1"}); !isErr || !strings.Contains(text, "not available") {
		t.Errorf("execute without a runtime: %q, isError %v", text, isErr)
	}
}

func TestNewNeedsLimitsWithRuntime(t *testing.T) {
	if _, err := New(Options{Artifacts: artifacts(t), Search: index(t).Search, Runtime: &stubRuntime{}}); err == nil {
		t.Error("New with a Runtime but no Limits succeeded")
	}
}

func TestExecuteTool(t *testing.T) {
	tagsOnly, err := policy.Parse("tags|op.onlyReads || op.operationId == \"tags_create\"")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		policies policy.Set
		ro       bool
	}{{"none", policy.Set{}, false}, {"default", policy.Default(), true}, {"tags only", tagsOnly, false}} {
		ro := tc.ro
		c := connect(t, Options{Runtime: &stubRuntime{}, Limits: testLimits, Policies: tc.policies})
		res, err := c.ListTools(t.Context(), mcp.ListToolsRequest{})
		if err != nil {
			t.Fatal(err)
		}
		var tool *mcp.Tool
		for i := range res.Tools {
			if res.Tools[i].Name == "execute" {
				tool = &res.Tools[i]
			}
		}
		if tool == nil {
			t.Fatal("no execute tool")
		}
		a := tool.Annotations
		if a.ReadOnlyHint == nil || *a.ReadOnlyHint != ro || a.DestructiveHint == nil || *a.DestructiveHint == ro ||
			a.IdempotentHint == nil || *a.IdempotentHint || a.OpenWorldHint == nil || !*a.OpenWorldHint {
			t.Errorf("%s: annotations %+v, want readOnly %v", tc.name, a, ro)
		}
		for _, w := range []string{"30s", "200 API calls", "24KiB", "8KiB", "api.paginate", "ApiError", "ValidationError", "RefusedError", "NotSupportedError"} {
			if !strings.Contains(tool.Description, w) {
				t.Errorf("description lacks %q: %s", w, tool.Description)
			}
		}
		if len(tool.InputSchema.Required) != 1 || tool.InputSchema.Required[0] != "code" {
			t.Errorf("required: %v", tool.InputSchema.Required)
		}
	}
}

func TestExecuteLogs(t *testing.T) {
	var buf bytes.Buffer
	c := connect(t, Options{
		Runtime: &stubRuntime{res: &sandbox.Result{Result: json.RawMessage(`"secret result"`), Logs: "secret log", Calls: 2}},
		Limits:  testLimits,
		Logger:  slog.New(slog.NewTextHandler(&buf, nil)),
	})
	call(t, c, "execute", map[string]any{"code": "secret code"})
	log := buf.String()
	for _, w := range []string{"msg=execute", "outcome=ok", "calls=2", "truncated=false", "took="} {
		if !strings.Contains(log, w) {
			t.Errorf("log lacks %q: %s", w, log)
		}
	}
	if strings.Contains(log, "secret") {
		t.Errorf("log leaks the code, result or logs: %s", log)
	}
}

func TestOutcome(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{nil, "ok"},
		{&sandbox.ScriptError{Name: "TypeError"}, "TypeError"},
		{fmt.Errorf("%w (limit 1s)", sandbox.ErrTimeout), "timeout"},
		{fmt.Errorf("%w (limit 3)", sandbox.ErrCallLimit), "call limit"},
		{sandbox.ErrStalled, "stalled"},
		{context.Canceled, "cancelled"},
		{fmt.Errorf("boom"), "error"},
	} {
		if got := outcome(tc.err); got != tc.want {
			t.Errorf("outcome(%v) = %q, want %q", tc.err, got, tc.want)
		}
	}
}
