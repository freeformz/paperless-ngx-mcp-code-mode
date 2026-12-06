package spec

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/evanw/esbuild/pkg/api"
)

const (
	goldenDTS        = "../../testdata/golden/api.d.ts"
	goldenSignatures = "../../testdata/golden/signatures.txt"
)

// signatureOps are rendered at several depths in signatures.txt, to show
// what describe's depth limit does to them.
var signatureOps = []string{
	"bulk_edit",
	"documents_download_retrieve",
	"documents_list",
	"documents_partial_update",
	"documents_post_document_create",
	"mail_rules_create",
}

// checkGolden compares got with the golden file at path, after rewriting it
// under -update.
func checkGolden(t *testing.T, path string, got []byte) {
	t.Helper()
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v; run go test ./internal/spec -run %s -update", err, t.Name())
	}
	if !bytes.Equal(got, want) {
		t.Errorf("the output differs from %s; review the change, then run go test ./internal/spec -run %s -update", path, t.Name())
	}
}

func fixtureDTS(t *testing.T) (*Model, string) {
	t.Helper()
	m, _ := buildFixture(t)
	dts, err := DTS(m)
	if err != nil {
		t.Fatal(err)
	}
	return m, string(dts)
}

func fixtureSignatures(t *testing.T, m *Model) string {
	t.Helper()
	ops := map[string]Operation{}
	for _, o := range m.Operations {
		ops[o.ID] = o
	}
	var b strings.Builder
	for _, id := range signatureOps {
		op, ok := ops[id]
		if !ok {
			t.Fatalf("no operation %s in the fixture", id)
		}
		for depth := range 3 {
			sig, err := Renderer{Model: m, Depth: depth}.Signature(op)
			if err != nil {
				t.Fatal(err)
			}
			fmt.Fprintf(&b, "// %s, depth %d\n%s\n\n", id, depth, sig)
		}
	}
	return b.String()
}

func TestDTSGolden(t *testing.T) {
	m, dts := fixtureDTS(t)
	t.Run("api.d.ts", func(t *testing.T) { checkGolden(t, goldenDTS, []byte(dts)) })
	t.Run("signatures", func(t *testing.T) { checkGolden(t, goldenSignatures, []byte(fixtureSignatures(t, m))) })
}

// parseTS fails t if esbuild can't parse src as TypeScript.
func parseTS(t *testing.T, name, src string) {
	t.Helper()
	res := api.Transform(src, api.TransformOptions{Loader: api.LoaderTS, Sourcefile: name})
	for _, e := range res.Errors {
		line := ""
		if e.Location != nil {
			line = fmt.Sprintf("%d: %s", e.Location.Line, e.Location.LineText)
		}
		t.Errorf("%s: %s (line %s)", name, e.Text, line)
	}
}

func TestDTSParses(t *testing.T) {
	m, dts := fixtureDTS(t)
	parseTS(t, "api.d.ts", dts)
	for _, op := range m.Operations {
		for depth := range 3 {
			sig, err := Renderer{Model: m, Depth: depth}.Signature(op)
			if err != nil {
				t.Fatal(err)
			}
			parseTS(t, fmt.Sprintf("%s at depth %d", op.ID, depth), "interface Api {\n"+sig+"\n}\n")
		}
	}
}

func TestDTSFixture(t *testing.T) {
	m, dts := fixtureDTS(t)
	for _, op := range m.Operations {
		if n := strings.Count(dts, "\n  "+op.ID+"("); n != 1 {
			t.Errorf("%s appears %d times in Api, want 1", op.ID, n)
		}
	}
	for name := range m.Schemas {
		if !strings.Contains(dts, "\ninterface "+name+" {") && !strings.Contains(dts, "\ntype "+name+" = ") {
			t.Errorf("component %s isn't declared", name)
		}
	}
	r := Renderer{Model: m}
	for _, op := range m.Operations {
		sig, err := r.Signature(op)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.HasSuffix(sig, "Promise<DownloadedFile>;"); got != op.IsBinaryResponse {
			t.Errorf("%s returns DownloadedFile: %v, want %v", op.ID, got, op.IsBinaryResponse)
		}
	}
	if n := strings.Count(dts, uploadNote); n != 4 {
		t.Errorf("%d fields carry the upload note, want 4 (document and app_logo in the request components)", n)
	}
	if strings.Contains(dts, "9223372036854775807") || strings.Contains(dts, "9223372036854775808") {
		t.Error("the 64-bit integer bounds should be left out")
	}
}

