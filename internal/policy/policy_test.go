package policy

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func mustParse(t *testing.T, text string) Set {
	t.Helper()
	s, err := Parse(text)
	if err != nil {
		t.Fatalf("Parse(%q): %v", text, err)
	}
	return s
}

var (
	readOp   = NewOp("tags_list", "GET", "/api/tags/", []string{"tags"}, false)
	createOp = NewOp("tags_create", "POST", "/api/tags/", []string{"tags"}, true)
	deleteOp = NewOp("tags_destroy", "DELETE", "/api/tags/{id}/", []string{"tags"}, true)
	bulkOp   = NewOp("bulk_edit", "POST", "/api/documents/bulk_edit/", []string{"documents"}, true)
	selOp    = NewOp("documents_selection_data_create", "POST", "/api/documents/selection_data/", []string{"documents"}, true)
)

func TestParse(t *testing.T) {
	s := mustParse(t, "\n# a comment\n  allow-tags | op.onlyReads || op.operationId == \"tags_create\"  \r\nno-delete|op.method != \"DELETE\"\n\n")
	var names, exprs []string
	for _, p := range s.Policies() {
		names, exprs = append(names, p.Name), append(exprs, p.Expr)
	}
	if !slices.Equal(names, []string{"allow-tags", "no-delete"}) ||
		!slices.Equal(exprs, []string{`op.onlyReads || op.operationId == "tags_create"`, `op.method != "DELETE"`}) {
		t.Errorf("names %q, exprs %q", names, exprs)
	}
	if none := mustParse(t, " NONE "); len(none.Policies()) != 0 {
		t.Errorf("NONE has %d policies", len(none.Policies()))
	}
}

func TestParseErrors(t *testing.T) {
	for name, tc := range map[string]struct{ text, want string }{
		"empty":           {"", "no policies"},
		"only comments":   {"# nothing\n\n", "no policies"},
		"no name":         {"op.onlyReads", "line 1: want NAME|EXPRESSION"},
		"bad name":        {"Read Only|op.onlyReads", "line 1: invalid name"},
		"name from ||":    {"a || b", "line 1: want NAME|EXPRESSION"},
		"duplicate":       {"a|true\na|false", "line 2: duplicate name"},
		"no expression":   {"a| ", "line 1: no expression"},
		"syntax":          {"a|op.isWrite &&", "line 1: policy a:"},
		"unknown field":   {"a|op.methd == \"GET\"", "undefined field 'methd'"},
		"not bool":        {"a|op.method", "must be a bool"},
		"unknown var":     {"a|request.method == \"GET\"", "undeclared reference"},
		"none with other": {"NONE\na|true", "NONE must be the only line"},
		"several":         {"a|op.methd\nb|1", "line 2"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Parse(tc.text)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Parse(%q) = %v, want an error containing %q", tc.text, err, tc.want)
			}
		})
	}
}

func TestUnmarshalText(t *testing.T) {
	var s Set
	if err := s.UnmarshalText([]byte("a|true")); err != nil || len(s.Policies()) != 1 {
		t.Errorf("UnmarshalText: %v, %d policies", err, len(s.Policies()))
	}
	if err := s.UnmarshalText([]byte("a|")); err == nil {
		t.Error("UnmarshalText accepted a bad policy")
	}
}

func TestDefault(t *testing.T) {
	d := Default()
	if ps := d.Policies(); len(ps) != 1 || ps[0].Name != "read-only" || ps[0].Expr != "op.onlyReads" {
		t.Fatalf("Default = %+v", ps)
	}
	if got := d.Check(readOp, nil, nil, true); len(got) != 0 {
		t.Errorf("a read is refused: %+v", got)
	}
	if got := d.Check(selOp, nil, map[string]any{"documents": []any{1}}, true); len(got) != 0 {
		t.Errorf("an allow-listed POST is refused: %+v", got)
	}
	got := d.Check(createOp, nil, map[string]any{"name": "x"}, true)
	if len(got) != 1 || got[0].Policy != "read-only" ||
		got[0].Message != "tags_create is a write, and the server is read-only by default. To allow writes, set PAPERLESS_MCP_POLICIES (see the README)." {
		t.Errorf("a write: %+v", got)
	}
}

