package search

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/spec"
)

var update = flag.Bool("update", false, "rewrite the golden file")

const goldenSearch = "../../testdata/golden/search.txt"

var fixtureModel = sync.OnceValues(func() (*spec.Model, error) {
	raw, err := os.ReadFile("../../testdata/schema.json")
	if err != nil {
		return nil, err
	}
	m, _, err := spec.Build(context.Background(), raw)
	return m, err
})

func index(t *testing.T) (*Index, *spec.Model) {
	t.Helper()
	m, err := fixtureModel()
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	x, err := Build(m)
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("Build took %v", d)
	} else {
		t.Logf("Build: %d documents in %v", x.Docs(), d)
	}
	t.Cleanup(func() { x.Close() })
	return x, m
}

// goldenQueries are typical searches and an operation each must find: in
// the top 3, or within top when it is set.
var goldenQueries = []struct {
	query string
	want  []string // any of these
	top   int
}{
	{"add tag", []string{"bulk_edit"}, 5},
	{"corespondent", []string{"correspondents_list"}, 0},
	{"download pdf", []string{"documents_download_retrieve"}, 0},
	{"upload document", []string{"documents_post_document_create"}, 0},
	{"custom field", []string{"custom_fields_list"}, 0},
	{"mail rule", []string{"mail_rules_list"}, 0},
	{"workflow trigger", []string{"workflow_triggers_list"}, 0},
	{"task status", []string{"tasks_list", "tasks_status_counts_retrieve"}, 0},
	{"delete tag", []string{"tags_destroy"}, 0},
	{"share link", []string{"share_links_list"}, 0},
	{"saved view", []string{"saved_views_list"}, 0},
	{"trash", []string{"trash_list"}, 0},
	{"notes", []string{"documents_notes_list"}, 0},
	{"next asn", []string{"documents_next_asn_retrieve"}, 0},
	{"storage path", []string{"storage_paths_list"}, 0},
	{"statistics", []string{"statistics_retrieve"}, 0},
	{"email document", []string{"documents_email_document"}, 0},
}

