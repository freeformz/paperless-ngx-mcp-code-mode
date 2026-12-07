package server

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/evanw/esbuild/pkg/api"
	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/search"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/spec"
)

var update = flag.Bool("update", false, "rewrite the golden files")

const goldenDescribe = "../../testdata/golden/describe.txt"

// fixture builds the Artifacts for testdata/schema.json once.
var fixture = sync.OnceValues(func() (*spec.Artifacts, error) {
	raw, err := os.ReadFile("../../testdata/schema.json")
	if err != nil {
		return nil, err
	}
	m, _, err := spec.Build(context.Background(), raw)
	if err != nil {
		return nil, err
	}
	dts, err := spec.DTS(m)
	if err != nil {
		return nil, err
	}
	return &spec.Artifacts{Model: m, DTS: dts}, nil
})

// fixtureIndex is the search index of the fixture, built once.
var fixtureIndex = sync.OnceValues(func() (*search.Index, error) {
	a, err := fixture()
	if err != nil {
		return nil, err
	}
	return search.Build(a.Model)
})

func index(t *testing.T) *search.Index {
	t.Helper()
	x, err := fixtureIndex()
	if err != nil {
		t.Fatal(err)
	}
	return x
}

func artifacts(t *testing.T) *spec.Artifacts {
	t.Helper()
	a, err := fixture()
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// connect starts the server with opts and returns an initialized client.
func connect(t *testing.T, opts Options) *client.Client {
	t.Helper()
	if opts.Artifacts == nil {
		opts.Artifacts = artifacts(t)
	}
	if opts.Search == nil {
		opts.Search = index(t).Search
	}
	s, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	c, err := client.NewInProcessClient(s)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	if err := c.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	init := mcp.InitializeRequest{}
	init.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	init.Params.ClientInfo = mcp.Implementation{Name: "test", Version: "0"}
	res, err := c.Initialize(t.Context(), init)
	if err != nil {
		t.Fatal(err)
	}
	if res.ServerInfo.Name != Name || res.Instructions != Instructions {
		t.Fatalf("initialize: server %q, instructions %q", res.ServerInfo.Name, res.Instructions)
	}
	return c
}

// call calls tool with args and returns its text and whether it is an error
// result. A protocol error fails t: every failure must be a tool result.
func call(t *testing.T, c *client.Client, tool string, args map[string]any) (string, bool) {
	t.Helper()
	req := mcp.CallToolRequest{}
	req.Params.Name = tool
	req.Params.Arguments = args
	res, err := c.CallTool(t.Context(), req)
	if err != nil {
		t.Fatalf("%s(%v): protocol error %v", tool, args, err)
	}
	var b strings.Builder
	for _, content := range res.Content {
		text, ok := content.(mcp.TextContent)
		if !ok {
			t.Fatalf("%s(%v): content %T, want text", tool, args, content)
		}
		b.WriteString(text.Text)
	}
	return b.String(), res.IsError
}

func describe(t *testing.T, c *client.Client, args map[string]any) string {
	t.Helper()
	text, isErr := call(t, c, "describe", args)
	if isErr {
		t.Fatalf("describe(%v): %s", args, text)
	}
	return text
}

func TestNewWithoutModel(t *testing.T) {
	if _, err := New(Options{}); err == nil {
		t.Error("New without artifacts succeeded")
	}
	if _, err := New(Options{Artifacts: artifacts(t)}); err == nil {
		t.Error("New without Search succeeded")
	}
}

func TestTools(t *testing.T) {
	c := connect(t, Options{})
	res, err := c.ListTools(t.Context(), mcp.ListToolsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
		ro := tool.Annotations.ReadOnlyHint != nil && *tool.Annotations.ReadOnlyHint
		if want := tool.Name != "execute"; ro != want {
			t.Errorf("%s: readOnlyHint %v, want %v", tool.Name, ro, want)
		}
	}
	slices.Sort(names)
	if want := []string{"describe", "execute", "search"}; !slices.Equal(names, want) {
		t.Errorf("tools %v, want %v", names, want)
	}
	for _, args := range []map[string]any{{}, {"code": 7}, {"code": "return 1", "extra": true}} {
		if text, isErr := call(t, c, "execute", args); !isErr || !strings.Contains(text, "input schema validation failed") {
			t.Errorf("execute(%v): %q, isError %v; want the input rejected", args, text, isErr)
		}
	}
}

// TestDescribeEverything is phase 1's exit check: describe works for every
// operation and every schema at every depth, the signatures parse as
// TypeScript, and every type a result names can be described in turn.
func TestDescribeEverything(t *testing.T) {
	a := artifacts(t)
	c := connect(t, Options{})
	named := map[string]bool{}
	largest := make([]struct {
		name  string
		bytes int
	}, maxDepth+1)
	check := func(name string, depth int, text string) {
		code, _, _ := strings.Cut(text, "\nNotes:")
		code, _, _ = strings.Cut(code, "\nTypes by name:")
		if _, ok := a.Model.Schemas[name]; !ok && name != "DownloadedFile" {
			code = "interface Api {\n" + code + "\n}\n"
		}
		parseTS(t, fmt.Sprintf("%s@%d", name, depth), code)
		if _, list, ok := strings.Cut(text, "\nTypes by name: "); ok {
			list, _, _ = strings.Cut(list, ".")
			for n := range strings.SplitSeq(list, ", ") {
				named[n] = true
			}
		}
		if len(text) > largest[depth].bytes {
			largest[depth].name, largest[depth].bytes = name, len(text)
		}
	}
	for depth := range maxDepth + 1 {
		for _, op := range a.Model.Operations {
			text := describe(t, c, map[string]any{"operation": op.ID, "depth": depth})
			if !strings.Contains(text, op.ID+"(") {
				t.Errorf("%s at depth %d: no signature in %q", op.ID, depth, text)
			}
			check(op.ID, depth, text)
		}
		for name := range a.Model.Schemas {
			text := describe(t, c, map[string]any{"operation": name, "depth": depth})
			check(name, depth, text)
		}
	}
	for name := range named {
		describe(t, c, map[string]any{"operation": name})
	}
	for depth, l := range largest {
		t.Logf("largest at depth %d: %s, %d bytes", depth, l.name, l.bytes)
	}
}

// parseTS fails t if esbuild can't parse src as TypeScript.
func parseTS(t *testing.T, name, src string) {
	t.Helper()
	res := api.Transform(src, api.TransformOptions{Loader: api.LoaderTS, Sourcefile: name})
	for _, e := range res.Errors {
		t.Errorf("%s: %s\n%s", name, e.Text, src)
	}
}

func TestDescribeNames(t *testing.T) {
	a := artifacts(t)
	for _, op := range a.Model.Operations {
		if _, ok := a.Model.Schemas[op.ID]; ok {
			t.Errorf("operation %s has a schema's name; describe can't show that schema", op.ID)
		}
	}
	c := connect(t, Options{})
	bare := describe(t, c, map[string]any{"operation": "Document"})
	ref := describe(t, c, map[string]any{"operation": "#/components/schemas/Document"})
	if bare != ref || !strings.HasPrefix(bare, "interface Document {") && !strings.Contains(bare, "\ninterface Document {") {
		t.Errorf("Document: %q and %q", bare, ref)
	}
	if text := describe(t, c, map[string]any{"operation": "DownloadedFile"}); !strings.Contains(text, "interface DownloadedFile") {
		t.Errorf("DownloadedFile: %q", text)
	}
	// Depth defaults to 1.
	if def, one := describe(t, c, map[string]any{"operation": "documents_list"}),
		describe(t, c, map[string]any{"operation": "documents_list", "depth": 1}); def != one {
		t.Error("describe without depth differs from depth 1")
	}
}

func TestDescribeNotes(t *testing.T) {
	c := connect(t, Options{ReadOnly: true})
	for _, tc := range []struct {
		op      string
		want    []string
		notWant []string
	}{
		{"documents_download_retrieve", []string{"Binary response", "DownloadedFile"}, []string{"Write:"}},
		{"documents_list", []string{"Paginated", `api.paginate("documents_list"`}, []string{"Write:"}},
		{"documents_post_document_create", []string{"Write:", "Upload:", "PAPERLESS_MCP_UPLOAD_DIRS", "Blocked"}, nil},
		{"documents_selection_data_create", []string{"Write:", "Allowed in read-only mode: it only counts"}, []string{"Blocked"}},
		{"config_update", []string{"Upload:"}, nil},
		{"documents_partial_update", []string{"Write:", "Blocked: PAPERLESS_MCP_READ_ONLY"}, []string{"Upload:"}},
		{"documents_email_document", []string{"Deprecated."}, nil},
		{"tags_retrieve", nil, []string{"Notes:"}},
	} {
		text := describe(t, c, map[string]any{"operation": tc.op})
		for _, w := range tc.want {
			if !strings.Contains(text, w) {
				t.Errorf("%s: no %q in\n%s", tc.op, w, text)
			}
		}
		for _, w := range tc.notWant {
			if strings.Contains(text, w) {
				t.Errorf("%s: %q in\n%s", tc.op, w, text)
			}
		}
	}
}

func TestDescribeAllowedOutsideReadOnly(t *testing.T) {
	c := connect(t, Options{})
	if text := describe(t, c, map[string]any{"operation": "storage_paths_test"}); strings.Contains(text, "Allowed") || strings.Contains(text, "Blocked") {
		t.Errorf("read-only notes outside read-only mode:\n%s", text)
	}
}

func TestReadOnly(t *testing.T) {
	ops := map[string]spec.Operation{}
	for _, op := range artifacts(t).Model.Operations {
		ops[op.ID] = op
	}
	for _, tc := range []struct {
		op        string
		on, block bool
	}{
		{"tags_list", true, false},
		{"tags_create", true, true},
		{"documents_destroy", true, true},
		{"documents_chat_create", true, true},
		{"mail_account_test", true, true},
		{"token_create", true, true},
		{"documents_selection_data_create", true, false},
		{"storage_paths_test", true, false},
		{"bulk_download", true, false},
		{"tags_create", false, false},
	} {
		op, ok := ops[tc.op]
		if !ok {
			t.Fatalf("no operation %s", tc.op)
		}
		if got := ReadOnly(tc.on)(op); got != tc.block {
			t.Errorf("ReadOnly(%v)(%s) = %v, want %v", tc.on, tc.op, got, tc.block)
		}
	}
}

func TestMissingFromAllowList(t *testing.T) {
	m := artifacts(t).Model
	if missing := MissingFromAllowList(m); len(missing) != 0 {
		t.Errorf("allow-listed operations missing from the fixture: %v", missing)
	}
	trimmed := *m
	trimmed.Operations = slices.DeleteFunc(slices.Clone(m.Operations), func(op spec.Operation) bool { return op.ID == "storage_paths_test" })
	if missing := MissingFromAllowList(&trimmed); !slices.Equal(missing, []string{"storage_paths_test"}) {
		t.Errorf("MissingFromAllowList = %v, want [storage_paths_test]", missing)
	}
}

func TestDescribeErrors(t *testing.T) {
	c := connect(t, Options{})
	for _, args := range []map[string]any{
		{},
		{"operation": ""},
		{"operation": 7},
		{"operation": "documents_list", "depth": -1},
		{"operation": "documents_list", "depth": 4},
		{"operation": "documents_list", "depth": 1.5},
		{"operation": "documents_list", "depth": "2"},
		{"operation": "documents_list", "depth": true},
		{"operation": "documents_list", "operationId": "documents_list"},
	} {
		if text, isErr := call(t, c, "describe", args); !isErr {
			t.Errorf("describe(%v) succeeded: %.80q", args, text)
		}
	}

	text, isErr := call(t, c, "describe", map[string]any{"operation": "documents_lst"})
	if !isErr || !strings.Contains(text, `no operation or schema named "documents_lst"`) || strings.Contains(text, "did you mean") {
		t.Errorf("unknown name without Suggest: %q", text)
	}

	c = connect(t, Options{Suggest: index(t).Suggest})
	text, isErr = call(t, c, "describe", map[string]any{"operation": "documents_lst"})
	if !isErr || !strings.Contains(text, "did you mean documents_list") {
		t.Errorf("unknown name with the index's Suggest: %q", text)
	}
	text, isErr = call(t, c, "describe", map[string]any{"operation": "#/components/schemas/Documnet"})
	if !isErr || !strings.Contains(text, "did you mean Document") {
		t.Errorf("unknown schema reference with the index's Suggest: %q", text)
	}

	var asked string
	c = connect(t, Options{Suggest: func(_ context.Context, name string, limit int) ([]string, error) {
		asked = fmt.Sprintf("%s/%d", name, limit)
		return []string{"documents_list", "documents_retrieve"}, nil
	}})
	text, isErr = call(t, c, "describe", map[string]any{"operation": "documents_lst"})
	if !isErr || !strings.Contains(text, "did you mean documents_list, documents_retrieve?") || asked != "documents_lst/5" {
		t.Errorf("unknown name with Suggest: %q, asked %q", text, asked)
	}

	c = connect(t, Options{Suggest: func(context.Context, string, int) ([]string, error) {
		return nil, errors.New("index unavailable")
	}})
	if text, isErr := call(t, c, "describe", map[string]any{"operation": "nope"}); !isErr || strings.Contains(text, "did you mean") {
		t.Errorf("unknown name with a failing Suggest: %q", text)
	}
}

func TestSearch(t *testing.T) {
	c := connect(t, Options{ReadOnly: true})
	text, isErr := call(t, c, "search", map[string]any{"query": "add tag"})
	if isErr {
		t.Fatal(text)
	}
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) != defaultLimit {
		t.Errorf("%d lines, want %d:\n%s", len(lines), defaultLimit, text)
	}
	if !slices.ContainsFunc(lines, func(l string) bool {
		return strings.HasPrefix(l, "bulk_edit POST /api/documents/bulk_edit/ — Perform a bulk edit") &&
			strings.HasSuffix(l, " [write] [blocked]")
	}) {
		t.Errorf("no bulk_edit line, with its marks:\n%s", text)
	}
	text, _ = call(t, c, "search", map[string]any{"query": "documents_list", "limit": 1})
	if want := "documents_list GET /api/documents/ — Document views including search\n"; text != want {
		t.Errorf("documents_list: %q, want %q", text, want)
	}
	text, _ = call(t, c, "search", map[string]any{"query": "storage_paths_test", "limit": 1})
	if !strings.HasPrefix(text, "storage_paths_test POST") || !strings.HasSuffix(strings.TrimSpace(text), " [write]") {
		t.Errorf("an allowed POST in read-only mode: %q", text)
	}
	text, _ = call(t, c, "search", map[string]any{"query": "email document", "limit": 1})
	if !strings.HasSuffix(strings.TrimSpace(text), "[write] [blocked] [deprecated]") {
		t.Errorf("email document: %q", text)
	}
	text, isErr = call(t, c, "search", map[string]any{"query": "xyzzy"})
	if isErr || !strings.HasPrefix(text, "No operations match") {
		t.Errorf("no hits: %q, error %v", text, isErr)
	}
	for _, args := range []map[string]any{
		{},
		{"query": ""},
		{"query": "!!!"},
		{"query": "tag", "limit": 0},
		{"query": "tag", "limit": 51},
		{"query": "tag", "limit": 1.5},
		{"query": "tag", "filter": "x"},
	} {
		if text, isErr := call(t, c, "search", args); !isErr {
			t.Errorf("search(%v) succeeded: %.80q", args, text)
		}
	}
	failing := connect(t, Options{Search: func(context.Context, string, int) ([]string, error) {
		return []string{"no_such_operation"}, nil
	}})
	if text, isErr := call(t, failing, "search", map[string]any{"query": "x"}); isErr || !strings.HasPrefix(text, "No operations match") {
		t.Errorf("unknown ids: %q", text)
	}
}

