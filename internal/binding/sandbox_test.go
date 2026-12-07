package binding

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/policy"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/sandbox"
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
const first = async (it: AsyncIterable<unknown>) => { for await (const x of it) return x; };
try { await first(api.paginate("documents_lst", {})); } catch (e) { out.push(e instanceof ValidationError, e.problems[0].path, e.problems[0].suggestions); }
try { await first(api.paginate("documents_list", {}, { max: -1 })); } catch (e) { out.push(e.problems[0].path); }
try { await api.documents_post_document_create({}, { document: "/tmp/a.pdf" }); } catch (e) { out.push(e instanceof NotSupportedError, e.operationId); }
try { await api.documents_list({}); } catch (e) {
  out.push(e instanceof ApiError, e.status, e.operationId, e.method, e.path);
}
return out;
`)
	want := `[true,"api.documnets_list is not an operation; did you mean api.documents_list?",` +
		`true,"documents_list","params.titel__icontains",["title__icontains"],` +
		`true,"operationId",["documents_list"],"opts.max",true,"documents_post_document_create",` +
		`true,0,"documents_list","GET","/api/documents/"]`
	if got := string(res.Result); got != want {
		t.Errorf("Result =\n%s\nwant\n%s", got, want)
	}
	// The rejected calls count too: the invalid one, the two invalid
	// paginates, the unsupported one and the one that failed to connect.
	// Reading a missing member calls nothing.
	if res.Calls != 5 {
		t.Errorf("Calls = %d, want 5", res.Calls)
	}
}

func TestDefaultPolicyRefusesWrites(t *testing.T) {
	b := newBinding(t, Options{Policies: policy.Default()})
	res := mustRunScript(t, b, `
try { await api.tags_create({}, { name: "x" }); } catch (e) { return [e instanceof RefusedError, e.operationId, e.refusals, e.problems]; }
`)
	want := `[true,"tags_create",[{"policy":"read-only","message":"tags_create is a write, and the server is read-only by default. To allow writes, set PAPERLESS_MCP_POLICIES (see the README)."}],null]`
	if got := string(res.Result); got != want {
		t.Errorf("Result = %s, want %s", got, want)
	}
}

func TestPoliciesSeeWhatIsSent(t *testing.T) {
	set, err := policy.Parse("scoped|op.operationId != \"documents_list\" || has(params.owner__id)\n" +
		"no-content|op.operationId != \"documents_list\" || !has(params.fields) || !(\"content\" in params.fields)")
	if err != nil {
		t.Fatal(err)
	}
	b := newBinding(t, Options{Policies: set})
	res := mustRunScript(t, b, `
const out = [];
try { await api.documents_list({ owner__id: null }); } catch (e) { out.push(e.refusals.map((r) => r.policy)); }
try { await api.documents_list({ owner__id: 1, fields: ["id,content"] }); } catch (e) { out.push(e.refusals.map((r) => r.policy)); }
return out;
`)
	if want := `[["scoped"],["no-content"]]`; string(res.Result) != want {
		t.Errorf("Result = %s, want %s", res.Result, want)
	}
}

func TestEveryPolicyAndProblemIsReported(t *testing.T) {
	set, err := policy.Parse("no-delete|op.method != \"DELETE\"\nno-tags|!(\"tags\" in op.tags)\nnamed|!has(body.name) || body.name != \"x\"")
	if err != nil {
		t.Fatal(err)
	}
	b := newBinding(t, Options{Policies: set})
	res := mustRunScript(t, b, `
const out = [];
try { await api.tags_destroy({ id: 1, idd: 2 }); } catch (e) { out.push([e.name, e.refusals.map((r) => r.policy), e.problems.map((p) => p.path), e.message]); }
try { await api.tags_create({}, { name: "x" }); } catch (e) { out.push([e.name, e.refusals.map((r) => r.policy)]); }
try { await api.correspondents_create({}, { name: "x", bogus: 1 }); } catch (e) { out.push([e.name, e.problems.map((p) => p.path)]); }
return out;
`)
	want := `[["RefusedError",["no-delete","no-tags"],["params.idd"],"tags_destroy: refused by policy no-delete: op.method != \"DELETE\"; refused by policy no-tags: !(\"tags\" in op.tags); the arguments are also invalid: params.idd unknown parameter (did you mean id?)"],` +
		`["RefusedError",["no-tags","named"]],` +
		`["ValidationError",["body.bogus"]]]`
	if got := string(res.Result); got != want {
		t.Errorf("Result =\n%s\nwant\n%s", got, want)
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

// TestPaginateRequests checks the pages paginate asks for, by recording the
// calls to tags_list in place of sending them.
func TestPaginateRequests(t *testing.T) {
	b := newBinding(t, Options{})
	cfg := b.Config(limits)
	var mu sync.Mutex
	var asked []string
	for i, f := range cfg.Funcs {
		if f.Path != "api.tags_list" {
			continue
		}
		cfg.Funcs[i].Call = func(_ context.Context, args json.RawMessage) (json.RawMessage, error) {
			var params []struct {
				Page     int  `json:"page"`
				PageSize *int `json:"page_size"`
			}
			if err := json.Unmarshal(args, &params); err != nil {
				return nil, err
			}
			size := 0
			if params[0].PageSize != nil {
				size = *params[0].PageSize
			}
			mu.Lock()
			asked = append(asked, fmt.Sprintf("%d/%d", params[0].Page, size))
			mu.Unlock()
			next := "null"
			if params[0].Page < 3 {
				next = `"more"`
			}
			return json.RawMessage(fmt.Sprintf(`{"count":6,"next":%s,"previous":null,"results":[%d,%d]}`, next, 2*params[0].Page-1, 2*params[0].Page)), nil
		}
	}
	rt, err := sandbox.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	res, err := rt.Run(context.Background(), `
const all = [];
for await (const x of api.paginate("tags_list", { page_size: undefined })) all.push(x);
const from2 = [];
for await (const x of api.paginate("tags_list", { page: 2, page_size: null }, { max: 3 })) from2.push(x);
const it = api.paginate("tags_list", { page_size: 2 })[Symbol.asyncIterator]();
const together = await Promise.all([it.next(), it.next(), it.next()]);
return [all, from2, together.map((r) => r.value)];
`)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(res.Result), `[[1,2,3,4,5,6],[3,4,5],[1,2,3]]`; got != want {
		t.Errorf("Result = %s, want %s", got, want)
	}
	want := []string{"1/100", "2/100", "3/100", "2/100", "3/100", "1/2", "2/2"}
	if !slices.Equal(asked, want) {
		t.Errorf("pages asked = %v, want %v", asked, want)
	}
}
