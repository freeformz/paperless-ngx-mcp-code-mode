package binding

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/paperlesstest"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/server"
)

// TestAgainstPaperless runs scripts through the binding against a real
// paperless-ngx.
func TestAgainstPaperless(t *testing.T) {
	in := paperlesstest.Start(t)
	uploadText(t, in, "invoice.txt", "an invoice")
	b, err := New(model(t), client(t, in.URL, in.Token), Options{})
	if err != nil {
		t.Fatal(err)
	}
	check := func(t *testing.T, b *Binding, code, want string) {
		t.Helper()
		res := mustRunScript(t, b, code)
		if got := string(res.Result); got != want {
			t.Errorf("Result =\n%s\nwant\n%s", got, want)
		}
	}

	t.Run("create and filter", func(t *testing.T) {
		check(t, b, `
const ids = [];
for (const name of ["alpha", "beta", "gamma", "delta", "epsilon"]) ids.push((await api.tags_create({}, { name })).id);
const page = await api.tags_list({ id__in: ids.slice(0, 3), name__icontains: "a", ordering: "name" });
return [page.count, page.results.map((t) => t.name)];
`, `[3,["alpha","beta","gamma"]]`)
	})

	t.Run("paginate across pages", func(t *testing.T) {
		res := mustRunScript(t, b, `
const names = [];
for await (const t of api.paginate("tags_list", { page_size: 2, ordering: "name" })) names.push(t.name);
const first = [];
for await (const t of api.paginate("tags_list", { page_size: 2, ordering: "name" }, { max: 3 })) first.push(t.name);
return [names, first];
`)
		want := `[["alpha","beta","delta","epsilon","gamma"],["alpha","beta","delta"]]`
		if got := string(res.Result); got != want {
			t.Errorf("Result = %s, want %s", got, want)
		}
		// 3 pages for the first loop, 2 for the second.
		if res.Calls != 5 {
			t.Errorf("Calls = %d, want 5", res.Calls)
		}
	})

	t.Run("404 is an ApiError", func(t *testing.T) {
		check(t, b, `
try { await api.tags_retrieve({ id: 99999 }); } catch (e) {
  return [e instanceof ApiError, e.status, e.operationId, e.method, e.path, typeof e.body, e.message.startsWith("tags_retrieve: 404 Not Found: {")];
}
`, `[true,404,"tags_retrieve","GET","/api/tags/99999/","object",true]`)
	})

	t.Run("a bad filter id is rejected before sending", func(t *testing.T) {
		// paperless would ignore the whole filter and return every document;
		// see https://github.com/freeformz/paperless-ngx-mcp-code-mode/issues/35.
		check(t, b, `
try { await api.documents_list({ tags__id__all: [1, "x"] }); } catch (e) { return [e.name, e.problems.map((p) => p.path)]; }
`, `["ValidationError",["params.tags__id__all[1]"]]`)
	})

	t.Run("fields are comma-joined", func(t *testing.T) {
		check(t, b, `
const page = await api.documents_list({ fields: ["id", "title"] });
return Object.keys(page.results[0]).sort();
`, `["id","title"]`)
	})

	t.Run("read-only mode", func(t *testing.T) {
		ro, err := New(model(t), client(t, in.URL, in.Token), Options{Blocked: server.ReadOnly(true)})
		if err != nil {
			t.Fatal(err)
		}
		check(t, ro, `
const out = [(await api.tags_list({ page_size: 1 })).count > 0];
try { await api.tags_create({}, { name: "zeta" }); } catch (e) { out.push(e.name); }
out.push((await api.tags_list({ name__iexact: "zeta" })).count);
return out;
`, `[true,"ReadOnlyError",0]`)
	})

	t.Run("allow-listed POSTs work in read-only mode and change nothing", func(t *testing.T) {
		ro, err := New(model(t), client(t, in.URL, in.Token), Options{Blocked: server.ReadOnly(true)})
		if err != nil {
			t.Fatal(err)
		}
		const state = `
const all = async (op) => { const out = []; for await (const x of api.paginate(op, { ordering: "id" })) out.push(x); return out; };
return [await all("documents_list"), await all("tags_list"), await all("storage_paths_list")];
`
		before := string(mustRunScript(t, ro, state).Result)
		check(t, ro, `
const doc = (await api.documents_list({ fields: ["id"] })).results[0].id;
const sel = await api.documents_selection_data_create({}, { documents: [doc] });
const path = await api.storage_paths_test({}, { document: doc, path: "{{ title }}" });
return [Array.isArray(sel.selected_tags), typeof path];
`, `[true,"string"]`)
		if after := string(mustRunScript(t, ro, state).Result); after != before {
			t.Errorf("state changed:\nbefore %s\nafter  %s", before, after)
		}
	})
}

// uploadText uploads a text file as a document and waits until paperless
// has consumed it.
func uploadText(t *testing.T, in *paperlesstest.Instance, name, text string) {
	t.Helper()
	var body bytes.Buffer
	body.WriteString("--b\r\nContent-Disposition: form-data; name=\"document\"; filename=\"" + name + "\"\r\n" +
		"Content-Type: text/plain\r\n\r\n" + text + "\r\n--b--\r\n")
	req, err := in.NewRequest(t.Context(), http.MethodPost, "/api/documents/post_document/", &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "multipart/form-data; boundary=b")
	if status, out := send(t, req); status != http.StatusOK {
		t.Fatalf("upload: %d %s", status, out)
	}
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) {
		req, err := in.NewRequest(t.Context(), http.MethodGet, "/api/documents/?fields=id", nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, out := send(t, req); !strings.Contains(out, `"count":0`) {
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal("paperless didn't consume the upload in time")
}

func send(t *testing.T, req *http.Request) (int, string) {
	t.Helper()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(out)
}