func TestSummary(t *testing.T) {
	long := strings.Repeat("word ", 30)
	for _, tc := range []struct {
		op   spec.Operation
		want string
	}{
		{spec.Operation{}, ""},
		{spec.Operation{Summary: "S", Description: "D"}, "S"},
		{spec.Operation{Description: "first\nsecond"}, "first"},
		{spec.Operation{Description: long}, strings.TrimSpace(strings.Repeat("word ", 20)) + "…"},
		{spec.Operation{Description: strings.Repeat("é", 80)}, strings.Repeat("é", 50) + "…"},
	} {
		if got := summary(tc.op); got != tc.want {
			t.Errorf("summary(%q) = %q, want %q", tc.op.Description, got, tc.want)
		}
	}
}

// goldenNames are described in describe.txt. They leave out the read-only
// POSTs #12 may allow, whose notes will change.
var goldenNames = []string{
	"bulk_edit",
	"documents_download_retrieve",
	"documents_list",
	"documents_partial_update",
	"documents_post_document_create",
	"mail_rules_create",
	"Document",
	"WorkflowTrigger",
}

func TestDescribeGolden(t *testing.T) {
	c := connect(t, Options{ReadOnly: true})
	var b strings.Builder
	for _, name := range goldenNames {
		fmt.Fprintf(&b, "==== describe({operation: %q})\n%s\n", name, describe(t, c, map[string]any{"operation": name}))
	}
	got := []byte(b.String())
	if *update {
		if err := os.MkdirAll(filepath.Dir(goldenDescribe), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(goldenDescribe, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(goldenDescribe)
	if err != nil {
		t.Fatalf("%v; run go test ./internal/server -run TestDescribeGolden -update", err)
	}
	if string(got) != string(want) {
		t.Errorf("describe output differs from %s; review the change, then run go test ./internal/server -run TestDescribeGolden -update", goldenDescribe)
	}
}

// TestBudget keeps the context every session loads small (PRD 6).
func TestBudget(t *testing.T) {
	def, err := json.Marshal(describeTool)
	if err != nil {
		t.Fatal(err)
	}
	sdef, err := json.Marshal(searchTool)
	if err != nil {
		t.Fatal(err)
	}
	edef, err := json.Marshal(newExecuteTool(Options{Limits: testLimits}))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("instructions: %d bytes; describe definition: %d bytes; search definition: %d bytes; execute definition: %d bytes; total %d",
		len(Instructions), len(def), len(sdef), len(edef), len(Instructions)+len(def)+len(sdef)+len(edef))
	if len(edef) > 1200 {
		t.Errorf("the execute definition is %d bytes, over the 1200 budget", len(edef))
	}
	if len(sdef) > 1200 {
		t.Errorf("the search definition is %d bytes, over the 1200 budget", len(sdef))
	}
	if len(Instructions) > 1200 {
		t.Errorf("instructions are %d bytes, over the 1200 budget (about 300 tokens)", len(Instructions))
	}
	if len(def) > 1600 {
		t.Errorf("the describe definition is %d bytes, over the 1600 budget", len(def))
	}
}
