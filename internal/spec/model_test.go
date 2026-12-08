package spec

import (
	"encoding/json"
	"flag"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata/golden")

const goldenOperations = "../../testdata/golden/operations.json"

func buildFixture(t *testing.T) (*Model, []string) {
	t.Helper()
	m, warnings, err := Build(t.Context(), fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	return m, warnings
}

func TestModelGolden(t *testing.T) {
	m, _ := buildFixture(t)
	got, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	checkGolden(t, goldenOperations, append(got, '\n'))
}

func TestModelFixture(t *testing.T) {
	m, warnings := buildFixture(t)
	ops := map[string]Operation{}
	for _, o := range m.Operations {
		ops[o.ID] = o
	}
	if len(m.Operations) != 163 || len(ops) != 163 {
		t.Errorf("%d operations, %d distinct IDs; want 163", len(m.Operations), len(ops))
	}

	t.Run("duplicate id parameters", func(t *testing.T) {
		for _, id := range []string{"documents_notes_list", "documents_notes_create", "documents_notes_destroy"} {
			var ids []Param
			for _, p := range ops[id].Params {
				if p.Name == "id" {
					ids = append(ids, p)
				}
			}
			if len(ids) != 1 || ids[0].In != "path" {
				t.Errorf("%s: id parameters = %+v, want one in path", id, ids)
			}
		}
		if len(warnings) != 3 {
			t.Errorf("warnings = %q, want one per documents_notes operation", warnings)
		}
		for _, w := range warnings {
			if !strings.Contains(w, "/api/documents/{id}/notes/: dropped query parameter \"id\"") {
				t.Errorf("unexpected warning %q", w)
			}
		}
	})

	t.Run("binary", func(t *testing.T) {
		var got []string
		for _, o := range m.Operations {
			if o.IsBinaryResponse {
				got = append(got, o.ID)
			}
		}
		want := []string{"bulk_download", "documents_download_retrieve", "documents_preview_retrieve", "documents_thumb_retrieve"}
		if !slices.Equal(got, want) {
			t.Errorf("binary operations = %q, want %q", got, want)
		}
	})

	t.Run("paginated", func(t *testing.T) {
		n := 0
		for _, o := range m.Operations {
			returnsPage := false
			for _, r := range o.Responses {
				if r.Schema != nil && strings.HasPrefix(r.Schema.Ref, "Paginated") {
					returnsPage = true
				}
			}
			if o.IsPaginated != returnsPage {
				t.Errorf("%s: IsPaginated = %v, but returns a Paginated* schema: %v", o.ID, o.IsPaginated, returnsPage)
			}
			if o.IsPaginated {
				n++
			}
		}
		if n == 0 || !ops["documents_list"].IsPaginated {
			t.Errorf("%d paginated operations; documents_list paginated: %v", n, ops["documents_list"].IsPaginated)
		}
	})

	t.Run("writes", func(t *testing.T) {
		for _, o := range m.Operations {
			if want := o.Method != "GET"; o.IsWrite != want {
				t.Errorf("%s %s: IsWrite = %v", o.Method, o.ID, o.IsWrite)
			}
		}
	})

	t.Run("body", func(t *testing.T) {
		b := ops["documents_partial_update"].Body
		if b == nil || b.Schema == nil || b.Schema.Ref != "PatchedDocumentRequest" ||
			!slices.Equal(b.ContentTypes, []string{"application/json", "application/x-www-form-urlencoded", "multipart/form-data"}) {
			t.Errorf("documents_partial_update body = %+v", b)
		}
	})

	t.Run("references resolve", func(t *testing.T) {
		var check func(where string, s *Schema)
		check = func(where string, s *Schema) {
			if s == nil {
				return
			}
			if s.Ref != "" && m.Schemas[s.Ref] == nil {
				t.Errorf("%s: reference to missing schema %q", where, s.Ref)
			}
			check(where, s.Items)
			check(where, s.AdditionalProperties)
			for _, p := range s.Properties {
				check(where, p)
			}
			for _, l := range [][]*Schema{s.OneOf, s.AnyOf, s.AllOf} {
				for _, x := range l {
					check(where, x)
				}
			}
		}
		for name, s := range m.Schemas {
			check(name, s)
		}
		for _, o := range m.Operations {
			for _, p := range o.Params {
				check(o.ID, p.Schema)
			}
			if o.Body != nil {
				check(o.ID, o.Body.Schema)
			}
			for _, r := range o.Responses {
				check(o.ID, r.Schema)
			}
		}
	})

	t.Run("schema fix applied", func(t *testing.T) {
		for _, name := range []string{"MailRuleRequest", "PatchedMailRuleRequest"} {
			p := m.Schemas[name].Properties["action_parameter"]
			if p == nil || p.MinLength != 0 || p.Default != "" {
				t.Errorf("%s.action_parameter = %+v, want default \"\" and no minLength", name, p)
			}
		}
	})
}

// TestSchemaFixesStillNeeded fails when the fixture no longer has a mistake
// that a schemaFix corrects, so the fix can be removed.
func TestSchemaFixesStillNeeded(t *testing.T) {
	var doc struct {
		Components struct {
			Schemas map[string]struct {
				Properties map[string]map[string]any `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(fixture(t), &doc); err != nil {
		t.Fatal(err)
	}
	for _, f := range schemaFixes {
		for _, name := range f.schemas {
			p := doc.Components.Schemas[name].Properties[f.property]
			if p["minLength"] == nil {
				t.Errorf("the fixture's %s.%s no longer has the mistake; remove its schemaFix", name, f.property)
			}
		}
	}

	raw, err := openapi3.NewLoader().LoadFromData(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range responseFixes {
		for _, id := range f.operations {
			var found *openapi3.Operation
			for _, item := range raw.Paths.Map() {
				for _, op := range item.Operations() {
					if op.OperationID == id {
						found = op
					}
				}
			}
			if found == nil || !noBody(found) {
				t.Errorf("the fixture's %s declares a response body now; remove its responseFix", id)
			}
		}
	}
	for _, f := range paramFixes {
		for _, id := range f.operations {
			var found *openapi3.Parameter
			for _, item := range raw.Paths.Map() {
				for _, op := range item.Operations() {
					if op.OperationID != id {
						continue
					}
					for _, pr := range op.Parameters {
						if pr.Value != nil && pr.Value.Name == f.param {
							found = pr.Value
						}
					}
				}
			}
			if found == nil || !f.broken(found) {
				t.Errorf("the fixture's %s parameter %s no longer has the mistake; remove its paramFix", id, f.param)
			}
		}
	}
}

// TestParamFixes checks the fixed fields parameter is comma-joined.
func TestParamFixes(t *testing.T) {
	m, _ := buildFixture(t)
	for _, op := range m.Operations {
		if op.ID != "documents_list" && op.ID != "documents_retrieve" {
			continue
		}
		for _, p := range op.Params {
			if p.Name == "fields" && (p.Explode == nil || *p.Explode || p.Style != "form") {
				t.Errorf("%s fields = style %q explode %v, want form and false", op.ID, p.Style, p.Explode)
			}
		}
	}
}

// TestDocFixesStillNeeded fails when no operation in the fixture has one of
// the internal docstrings Build drops, so it can be removed.
func TestDocFixesStillNeeded(t *testing.T) {
	var doc struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(fixture(t), &doc); err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, item := range doc.Paths {
		for _, raw := range item {
			var op struct {
				Description string `json:"description"`
			}
			if json.Unmarshal(raw, &op) == nil {
				found[strings.TrimSpace(op.Description)] = true
			}
		}
	}
	for _, d := range internalDocstrings {
		if !found[d] {
			t.Errorf("no operation in the fixture has the docstring %q any more; remove it from internalDocstrings", d)
		}
	}
	if got := description("  " + internalDocstrings[0] + "\n"); got != "" {
		t.Errorf("description kept an internal docstring: %q", got)
	}
	if got := description("Real text"); got != "Real text" {
		t.Errorf("description(Real text) = %q", got)
	}
}

// doc returns a minimal OpenAPI document with the given paths and schemas.
func doc(paths, schemas string) []byte {
	return []byte(`{"openapi":"3.0.3","info":{"title":"t","version":"1 (10)"},"paths":` + paths +
		`,"components":{"schemas":` + schemas + `}}`)
}

const okResponse = `"responses":{"204":{"description":"done"}}`

func TestBuildDerivesOperationIDs(t *testing.T) {
	raw := doc(`{
		"/api/a/": {"get": {"operationId": "same", `+okResponse+`}, "post": {"operationId": "same", `+okResponse+`}},
		"/api/b/{id}/": {"get": {"parameters": [{"name": "id", "in": "path", "required": true, "schema": {"type": "integer"}}], `+okResponse+`}},
		"/api/c/": {"get": {"operationId": "c_list", `+okResponse+`}}
	}`, `{}`)
	m, warnings, err := Build(t.Context(), raw)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, o := range m.Operations {
		got = append(got, o.ID)
		if o.DerivedID != (o.ID != "c_list") {
			t.Errorf("%s: DerivedID = %v", o.ID, o.DerivedID)
		}
	}
	if want := []string{"c_list", "get_api_a", "get_api_b_id", "post_api_a"}; !slices.Equal(got, want) {
		t.Errorf("IDs = %q, want %q", got, want)
	}
	if len(warnings) != 3 {
		t.Errorf("warnings = %q, want 3", warnings)
	}
}

func TestBuildCycle(t *testing.T) {
	raw := doc(`{"/api/a/": {"get": {"operationId": "a", "responses": {"200": {"description": "ok",
		"content": {"application/json": {"schema": {"$ref": "#/components/schemas/A"}}}}}}}}`,
		`{"A": {"type": "object", "properties": {"b": {"$ref": "#/components/schemas/B"}}},
		  "B": {"type": "object", "properties": {"a": {"allOf": [{"$ref": "#/components/schemas/A"}], "nullable": true}}}}`)
	m, _, err := Build(t.Context(), raw)
	if err != nil {
		t.Fatal(err)
	}
	if a := m.Schemas["B"].Properties["a"]; a.Ref != "A" || !a.Nullable || a.AllOf != nil {
		t.Errorf("B.a = %+v, want a nullable reference to A", a)
	}
}

func TestBuildRejects(t *testing.T) {
	tests := map[string]struct {
		raw  []byte
		want string
	}{
		"dangling reference": {doc(`{"/api/a/": {"get": {"operationId": "a", "responses": {"200": {"description": "ok",
			"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Missing"}}}}}}}}`, `{}`), "Missing"},
		"header parameter": {doc(`{"/api/a/": {"get": {"operationId": "a", "parameters": [{"name": "X-Thing", "in": "header", "schema": {"type": "string"}}], `+okResponse+`}}}`, `{}`), "only path and query"},
		"body schemas differ": {doc(`{"/api/a/": {"post": {"operationId": "a", "requestBody": {"content": {
			"application/json": {"schema": {"type": "object"}}, "multipart/form-data": {"schema": {"type": "string"}}}}, `+okResponse+`}}}`, `{}`), "different schemas"},
		"invalid document": {[]byte(`{"openapi":"3.0.3","info":{"title":"t"},"paths":{}}`), "invalid schema"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, _, err := Build(t.Context(), tt.raw)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Build() = %v, want an error containing %q", err, tt.want)
			}
		})
	}
}