// testModel is a small model for the renderer tests.
func testModel() *Model {
	str := &Schema{Type: "string"}
	return &Model{
		Schemas: map[string]*Schema{
			"A":        {Type: "object", Properties: map[string]*Schema{"b": {Ref: "B"}}, Required: []string{"b"}},
			"B":        {Type: "object", Properties: map[string]*Schema{"a": {Ref: "A", Nullable: true}}},
			"Status":   {Type: "string", Enum: []any{"open", "closed"}, Description: "*/ ends a comment"},
			"Blank":    {Enum: []any{""}},
			"Null":     {Enum: []any{nil}},
			"Thing":    {Type: "object", Properties: map[string]*Schema{"id": {Type: "integer", ReadOnly: true}, "my-name": str}},
			"Map":      {Type: "object", AdditionalProperties: &Schema{Type: "integer"}},
			"Anything": {},
		},
	}
}

func TestRendererType(t *testing.T) {
	m := testModel()
	tests := map[string]struct {
		s     *Schema
		depth int
		want  string
	}{
		"named":            {&Schema{Ref: "A"}, 0, "A"},
		"nullable ref":     {&Schema{Ref: "A", Nullable: true}, 0, "A | null"},
		"enum":             {&Schema{Ref: "Status"}, 1, `"open" | "closed"`},
		"null in a union":  {&Schema{OneOf: []*Schema{{Ref: "Status"}, {Ref: "Blank"}, {Ref: "Null"}}, Nullable: true}, 0, "Status | Blank | Null"},
		"array of union":   {&Schema{Type: "array", Items: &Schema{OneOf: []*Schema{{Type: "string"}, {Type: "integer"}}}}, 0, "(string | number)[]"},
		"intersection":     {&Schema{AllOf: []*Schema{{Ref: "A"}, {OneOf: []*Schema{{Ref: "B"}, {Ref: "Thing"}}}}}, 0, "A & (B | Thing)"},
		"map":              {&Schema{Ref: "Map"}, 1, "{\n  [key: string]: number;\n}"},
		"empty object":     {&Schema{Type: "object"}, 0, "{ [key: string]: unknown }"},
		"anything":         {&Schema{Ref: "Anything"}, 1, "unknown"},
		"nil":              {nil, 0, "unknown"},
		"quoted, readonly": {&Schema{Ref: "Thing"}, 1, "{\n  readonly id?: number;\n  \"my-name\"?: string;\n}"},
		"cycle ends at a name": {&Schema{Ref: "A"}, 3,
			"{\n  b: {\n    a?: {\n      b: B;\n    } | null;\n  };\n}"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := Renderer{Model: m, Depth: tt.depth}.Type(tt.s)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Type() =\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestRendererSignature(t *testing.T) {
	m := testModel()
	ok := []Response{{Status: "200", ContentType: "application/json", Schema: &Schema{Ref: "Thing"}}}
	tests := map[string]struct {
		op   Operation
		want string
	}{
		"no params, no body": {Operation{ID: "a", Method: "GET", Path: "/a/", Responses: ok},
			"/** GET /a/ */\na(params?: {}): Promise<Thing>;"},
		"required body makes params required": {Operation{ID: "a", Method: "POST", Path: "/a/", Summary: "Make one.",
			Body: &Body{Required: true, Schema: &Schema{Ref: "A"}}, Responses: []Response{{Status: "204"}}},
			"/**\n * Make one.\n *\n * POST /a/\n */\na(params: {}, body: A): Promise<void>;"},
		"optional params and body": {Operation{ID: "a", Method: "PATCH", Path: "/a/",
			Params: []Param{{Name: "q", In: "query", Description: "Filter. */", Schema: &Schema{Type: "string", MinLength: 1}}},
			Body:   &Body{Schema: &Schema{Ref: "B"}}, Responses: ok},
			"/** PATCH /a/ */\na(params?: {\n  /**\n   * Filter. *\\/\n   * @minLength 1\n   */\n  q?: string;\n}, body?: B): Promise<Thing>;"},
		"binary": {Operation{ID: "a", Method: "GET", Path: "/a/{id}/", IsBinaryResponse: true,
			Params:    []Param{{Name: "id", In: "path", Required: true, Schema: &Schema{Type: "integer"}}},
			Responses: []Response{{Status: "200", ContentType: "application/pdf", Schema: &Schema{Type: "string", Format: "binary"}}}},
			"/** GET /a/{id}/ */\na(params: {\n  id: number;\n}): Promise<DownloadedFile>;"},
		"distinct 2xx results": {Operation{ID: "a", Method: "POST", Path: "/a/", Deprecated: true, Responses: []Response{
			{Status: "200", Schema: &Schema{Ref: "A"}}, {Status: "201", Schema: &Schema{Ref: "B"}}, {Status: "202", Schema: &Schema{Ref: "A"}},
			{Status: "400", Schema: &Schema{Ref: "Thing"}}}},
			"/**\n * POST /a/\n * @deprecated\n */\na(params?: {}): Promise<A | B>;"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := Renderer{Model: m}.Signature(tt.op)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Signature() =\n%s\nwant\n%s", got, tt.want)
			}
			parseTS(t, name, "interface Api {\n"+got+"\n}\n")
		})
	}
}

func TestDTSEscapesComments(t *testing.T) {
	dts, err := DTS(testModel())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(dts), "/** *\\/ ends a comment */") {
		t.Errorf("the component description isn't escaped:\n%s", dts)
	}
	parseTS(t, "test model", string(dts))
}