func TestSearchGolden(t *testing.T) {
	x, _ := index(t)
	var b strings.Builder
	for _, g := range goldenQueries {
		ids, err := x.Search(t.Context(), g.query, 5)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&b, "%s\n", g.query)
		for i, id := range ids {
			fmt.Fprintf(&b, "  %d. %s\n", i+1, id)
		}
		top := g.top
		if top == 0 {
			top = 3
		}
		if !slices.ContainsFunc(ids[:min(top, len(ids))], func(id string) bool { return slices.Contains(g.want, id) }) {
			t.Errorf("%q: top %d %v, want one of %v", g.query, top, ids[:min(top, len(ids))], g.want)
		}
	}
	got := []byte(b.String())
	if *update {
		if err := os.MkdirAll(filepath.Dir(goldenSearch), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(goldenSearch, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(goldenSearch)
	if err != nil {
		t.Fatalf("%v; run go test ./internal/search -run TestSearchGolden -update", err)
	}
	if string(got) != string(want) {
		t.Errorf("the ranking differs from %s; review the change, then run go test ./internal/search -run TestSearchGolden -update", goldenSearch)
	}
}

func TestSearchNegative(t *testing.T) {
	x, _ := index(t)
	ids, err := x.Search(t.Context(), "account", 5)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"tags_list", "correspondents_list"} {
		if slices.Contains(ids, id) {
			t.Errorf("account: %v holds %s, which only has document_count", ids, id)
		}
	}
	if ids, err := x.Search(t.Context(), "xyzzy", 5); err != nil || len(ids) != 0 {
		t.Errorf("xyzzy: %v, %v; want no hits", ids, err)
	}
}

func TestSearchQueries(t *testing.T) {
	x, m := index(t)
	ops := map[string]bool{}
	for _, op := range m.Operations {
		ops[op.ID] = true
	}
	for _, q := range []string{"", "   ", "!!!", strings.Repeat("a ", 11), strings.Repeat("x", 201)} {
		if _, err := x.Search(t.Context(), q, 5); err == nil {
			t.Errorf("Search(%.20q) succeeded", q)
		}
	}
	if _, err := x.Search(t.Context(), "tag", 0); err == nil {
		t.Error("limit 0 succeeded")
	}
	// Stop words still match, through the unstemmed fields.
	if ids, err := x.Search(t.Context(), "all", 5); err != nil || len(ids) == 0 {
		t.Errorf("all: %v, %v", ids, err)
	}
	for _, limit := range []int{1, 7, 50} {
		ids, err := x.Search(t.Context(), "document", limit)
		if err != nil {
			t.Fatal(err)
		}
		if len(ids) != limit {
			t.Errorf("limit %d: %d hits", limit, len(ids))
		}
		for _, id := range ids {
			if !ops[id] {
				t.Errorf("hit %q isn't an operation", id)
			}
		}
	}
	// An exact operationId comes first.
	if ids, _ := x.Search(t.Context(), "documents_list", 3); len(ids) == 0 || ids[0] != "documents_list" {
		t.Errorf("documents_list: %v", ids)
	}
}

func TestSuggest(t *testing.T) {
	x, _ := index(t)
	for _, tc := range []struct {
		name string
		want string
		top  int
	}{
		{"documents_lst", "documents_list", 1},
		{"Documnet", "Document", 1},
		{"tag_list", "tags_list", 3},
	} {
		got, err := x.Suggest(t.Context(), tc.name, 5)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(got[:min(tc.top, len(got))], tc.want) {
			t.Errorf("Suggest(%q) = %v, want %s in the top %d", tc.name, got, tc.want, tc.top)
		}
	}
	if got, err := x.Suggest(t.Context(), "zzqqx", 5); err != nil || len(got) != 0 {
		t.Errorf("Suggest(zzqqx) = %v, %v", got, err)
	}
	if _, err := x.Suggest(t.Context(), "x", 0); err == nil {
		t.Error("limit 0 succeeded")
	}
	if _, err := x.Suggest(t.Context(), "", 5); err == nil {
		t.Error("empty name succeeded")
	}
}

func TestBuildWithoutModel(t *testing.T) {
	if _, err := Build(nil); err == nil {
		t.Error("Build(nil) succeeded")
	}
}

func TestWords(t *testing.T) {
	for in, want := range map[string]string{
		"documents_bulk_edit":           "documents bulk edit",
		"AISuggestions":                 "ai suggestions",
		"PostDocumentRequest":           "post document request",
		"/api/documents/{id}/download/": "api documents id download",
		"add_tag":                       "add tag",
		"V10Thing":                      "v10 thing",
		"page_size":                     "page size",
		"Hello, World!":                 "hello world",
		"":                              "",
	} {
		if got := strings.Join(words(in), " "); got != want {
			t.Errorf("words(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestShapeWords(t *testing.T) {
	_, m := index(t)
	find := func(id string) spec.Operation {
		for _, op := range m.Operations {
			if op.ID == id {
				return op
			}
		}
		t.Fatalf("no operation %s", id)
		return spec.Operation{}
	}
	_, enums := shapeWords(m, find("bulk_edit"))
	if !slices.Contains(enums, "tag") || !slices.Contains(enums, "add") {
		t.Errorf("bulk_edit enums %v lack MethodEnum's add_tag", enums)
	}
	fields, _ := shapeWords(m, find("documents_list"))
	for _, w := range []string{"title", "correspondent", "document"} {
		if !slices.Contains(fields, w) {
			t.Errorf("documents_list fields %v lack %q from its paginated results", fields, w)
		}
	}
	if slices.Contains(fields, "next") {
		t.Errorf("documents_list fields %v hold the pagination envelope", fields)
	}
}