func TestCheck(t *testing.T) {
	s := mustParse(t, `allow-some|op.onlyReads || op.operationId in ["tags_create", "tags_destroy", "bulk_edit"]
no-delete|op.method != "DELETE"
tagging-only|op.operationId != "bulk_edit" || body.method in ["add_tag", "remove_tag"]`)
	for _, tc := range []struct {
		name   string
		op     Op
		params map[string]any
		body   any
		valid  bool
		want   []string // the refusing policies
	}{
		{"read", readOp, map[string]any{"page": json.Number("1")}, nil, true, nil},
		{"allowed write", createOp, nil, map[string]any{"name": "x"}, true, nil},
		{"delete", deleteOp, map[string]any{"id": json.Number("3")}, nil, true, []string{"no-delete"}},
		{"bulk tagging", bulkOp, nil, map[string]any{"method": "add_tag", "documents": []any{json.Number("1")}}, true, nil},
		{"bulk delete", bulkOp, nil, map[string]any{"method": "delete"}, true, []string{"tagging-only"}},
		{"bulk without method fails closed", bulkOp, nil, map[string]any{}, true, []string{"tagging-only"}},
		{"bulk with null body fails closed", bulkOp, nil, nil, true, []string{"tagging-only"}},
		{"invalid args skip body policies", bulkOp, nil, map[string]any{"method": "delete"}, false, nil},
		{"invalid args still check op", deleteOp, nil, nil, false, []string{"no-delete"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			for _, r := range s.Check(tc.op, tc.params, tc.body, tc.valid) {
				got = append(got, r.Policy)
				if !strings.HasPrefix(r.Message, "refused by policy "+r.Policy+": ") && !strings.HasPrefix(r.Message, "policy "+r.Policy+" failed: ") {
					t.Errorf("message %q", r.Message)
				}
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("refused by %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCheckMessages(t *testing.T) {
	long := "a|op.operationId == \"" + strings.Repeat("x", 400) + "\""
	r := mustParse(t, long).Check(readOp, nil, nil, true)
	if len(r) != 1 || !strings.HasPrefix(r[0].Message, "refused by policy a: op.operationId == ") || len(r[0].Message) > 340 || !strings.HasSuffix(r[0].Message, "…") {
		t.Errorf("long expression: %+v", r)
	}
	r = mustParse(t, "b|body.method == \"x\"").Check(bulkOp, nil, map[string]any{}, true)
	if len(r) != 1 || !strings.HasPrefix(r[0].Message, "policy b failed: ") || !strings.Contains(r[0].Message, "no such key") {
		t.Errorf("evaluation error: %+v", r)
	}
}

func TestCostLimit(t *testing.T) {
	s := mustParse(t, "big|body.items.all(a, body.items.all(b, body.items.all(c, a + b + c >= 0)))")
	items := make([]any, 200)
	for i := range items {
		items[i] = json.Number("1")
	}
	r := s.Check(createOp, nil, map[string]any{"items": items}, true)
	if len(r) != 1 || !strings.Contains(r[0].Message, "cost limit") {
		t.Errorf("an expensive evaluation: %+v", r)
	}
}

func TestClassify(t *testing.T) {
	s := mustParse(t, `reads|op.onlyReads || op.operationId != "tags_destroy"
bulk|op.operationId != "bulk_edit" || body.method == "add_tag"
always|true`)
	for _, tc := range []struct {
		op   Op
		want []Verdict
	}{
		{readOp, []Verdict{Allows, Allows, Allows}},
		{deleteOp, []Verdict{Refuses, Allows, Allows}},
		{bulkOp, []Verdict{Allows, MayRefuse, Allows}},
	} {
		if got := s.Classify(tc.op); !slices.Equal(got, tc.want) {
			t.Errorf("Classify(%s) = %v, want %v", tc.op.OperationID, got, tc.want)
		}
	}
	if got := mustParse(t, "NONE").Classify(deleteOp); len(got) != 0 {
		t.Errorf("NONE classifies %v", got)
	}
}

func TestCounts(t *testing.T) {
	s := mustParse(t, "reads|op.onlyReads\nbulk|op.operationId != \"bulk_edit\" || body.method == \"add_tag\"")
	got := s.Counts([]Op{readOp, createOp, deleteOp, bulkOp, selOp})
	want := []Count{{"reads", 3, 0, 2}, {"bulk", 0, 1, 4}}
	if !slices.Equal(got, want) {
		t.Errorf("Counts = %+v, want %+v", got, want)
	}
	if !Default().Policies()[0].IsDefault() || mustParse(t, "read-only|true").Policies()[0].IsDefault() {
		t.Error("IsDefault")
	}
}

func TestNewOp(t *testing.T) {
	for _, tc := range []struct {
		op   Op
		want bool
	}{
		{readOp, true}, {createOp, false}, {selOp, true},
		{NewOp("storage_paths_test", "POST", "/", nil, true), true},
		{NewOp("bulk_download", "POST", "/", nil, true), true},
		{NewOp("documents_chat_create", "POST", "/", nil, true), false},
	} {
		if tc.op.OnlyReads != tc.want {
			t.Errorf("%s: OnlyReads %v, want %v", tc.op.OperationID, tc.op.OnlyReads, tc.want)
		}
	}
	if reason, ok := OnlyReadsReason("storage_paths_test"); !ok || !strings.HasPrefix(reason, "it only renders") {
		t.Errorf("OnlyReadsReason: %q %v", reason, ok)
	}
	if missing := MissingFromAllowList([]string{"bulk_download", "storage_paths_test"}); !slices.Equal(missing, []string{"documents_selection_data_create"}) {
		t.Errorf("MissingFromAllowList = %v", missing)
	}
}
