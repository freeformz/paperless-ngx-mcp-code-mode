package spec

import (
	"os"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// TestSchemaFixes checks the raw inputs as well as Build's output. Only
// fields still needs correcting in 3.6.3, but 3.5.1 needs all the fixes.
func TestSchemaFixes(t *testing.T) {
	legacy, err := os.ReadFile("../../testdata/schema-3.5.1.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		raw    []byte
		legacy bool
	}{
		{"3.5.1", legacy, true},
		{"pinned", fixture(t), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := openapi3.NewLoader().LoadFromData(tc.raw)
			if err != nil {
				t.Fatal(err)
			}
			m, _, err := Build(t.Context(), tc.raw)
			if err != nil {
				t.Fatal(err)
			}
			checkFixInputs(t, raw, tc.legacy)
			checkFixOutputs(t, m, tc.legacy)
		})
	}
}

// Check every registered fix against the unmodified schemas, so an upstream
// fix (or regression) is visible even when Build's output hasn't changed.
func checkFixInputs(t *testing.T, raw *openapi3.T, legacy bool) {
	t.Helper()
	ops := map[string]*openapi3.Operation{}
	descriptions := map[string]bool{}
	for _, item := range raw.Paths.Map() {
		for _, op := range item.Operations() {
			ops[op.OperationID] = op
			descriptions[strings.TrimSpace(op.Description)] = true
		}
	}
	for _, f := range schemaFixes {
		for _, name := range f.schemas {
			p := property(raw, name, f.property)
			if p == nil || f.broken(p) != legacy {
				t.Errorf("raw %s.%s = %+v, want broken: %v", name, f.property, p, legacy)
			}
		}
	}
	for _, f := range responseFixes {
		for _, id := range f.operations {
			if ops[id] == nil || noBody(ops[id]) != legacy {
				t.Errorf("unexpected raw response for %s; want no body: %v", id, legacy)
			}
		}
	}
	for _, f := range paramFixes {
		for _, id := range f.operations {
			if ops[id] == nil {
				t.Fatalf("no operation %s", id)
			}
			p := ops[id].Parameters.GetByInAndName("query", f.param)
			if p == nil || !f.broken(p) {
				t.Errorf("%s parameter %s no longer needs its paramFix", id, f.param)
			}
		}
	}
	for _, d := range internalDocstrings {
		if descriptions[d] != legacy {
			t.Errorf("found docstring %q: %v, want %v", d, descriptions[d], legacy)
		}
		if got := description("  " + d + "\n"); got != "" {
			t.Errorf("description kept %q", got)
		}
	}
	if got := description("Real text"); got != "Real text" {
		t.Errorf("description(Real text) = %q", got)
	}
}

func checkFixOutputs(t *testing.T, m *Model, legacy bool) {
	t.Helper()
	ops := map[string]Operation{}
	for _, op := range m.Operations {
		ops[op.ID] = op
	}
	for _, name := range []string{"MailRuleRequest", "PatchedMailRuleRequest"} {
		if m.Schemas[name] == nil {
			t.Fatalf("missing %s", name)
		}
		p := m.Schemas[name].Properties["action_parameter"]
		if p == nil || p.MinLength != 0 || p.Default != "" {
			t.Errorf("%s.action_parameter = %+v, want default \"\" and no minLength", name, p)
		}
	}
	for _, id := range []string{"documents_list", "documents_retrieve"} {
		found := false
		for _, p := range ops[id].Params {
			if p.Name == "fields" && p.In == "query" {
				found = p.Style == "form" && p.Explode != nil && !*p.Explode
			}
		}
		if !found {
			t.Errorf("%s lacks fields with style form and explode false", id)
		}
	}
	if legacy {
		for _, id := range []string{"correspondents_list", "mail_accounts_list", "saved_views_list", "tags_list"} {
			if op, ok := ops[id]; !ok || op.Description != "" {
				t.Errorf("want %s with its internal description removed, got %+v", id, op)
			}
		}
	}
	if !ops["trash_list"].IsPaginated || response200(t, ops["trash_list"]).Ref != "PaginatedDocumentList" {
		t.Error("trash_list is not paginated over Document")
	}
	s := response200(t, ops["trash_create"])
	if !legacy {
		if s.Ref != "TrashActionResult" {
			t.Fatalf("trash_create lost its declared response: %+v", s)
		}
		s = m.Schemas[s.Ref]
	}
	if s == nil || len(s.Properties) != 2 || s.Properties["result"] == nil || s.Properties["doc_ids"] == nil {
		t.Fatalf("trash_create 200 = %+v, want result and doc_ids", s)
	}
	ids := s.Properties["doc_ids"]
	if s.Properties["result"].Type != "string" || ids.Type != "array" || ids.Items == nil || ids.Items.Type != "integer" {
		t.Errorf("trash_create 200: want a string result and integer array doc_ids")
	}
}

func response200(t *testing.T, op Operation) *Schema {
	t.Helper()
	for _, r := range op.Responses {
		if r.Status == "200" && r.ContentType == "application/json" && r.Schema != nil {
			return r.Schema
		}
	}
	t.Fatalf("%s lacks a JSON 200 response", op.ID)
	return nil
}

// A fix skips a schema that has a body already, and one that lacks the
// component it refers to.
func TestResponseFixSkips(t *testing.T) {
	desc := "OK"
	withBody := &openapi3.Operation{OperationID: "trash_list", Responses: openapi3.NewResponses(openapi3.WithStatus(200, &openapi3.ResponseRef{Value: &openapi3.Response{
		Description: &desc, Content: openapi3.NewContentWithJSONSchema(openapi3.NewStringSchema()),
	}}))}
	if noBody(withBody) {
		t.Error("noBody is true for an operation with a JSON response")
	}
	empty := &openapi3.Operation{OperationID: "trash_list", Responses: openapi3.NewResponses(openapi3.WithStatus(200, &openapi3.ResponseRef{Value: &openapi3.Response{Description: &desc}}))}
	if !noBody(empty) {
		t.Error("noBody is false for an operation without a body")
	}
	doc := &openapi3.T{Components: &openapi3.Components{Schemas: openapi3.Schemas{}}, Paths: openapi3.NewPaths(openapi3.WithPath("/api/trash/", &openapi3.PathItem{Get: empty}))}
	applyFixes(doc)
	if !noBody(empty) {
		t.Error("the trash_list fix applied without PaginatedDocumentList")
	}
}