func TestDTSRejects(t *testing.T) {
	tests := map[string]struct {
		m    *Model
		want string
	}{
		"no model":         {nil, "no model"},
		"dangling ref":     {&Model{Schemas: map[string]*Schema{"A": {Type: "array", Items: &Schema{Ref: "Missing"}}}}, `unknown component "Missing"`},
		"invalid name":     {&Model{Schemas: map[string]*Schema{"Not-A-Name": {Type: "string"}}}, "valid TypeScript type name"},
		"reserved name":    {&Model{Schemas: map[string]*Schema{"string": {Type: "string"}}}, "valid TypeScript type name"},
		"unsupported type": {&Model{Schemas: map[string]*Schema{"A": {Type: "file"}}}, `unsupported schema type "file"`},
		"dangling ref in an operation": {&Model{Operations: []Operation{{ID: "a", Method: "GET", Path: "/a/",
			Params: []Param{{Name: "x", In: "query", Schema: &Schema{Ref: "Missing"}}}}}}, `a: parameter "x"`},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := DTS(tt.m)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("DTS() = %v, want an error containing %q", err, tt.want)
			}
		})
	}
}

// TestRendererNamed checks, for every operation and component at depths 0
// to 3, that Describe and Declaration report exactly the types their text
// names.
func TestRendererNamed(t *testing.T) {
	m, _ := buildFixture(t)
	known := map[string]bool{"DownloadedFile": true}
	for name := range m.Schemas {
		known[name] = true
	}
	for depth := range 4 {
		r := Renderer{Model: m, Depth: depth}
		for _, op := range m.Operations {
			text, names, err := r.Describe(op)
			if err != nil {
				t.Fatal(err)
			}
			if sig, _ := r.Signature(op); sig != text {
				t.Errorf("%s, depth %d: Describe's text differs from Signature's", op.ID, depth)
			}
			checkNamed(t, fmt.Sprintf("%s, depth %d", op.ID, depth), known, text, names)
		}
		for name := range m.Schemas {
			text, names, err := r.Declaration(name)
			if err != nil {
				t.Fatal(err)
			}
			// The declared name itself isn't a reference.
			text = strings.Replace(text, "interface "+name+" ", "interface _ ", 1)
			text = strings.Replace(text, "type "+name+" = ", "type _ = ", 1)
			checkNamed(t, fmt.Sprintf("%s, depth %d", name, depth), known, text, names)
		}
	}
	if _, _, err := (Renderer{Model: m}).Declaration("NoSuchThing"); err == nil {
		t.Error("Declaration of an unknown name succeeded")
	}
	text, names, err := Renderer{Model: m}.Declaration("DownloadedFile")
	if err != nil || !strings.Contains(text, "interface DownloadedFile") || len(names) != 0 {
		t.Errorf("Declaration(DownloadedFile) = %q, %v, %v", text, names, err)
	}
}

var (
	commentRE = regexp.MustCompile(`(?s)/\*.*?\*/`)
	stringRE  = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)
	identRE   = regexp.MustCompile(`[A-Za-z_$][A-Za-z0-9_$]*`)
)

// checkNamed fails t unless names are exactly the known types that text,
// without its comments and string literals, refers to.
func checkNamed(t *testing.T, what string, known map[string]bool, text string, names []string) {
	t.Helper()
	text = stringRE.ReplaceAllString(commentRE.ReplaceAllString(text, ""), "")
	want := map[string]bool{}
	for _, id := range identRE.FindAllString(text, -1) {
		if known[id] {
			want[id] = true
		}
	}
	got := map[string]bool{}
	for _, n := range names {
		got[n] = true
	}
	if !maps.Equal(got, want) {
		t.Errorf("%s: names %v, the text refers to %v", what, slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)))
	}
}

func TestDTSDeclaresPaginate(t *testing.T) {
	m, _ := buildFixture(t)
	out, err := DTS(m)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, want := range []string{
		"\n  paginate<K extends PaginatedOperation>(operationId: K, ...args: PaginateArgs<K>)",
		"): AsyncIterable<PageItem<K>>;\n",
		"type PaginatedOperation =\n  | \"correspondents_list\"\n",
		"\n  | \"documents_list\"\n",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("the declarations lack %q", want)
		}
	}
	if strings.Contains(s, "| \"documents_retrieve\"") {
		t.Error("PaginatedOperation lists documents_retrieve, which isn't paginated")
	}
}
