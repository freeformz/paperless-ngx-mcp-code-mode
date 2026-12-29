package binding

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/files"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/paperlesstest"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/policy"
)

// TestAgainstPaperless runs scripts through the binding against a real
// paperless-ngx.
func TestAgainstPaperless(t *testing.T) {
	in := paperlesstest.Start(t)
	in.UploadText(t, "invoice.txt", "an invoice")
	downloads, err := files.OpenDownloads(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	uploadDir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	uploads, err := files.OpenUploads([]string{uploadDir}, downloads.Dir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = uploads.Close() })
	b, err := New(model(t), client(t, in.URL, in.Token), Options{Downloads: downloads, Uploads: uploads})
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
		// see https://github.com/freeformz/paperless-ngx-mcp-code-mode/issues/2.
		check(t, b, `
try { await api.documents_list({ tags__id__all: [1, "x"] }); } catch (e) { return [e.name, e.problems.map((p) => p.path)]; }
`, `["ValidationError",["params.tags__id__all[1]"]]`)
	})

	t.Run("trash responses are typed", func(t *testing.T) {
		// The 3.5.1 schema declares no response for either trash operation;
		// internal/spec/fixes.go supplies them.
		check(t, b, `
const doc = (await api.documents_list({ page_size: 1 })).results[0];
await api.documents_destroy({ id: doc.id });
const trashed = [];
for await (const d of api.paginate("trash_list", {})) trashed.push(d.id);
const restored = await api.trash_create({}, { action: "restore", documents: [doc.id] });
return [trashed.includes(doc.id), restored.result, restored.doc_ids.includes(doc.id)];
`, `[true,"OK",true]`)
	})

	t.Run("fields are comma-joined", func(t *testing.T) {
		check(t, b, `
const page = await api.documents_list({ fields: ["id", "title"] });
return Object.keys(page.results[0]).sort();
`, `["id","title"]`)
	})

	t.Run("the default policy is read-only", func(t *testing.T) {
		ro, err := New(model(t), client(t, in.URL, in.Token), Options{Policies: policy.Default()})
		if err != nil {
			t.Fatal(err)
		}
		check(t, ro, `
const out = [(await api.tags_list({ page_size: 1 })).count > 0];
try { await api.tags_create({}, { name: "zeta" }); } catch (e) { out.push(e.name); }
out.push((await api.tags_list({ name__iexact: "zeta" })).count);
try { await api.documents_post_document_create({}, { document: "/nowhere/x.pdf" }); } catch (e) { out.push(e.name, e.problems ?? null); }
return out;
`, `[true,"RefusedError",0,"RefusedError",null]`)
	})

	t.Run("binary responses are saved as files", func(t *testing.T) {
		res := mustRunScript(t, b, `
const id = (await api.documents_list({ title__icontains: "invoice", fields: ["id"] })).results[0].id;
return [
  id,
  await api.documents_download_retrieve({ id, original: true }),
  await api.documents_preview_retrieve({ id }),
  await api.documents_thumb_retrieve({ id }),
];
`)
		var out []json.RawMessage
		if err := json.Unmarshal(res.Result, &out); err != nil || len(out) != 4 {
			t.Fatalf("result %s: %v", res.Result, err)
		}
		var id int
		if err := json.Unmarshal(out[0], &id); err != nil {
			t.Fatal(err)
		}
		// Downloads are named "<created> <title>", and thumbnails by id.
		for i, want := range []struct{ suffix, contentType string }{
			{" invoice.txt", "text/plain"},
			{" invoice.txt", "text/plain"},
			{fmt.Sprintf("%07d.webp", id), "image/webp"},
		} {
			f := downloaded(t, downloads, out[i+1])
			if !strings.HasSuffix(f.Filename, want.suffix) {
				t.Errorf("%d: filename = %q, want …%q", i, f.Filename, want.suffix)
			}
			if !strings.HasPrefix(f.ContentType, want.contentType) {
				t.Errorf("%d: contentType = %q, want %s", i, f.ContentType, want.contentType)
			}
		}
		if got, err := os.ReadFile(downloaded(t, downloads, out[1]).Path); err != nil || string(got) != "an invoice" {
			t.Errorf("original = %q, %v", got, err)
		}
	})

	t.Run("upload with tags and custom fields", func(t *testing.T) {
		path := filepath.Join(uploadDir, "receipt.txt")
		if err := os.WriteFile(path, []byte("a receipt from the corner shop"), 0o600); err != nil {
			t.Fatal(err)
		}
		res := mustRunScript(t, b, fmt.Sprintf(`
const tag = await api.tags_create({}, { name: "uploaded" });
const field = await api.custom_fields_create({}, { name: "shop", data_type: "string" });
const task = await api.documents_post_document_create({}, {
  document: %q, title: "Corner shop receipt", tags: [tag.id], custom_fields: { [field.id]: "corner" },
});
return [task, tag.id, field.id];
`, path))
		var out []json.RawMessage
		if err := json.Unmarshal(res.Result, &out); err != nil || len(out) != 3 {
			t.Fatalf("result %s: %v", res.Result, err)
		}
		task, tag, field := string(out[0]), string(out[1]), string(out[2])
		var doc, last string
		for deadline := time.Now().Add(2 * time.Minute); time.Now().Before(deadline); time.Sleep(time.Second) {
			res := mustRunScript(t, b, `
const page = await api.tasks_list({ task_id: `+task+` });
const t = (Array.isArray(page) ? page : page.results)[0];
return t ? [t.status, t.related_document_ids?.[0] ?? null] : ["pending"];
`)
			var st []any
			if err := json.Unmarshal(res.Result, &st); err != nil {
				t.Fatal(err)
			}
			last = string(res.Result)
			// paperless 3.5 reports the status in lower case, and the
			// document in related_document_ids.
			if st[0] == "failure" {
				t.Fatalf("the upload failed: %v", st)
			}
			if st[0] == "success" {
				doc = fmt.Sprint(st[1])
				break
			}
		}
		if doc == "" {
			t.Fatalf("paperless didn't consume the upload in time; the task is %s", last)
		}
		res = mustRunScript(t, b, `
const d = await api.documents_retrieve({ id: Number(`+strconv.Quote(doc)+`) });
return [d.title, d.tags, d.custom_fields.map((f) => [f.field, f.value]), d.original_file_name];
`)
		want := `["Corner shop receipt",[` + tag + `],[[` + field + `,"corner"]],"receipt.txt"]`
		if got := string(res.Result); got != want {
			t.Errorf("document = %s, want %s", got, want)
		}
	})

	t.Run("allow-listed POSTs work in read-only mode and change nothing", func(t *testing.T) {
		ro, err := New(model(t), client(t, in.URL, in.Token), Options{Policies: policy.Default(), Downloads: downloads})
		if err != nil {
			t.Fatal(err)
		}
		const state = `
const all = async (op) => { const out = []; for await (const x of api.paginate(op, { ordering: "id" })) out.push(x); return out; };
return [await all("documents_list"), await all("tags_list"), await all("storage_paths_list")];
`
		before := string(mustRunScript(t, ro, state).Result)
		res := mustRunScript(t, ro, `
const doc = (await api.documents_list({ fields: ["id"] })).results[0].id;
const sel = await api.documents_selection_data_create({}, { documents: [doc] });
const path = await api.storage_paths_test({}, { document: doc, path: "{{ title }}" });
const zip = await api.bulk_download({}, { documents: [doc], content: "originals" });
return [Array.isArray(sel.selected_tags), typeof path, zip];
`)
		var out []json.RawMessage
		if err := json.Unmarshal(res.Result, &out); err != nil || len(out) != 3 {
			t.Fatalf("result %s: %v", res.Result, err)
		}
		if got := string(out[0]) + "," + string(out[1]); got != `true,"string"` {
			t.Errorf("selection data and storage path test: %s", got)
		}
		zip := downloaded(t, downloads, out[2])
		if zip.Filename != "documents.zip" || zip.ContentType != "application/zip" {
			t.Errorf("bulk_download: %+v", zip)
		}
		if names := zipEntries(t, zip.Path); len(names) != 1 {
			t.Errorf("the ZIP holds %q, want one document", names)
		}
		if after := string(mustRunScript(t, ro, state).Result); after != before {
			t.Errorf("state changed:\nbefore %s\nafter  %s", before, after)
		}
	})

	// Last: generating a new API token ends the one the tests use.
	t.Run("credentials never reach the script", func(t *testing.T) {
		// The token in a document stands for any response that echoes it.
		in.UploadText(t, "echo.txt", "echo "+in.Token)
		run := func(code string) string {
			t.Helper()
			res := mustRunScript(t, b, code)
			// Never print the result: it may hold the token.
			if strings.Contains(string(res.Result), in.Token) {
				t.Fatal("the result holds the server's token")
			}
			return string(res.Result)
		}
		got := run(`
const profile = await api.profile_retrieve();
const patched = await api.profile_partial_update({}, { first_name: "Redacted" });
const docs = await api.documents_list({ title__icontains: "echo" });
return [profile.auth_token, patched.auth_token, patched.first_name, typeof profile.is_mfa_enabled, docs.results.map((d) => d.content.trim())];
`)
		if want := `["[REDACTED]","[REDACTED]","Redacted","boolean",["echo [REDACTED]"]]`; got != want {
			t.Error("unexpected profile and document results")
		}
		if got := run(`return await api.profile_generate_auth_token_create();`); got != `"[REDACTED]"` {
			t.Error("the generated token isn't redacted")
		}
	})
}

// downloaded reads a DownloadedFile from a script's result and checks that
// it names a whole file inside the download directory.
func downloaded(t *testing.T, d *files.Downloads, raw json.RawMessage) files.Downloaded {
	t.Helper()
	var f files.Downloaded
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	if !strings.HasPrefix(f.Path, d.Dir()+string(filepath.Separator)) || filepath.Base(f.Path) != f.Filename {
		t.Errorf("path %s: not %s inside %s", f.Path, f.Filename, d.Dir())
	}
	info, err := os.Stat(f.Path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != f.Bytes {
		t.Errorf("%s: bytes = %d, the file has %d", f.Path, f.Bytes, info.Size())
	}
	return f
}

// zipEntries lists the files in the ZIP at path.
func zipEntries(t *testing.T, path string) []string {
	t.Helper()
	r, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var names []string
	for _, f := range r.File {
		names = append(names, f.Name)
	}
	return names
}
