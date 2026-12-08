package spec

import (
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// The trash fixes give the operations their real responses: trash_list is
// paginated over Document, and trash_create returns {result, doc_ids}.
func TestTrashResponses(t *testing.T) {
	m, _ := buildFixture(t)
	var list, create *Operation
	for i := range m.Operations {
		switch m.Operations[i].ID {
		case "trash_list":
			list = &m.Operations[i]
		case "trash_create":
			create = &m.Operations[i]
		}
	}
	if list == nil || create == nil {
		t.Fatal("no trash operations")
	}
	if !list.IsPaginated {
		t.Error("trash_list is not paginated")
	}
	var got []string
	for _, r := range create.Responses {
		if r.Status == "200" && r.Schema != nil {
			for name := range r.Schema.Properties {
				got = append(got, name)
			}
		}
	}
	if len(got) != 2 {
		t.Errorf("trash_create 200 properties = %v, want result and doc_ids", got)
	}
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
