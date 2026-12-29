package binding

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/config"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/files"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/paperless"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/sandbox"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/spec"
)

// unreachable is a PAPERLESS_URL nothing listens on: the tests here never
// send a request, or expect sending to fail. Its path isn't part of request
// URLs: the schema's paths already carry any prefix.
const unreachable = "http://127.0.0.1:1/sub"

func model(t *testing.T) *spec.Model {
	t.Helper()
	return modelFrom(t, "../../testdata/schema.json")
}

func modelFrom(t *testing.T, path string) *spec.Model {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := spec.Build(t.Context(), raw)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func client(t *testing.T, base, token string) *paperless.Client {
	t.Helper()
	var u config.BaseURL
	if err := u.UnmarshalText([]byte(base)); err != nil {
		t.Fatal(err)
	}
	var tok config.Token
	if err := tok.UnmarshalText([]byte(token)); err != nil {
		t.Fatal(err)
	}
	return paperless.New(u, tok, 5*time.Second)
}

func newBinding(t *testing.T, opts Options) *Binding {
	t.Helper()
	b, err := New(model(t), client(t, unreachable, "test-token-value"), opts)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func hostError(t *testing.T, err error, class string) *sandbox.HostError {
	t.Helper()
	var he *sandbox.HostError
	if !errors.As(err, &he) || he.Class != class {
		t.Fatalf("error = %v, want a %s", err, class)
	}
	return he
}

func TestPrepareBuildsTheRequest(t *testing.T) {
	b := newBinding(t, Options{})
	cases := []struct {
		op, args     string
		method, path string
		query        url.Values
		body         string
	}{
		{
			op: "documents_list", args: `[{"tags__id__all":[1,2],"is_tagged":false,"title__icontains":"a,b","page_size":5}]`,
			method: "GET", path: "/api/documents/",
			query: url.Values{"tags__id__all": {"1,2"}, "is_tagged": {"false"}, "title__icontains": {"a,b"}, "page_size": {"5"}},
		},
		{
			op: "documents_list", args: `[{"fields":["id","title"]}]`,
			method: "GET", path: "/api/documents/",
			query: url.Values{"fields": {"id,title"}},
		},
		{
			op: "tasks_list", args: `[{"status":["failure","pending"]}]`,
			method: "GET", path: "/api/tasks/",
			query: url.Values{"status": {"failure", "pending"}},
		},
		{
			op: "documents_retrieve", args: `[{"id":42,"fields":["id"]}]`,
			method: "GET", path: "/api/documents/42/",
			query: url.Values{"fields": {"id"}},
		},
		{
			op: "retrieve_log", args: `[{"id":"paperless"}]`,
			method: "GET", path: "/api/logs/paperless/",
		},
		{
			op: "documents_list", args: `[null]`,
			method: "GET", path: "/api/documents/",
		},
		{
			op: "documents_list", args: `[{"correspondent__id":null}]`,
			method: "GET", path: "/api/documents/",
		},
		{
			op: "tags_create", args: `[{}, {"name":"x","color":"#ff0000"}]`,
			method: "POST", path: "/api/tags/",
			body: `{"name":"x","color":"#ff0000"}`,
		},
		{
			op: "bulk_edit", args: `[null, {"documents":[1],"method":"add_tag","parameters":{"tag":3}}]`,
			method: "POST", path: "/api/documents/bulk_edit/",
			body: `{"documents":[1],"method":"add_tag","parameters":{"tag":3}}`,
		},
		{
			op: "config_partial_update", args: `[{"id":1}, {"app_logo":null}]`,
			method: "PATCH", path: "/api/config/1/",
			body: `{"app_logo":null}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.op+" "+tc.args, func(t *testing.T) {
			req, err := b.prepare(t.Context(), b.ops[tc.op], json.RawMessage(tc.args))
			if err != nil {
				t.Fatalf("prepare() error = %v", err)
			}
			if req.Method != tc.method || req.URL.EscapedPath() != tc.path {
				t.Errorf("request = %s %s, want %s %s", req.Method, req.URL.EscapedPath(), tc.method, tc.path)
			}
			if got := req.URL.Query(); len(got)+len(tc.query) > 0 && !equalValues(got, tc.query) {
				t.Errorf("query = %v, want %v", got, tc.query)
			}
			var body string
			if req.Body != nil {
				raw, err := req.GetBody()
				if err != nil {
					t.Fatal(err)
				}
				var sb strings.Builder
				buf := make([]byte, 1024)
				for {
					n, err := raw.Read(buf)
					sb.Write(buf[:n])
					if err != nil {
						break
					}
				}
				body = sb.String()
				if ct := req.Header.Get("Content-Type"); ct != "application/json" {
					t.Errorf("Content-Type = %q", ct)
				}
			}
			if body != tc.body {
				t.Errorf("body = %s, want %s", body, tc.body)
			}
		})
	}
}

// The 3.5.1 schema accepts any string as a log ID. In 3.6.3 it is an enum.
func TestPrepareEscapesStringPath(t *testing.T) {
	m := modelFrom(t, "../../testdata/schema-3.5.1.json")
	b, err := New(m, client(t, unreachable, "test-token-value"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	op := b.ops["retrieve_log"]
	if op == nil {
		t.Fatal("no retrieve_log operation")
	}
	req, err := b.prepare(t.Context(), op, json.RawMessage(`[{"id":"a b/c"}]`))
	if err != nil {
		t.Fatal(err)
	}
	const want = "/api/logs/a%20b%2Fc/"
	if req.Method != "GET" || req.URL.RequestURI() != want || req.Body != nil {
		t.Errorf("request = %s %s, want GET %s without a body", req.Method, req.URL.RequestURI(), want)
	}
}

func equalValues(a, b url.Values) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if !slices.Equal(v, b[k]) {
			return false
		}
	}
	return true
}

func TestPrepareValidates(t *testing.T) {
	b := newBinding(t, Options{})
	cases := []struct {
		name, op, args string
		want           []Problem
	}{
		{
			name: "unknown parameter with a suggestion", op: "documents_list", args: `[{"titel__icontains":"x"}]`,
			want: []Problem{{Path: "params.titel__icontains", Message: "unknown parameter", Suggestions: []string{"title__icontains"}}},
		},
		{
			name: "a string among integer filter ids", op: "documents_list", args: `[{"tags__id__all":[1,"x"]}]`,
			want: []Problem{{Path: "params.tags__id__all[1]", Message: `must be an integer, got the string "x"`}},
		},
		{
			name: "a fractional id", op: "documents_list", args: `[{"tags__id__in":[1.5]}]`,
			want: []Problem{{Path: "params.tags__id__in[0]", Message: "must be an integer, got the number 1.5"}},
		},
		{
			name: "an integer written with an exponent", op: "documents_list", args: `[{"tags__id__in":[1e21]}]`,
			want: []Problem{{Path: "params.tags__id__in[0]", Message: "must be an integer, got the number 1e21"}},
		},
		{
			name: "no coercion of numeric strings", op: "documents_retrieve", args: `[{"id":"42"}]`,
			want: []Problem{{Path: "params.id", Message: `must be an integer, got the string "42"`}},
		},
		{
			name: "missing path parameter", op: "documents_retrieve", args: `[]`,
			want: []Problem{{Path: "params.id", Message: "is required"}},
		},
		{
			name: "an enum path value", op: "retrieve_log", args: `[{"id":"a b/c"}]`,
			want: []Problem{{Path: "params.id", Message: `must be one of "celery", "mail" or "paperless", got "a b/c"`}},
		},
		{
			name: "an enum query value", op: "tasks_list", args: `[{"status":["done"]}]`,
			want: []Problem{{Path: "params.status[0]", Message: `must be one of "failure", "pending", "revoked", "started" or "success", got "done"`}},
		},
		{
			name: "params that aren't an object", op: "documents_list", args: `[[1]]`,
			want: []Problem{{Path: "params", Message: "must be an object, got an array"}},
		},
		{
			name: "too many arguments", op: "documents_list", args: `[{}, {}, {}]`,
			want: []Problem{{Path: "arguments", Message: "takes (params?, body?), got 3 arguments"}},
		},
		{
			name: "a body for an operation without one", op: "documents_list", args: `[{}, {"a":1}]`,
			want: []Problem{{Path: "body", Message: "this operation takes no body"}},
		},
		{
			name: "missing required body", op: "tags_create", args: `[{}]`,
			want: []Problem{{Path: "body", Message: "is required"}},
		},
		{
			name: "body problems together, in order", op: "bulk_edit", args: `[{}, {"documents":[1,"2"],"metod":"add_tag","from_webui":"yes"}]`,
			want: []Problem{
				{Path: "body.documents[1]", Message: `must be an integer, got the string "2"`},
				{Path: "body.from_webui", Message: `must be a boolean, got the string "yes"`},
				{Path: "body.metod", Message: "unknown field", Suggestions: []string{"method"}},
				{Path: "body.method", Message: "is required"},
			},
		},
		{
			name: "an enum body value with a suggestion", op: "bulk_edit", args: `[{}, {"documents":[1],"method":"add_tags"}]`,
			want: []Problem{{Path: "body.method", Message: "must be one of " + methodList + `, got "add_tags"`, Suggestions: []string{"add_tag"}}},
		},
		{
			name: "null where it isn't allowed", op: "tags_create", args: `[{}, {"name":null}]`,
			want: []Problem{{Path: "body.name", Message: "must not be null"}},
		},
		{
			name: "a oneOf matching no branch", op: "config_partial_update", args: `[{"id":1}, {"archive_file_generation":"sometimes"}]`,
			want: []Problem{{Path: "body.archive_file_generation", Message: `must be one of "auto", "always", "never", "" or null, got "sometimes"`}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := b.prepare(t.Context(), b.ops[tc.op], json.RawMessage(tc.args))
			he := hostError(t, err, "ValidationError")
			got, _ := json.Marshal(he.Props["problems"])
			want, _ := json.Marshal(tc.want)
			if string(got) != string(want) {
				t.Errorf("problems =\n%s\nwant\n%s", got, want)
			}
			if he.Props["operationId"] != tc.op {
				t.Errorf("operationId = %v", he.Props["operationId"])
			}
		})
	}
}

// methodList is how the bulk_edit method enum reads in a message.
var methodList = func() string {
	return `"set_correspondent", "set_document_type", "set_storage_path", "add_tag", "remove_tag", "modify_tags", "modify_custom_fields", "set_permissions", "run_workflow", "delete", "reprocess", "rotate", "merge", "edit_pdf", "remove_password", "split" or "delete_pages"`
}()

func TestPrepareAcceptsValidOneOf(t *testing.T) {
	b := newBinding(t, Options{})
	for _, v := range []string{`"always"`, `""`, "null"} {
		if _, err := b.prepare(t.Context(), b.ops["config_partial_update"], json.RawMessage(`[{"id":1},{"archive_file_generation":`+v+`}]`)); err != nil {
			t.Errorf("archive_file_generation %s: %v", v, err)
		}
	}
}

func TestPrepareUploadsDisabled(t *testing.T) {
	b := newBinding(t, Options{})
	_, err := b.prepare(t.Context(), b.ops["documents_post_document_create"], json.RawMessage(`[{}, {"document":"/tmp/a.pdf"}]`))
	he := hostError(t, err, "ValidationError")
	if !strings.Contains(he.Message, "body.document uploads are disabled") {
		t.Errorf("message = %q", he.Message)
	}
}

func TestPrepareUploads(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	doc := filepath.Join(dir, "scan.pdf")
	if err := os.WriteFile(doc, []byte("%PDF-1.4 hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	uploads, err := files.OpenUploads([]string{dir}, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = uploads.Close() })
	b := newBinding(t, Options{Uploads: uploads})

	t.Run("refused paths are validation problems", func(t *testing.T) {
		_, err := b.prepare(t.Context(), b.ops["documents_post_document_create"], json.RawMessage(`[{}, {"document":"scan.pdf"}]`))
		he := hostError(t, err, "ValidationError")
		if !strings.Contains(he.Message, "body.document must be an absolute path") {
			t.Errorf("message = %q", he.Message)
		}
	})

	t.Run("post_document", func(t *testing.T) {
		args, _ := json.Marshal([]any{map[string]any{}, map[string]any{
			"document": doc, "title": "A title", "tags": []int{1, 2}, "correspondent": nil,
			"custom_fields": map[string]any{"3": "x"}, "archive_serial_number": 7, "from_webui": false,
		}})
		req, err := b.prepare(t.Context(), b.ops["documents_post_document_create"], args)
		if err != nil {
			t.Fatal(err)
		}
		defer req.Body.Close()
		got := readForm(t, req)
		want := map[string][]string{
			"archive_serial_number": {"7"},
			"custom_fields":         {`{"3":"x"}`},
			"document":              {"scan.pdf application/octet-stream %PDF-1.4 hello"},
			"from_webui":            {"false"},
			"tags":                  {"1", "2"},
			"title":                 {"A title"},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("form =\n%v\nwant\n%v", got, want)
		}
	})

	t.Run("app_logo is multipart, and JSON without it", func(t *testing.T) {
		args, err := json.Marshal([]any{map[string]int{"id": 1}, map[string]string{"app_logo": doc, "app_title": "x"}})
		if err != nil {
			t.Fatal(err)
		}
		req, err := b.prepare(t.Context(), b.ops["config_partial_update"], args)
		if err != nil {
			t.Fatal(err)
		}
		defer req.Body.Close()
		if got := readForm(t, req); len(got["app_logo"]) != 1 || got["app_title"][0] != "x" {
			t.Errorf("form = %v", got)
		}
		req, err = b.prepare(t.Context(), b.ops["config_partial_update"], json.RawMessage(`[{"id":1}, {"app_logo":null}]`))
		if err != nil {
			t.Fatal(err)
		}
		if ct := req.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("Content-Type = %q", ct)
		}
	})
}

// readForm reads a multipart request, checking its length, as name to
// values; a file reads as "filename content-type content".
func readForm(t *testing.T, req *http.Request) map[string][]string {
	t.Helper()
	raw, err := io.ReadAll(req.Body)
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(raw)) != req.ContentLength {
		t.Errorf("ContentLength = %d, body has %d bytes", req.ContentLength, len(raw))
	}
	_, params, err := mime.ParseMediaType(req.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	r := multipart.NewReader(bytes.NewReader(raw), params["boundary"])
	out := map[string][]string{}
	for {
		p, err := r.NextPart()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(p)
		if err != nil {
			t.Fatal(err)
		}
		v := string(data)
		if p.FileName() != "" {
			v = p.FileName() + " " + p.Header.Get("Content-Type") + " " + v
		}
		out[p.FormName()] = append(out[p.FormName()], v)
	}
}

func TestMissingSuggestsOperations(t *testing.T) {
	b := newBinding(t, Options{})
	cases := map[string]string{
		"api.documnets_list": "api.documnets_list is not an operation; did you mean api.documents_list?",
		"api.zzz":            "api.zzz is not an operation; use the search tool to find one",
	}
	for in, want := range cases {
		if got := b.missing(in); got != want {
			t.Errorf("missing(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSuggest(t *testing.T) {
	cands := []string{"title__icontains", "title__iendswith", "content__icontains", "id", "is_tagged"}
	cases := map[string][]string{
		"titel__icontains": {"title__icontains"},
		"title__contains":  {"title__icontains"},
		"content":          {"content__icontains"},
		"is_taged":         {"is_tagged"},
		"ID":               nil,
		"x":                nil,
		"zzzzzz":           nil,
	}
	for in, want := range cases {
		if got := suggest(in, cands); !slices.Equal(got, want) {
			t.Errorf("suggest(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFallbackName(t *testing.T) {
	b := newBinding(t, Options{})
	for _, tc := range []struct{ op, url, want string }{
		{"documents_thumb_retrieve", "http://x/api/documents/42/thumb/", "documents_thumb_retrieve-42"},
		{"bulk_download", "http://x/api/documents/bulk_download/", "bulk_download"},
		{"documents_download_retrieve", "http://x/api/documents/a%2Fb/download/", "documents_download_retrieve-a/b"},
	} {
		req, err := http.NewRequest(http.MethodGet, tc.url, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := fallbackName(b.ops[tc.op], req); got != tc.want {
			t.Errorf("fallbackName(%s, %s) = %q, want %q", tc.op, tc.url, got, tc.want)
		}
	}
}
