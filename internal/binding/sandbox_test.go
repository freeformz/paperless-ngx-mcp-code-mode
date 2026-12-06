package binding

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/sandbox"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/spec"
)

var limits = sandbox.Limits{Timeout: 10 * time.Second, MaxCalls: 200, ResultMaxBytes: 24 << 10, LogMaxBytes: 8 << 10}

// runScript runs code against b in the sandbox.
func runScript(t *testing.T, b *Binding, code string) (*sandbox.Result, error) {
	t.Helper()
	rt, err := sandbox.New(b.Config(limits))
	if err != nil {
		t.Fatal(err)
	}
	return rt.Run(context.Background(), code)
}

func mustRunScript(t *testing.T, b *Binding, code string) *sandbox.Result {
	t.Helper()
	res, err := runScript(t, b, code)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	return res
}

func TestScriptSeesTheBinding(t *testing.T) {
	b := newBinding(t, Options{})
	res := mustRunScript(t, b, `
const out: any[] = [];
try { api.documnets_list({}); } catch (e) { out.push(e instanceof TypeError, e.message); }
try { await api.documents_list({ titel__icontains: "x" }); } catch (e) {
  out.push(e instanceof ValidationError, e.operationId, e.problems[0].path, e.problems[0].suggestions);
}
try { api.paginate("documents_retrieve", {}); } catch (e) { out.push(e instanceof ValidationError, e.problems[0].path); }
try { api.paginate("documents_list", {}, { max: -1 }); } catch (e) { out.push(e.problems[0].path); }
try { await api.documents_download_retrieve({ id: 1 }); } catch (e) { out.push(e instanceof NotSupportedError, e.operationId); }
try { await api.documents_list({}); } catch (e) {
  out.push(e instanceof ApiError, e.status, e.operationId, e.method, e.path);
}
return out;
`)
	want := `[true,"api.documnets_list is not an operation; did you mean api.documents_list?",` +
		`true,"documents_list","params.titel__icontains",["title__icontains"],` +
		`true,"operationId","opts.max",true,"documents_download_retrieve",` +
		`true,0,"documents_list","GET","/api/documents/"]`
	if got := string(res.Result); got != want {
		t.Errorf("Result =\n%s\nwant\n%s", got, want)
	}
	// The rejected calls count too: the invalid one, the unsupported one and
	// the one that failed to connect. Reading a missing member and
	// paginate's own checks call nothing.
	if res.Calls != 3 {
		t.Errorf("Calls = %d, want 3", res.Calls)
	}
}

func TestReadOnlyBlocksWrites(t *testing.T) {
	b := newBinding(t, Options{Blocked: func(op spec.Operation) bool { return op.IsWrite }})
	res := mustRunScript(t, b, `
try { await api.tags_create({}, { name: "x" }); } catch (e) { return [e instanceof ReadOnlyError, e.operationId, e.message]; }
`)
	want := `[true,"tags_create","tags_create is a write, and PAPERLESS_MCP_READ_ONLY is on"]`
	if got := string(res.Result); got != want {
		t.Errorf("Result = %s, want %s", got, want)
	}
}

func TestNetworkErrorsKeepTheTokenOut(t *testing.T) {
	const token = "very-secret-token-1234"
	// A token can't appear in a URL error unless it is in the URL; put it in
	// the host name to check that Scrub runs anyway.
	b, err := New(model(t), client(t, "http://"+token+".invalid", token), Options{})
	if err != nil {
		t.Fatal(err)
	}
	res := mustRunScript(t, b, `try { await api.documents_list(); } catch (e) { return [e.status, e.message]; }`)
	if s := string(res.Result); strings.Contains(s, token) || !strings.Contains(s, "[REDACTED]") {
		t.Errorf("Result = %s, want the token redacted", s)
	}
}
