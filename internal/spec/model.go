package spec

import (
	"context"
	"encoding/json"
	"fmt"
	"mime"
	"slices"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
)

// Model is the normalized form of a Paperless-ngx schema: one record per
// operation, and the component schemas they refer to. Schemas refer to
// components by name (Schema.Ref) rather than inlining them, so cycles
// can't recurse; consumers inline them to whatever depth they need. See
// docs/PRD.md section 5.1.6.
type Model struct {
	// Operations are sorted by ID.
	Operations []Operation `json:"operations"`
	// Schemas are the normalized components/schemas, by name.
	Schemas map[string]*Schema `json:"schemas"`
}

// Operation is one API operation.
type Operation struct {
	ID          string     `json:"operationId"`
	Method      string     `json:"method"` // upper case
	Path        string     `json:"path"`   // as in the schema, so it includes any FORCE_SCRIPT_NAME prefix
	Tags        []string   `json:"tags,omitempty"`
	Summary     string     `json:"summary,omitempty"`
	Description string     `json:"description,omitempty"`
	Deprecated  bool       `json:"deprecated,omitempty"`
	Params      []Param    `json:"params,omitempty"`
	Body        *Body      `json:"body,omitempty"`
	Responses   []Response `json:"responses"`
	// IsWrite is true for every method but GET, HEAD and OPTIONS.
	IsWrite bool `json:"isWrite"`
	// IsBinaryResponse is true when a 2xx response isn't JSON: its content
	// type isn't JSON, or its schema is a binary string.
	IsBinaryResponse bool `json:"isBinaryResponse"`
	// IsPaginated is true when the 2xx response is DRF's paginated envelope
	// (count, next, previous and a results array).
	IsPaginated bool `json:"isPaginated"`
	// DerivedID is true when ID was derived from the method and path,
	// because the schema's operationId was missing or shared.
	DerivedID bool `json:"derivedId,omitempty"`
}

// Param is a path or query parameter.
type Param struct {
	Name        string  `json:"name"`
	In          string  `json:"in"` // "path" or "query"
	Required    bool    `json:"required,omitempty"`
	Description string  `json:"description,omitempty"`
	Deprecated  bool    `json:"deprecated,omitempty"`
	Style       string  `json:"style,omitempty"`
	Explode     *bool   `json:"explode,omitempty"`
	Schema      *Schema `json:"schema,omitempty"`
}

// Body is a request body. Every content type it accepts takes the same
// schema.
type Body struct {
	Required     bool     `json:"required,omitempty"`
	ContentTypes []string `json:"contentTypes"`
	Schema       *Schema  `json:"schema,omitempty"`
}

// Response is one status code and content type of an operation's
// responses. Schema is only kept for 2xx responses.
type Response struct {
	Status      string  `json:"status"`
	ContentType string  `json:"contentType,omitempty"`
	Schema      *Schema `json:"schema,omitempty"`
}

// Schema is the subset of an OpenAPI 3.0 schema that the model keeps. A
// schema with Ref names a component in Model.Schemas; its other fields are
// the keywords written beside the reference, such as nullable.
type Schema struct {
	Ref                  string             `json:"ref,omitempty"`
	Type                 string             `json:"type,omitempty"`
	Format               string             `json:"format,omitempty"`
	Nullable             bool               `json:"nullable,omitempty"`
	ReadOnly             bool               `json:"readOnly,omitempty"`
	WriteOnly            bool               `json:"writeOnly,omitempty"`
	Deprecated           bool               `json:"deprecated,omitempty"`
	Description          string             `json:"description,omitempty"`
	Enum                 []any              `json:"enum,omitempty"`
	Default              any                `json:"default,omitempty"`
	Minimum              *float64           `json:"minimum,omitempty"`
	Maximum              *float64           `json:"maximum,omitempty"`
	ExclusiveMinimum     bool               `json:"exclusiveMinimum,omitempty"`
	ExclusiveMaximum     bool               `json:"exclusiveMaximum,omitempty"`
	MinLength            uint64             `json:"minLength,omitempty"`
	MaxLength            *uint64            `json:"maxLength,omitempty"`
	Pattern              string             `json:"pattern,omitempty"`
	MinItems             uint64             `json:"minItems,omitempty"`
	MaxItems             *uint64            `json:"maxItems,omitempty"`
	Items                *Schema            `json:"items,omitempty"`
	Properties           map[string]*Schema `json:"properties,omitempty"`
	Required             []string           `json:"required,omitempty"`
	AdditionalProperties *Schema            `json:"additionalProperties,omitempty"` // an empty Schema allows anything
	OneOf                []*Schema          `json:"oneOf,omitempty"`
	AnyOf                []*Schema          `json:"anyOf,omitempty"`
	AllOf                []*Schema          `json:"allOf,omitempty"`
}

// PaginatedIDs returns the IDs of the paginated operations, in model order.
func (m *Model) PaginatedIDs() []string {
	var ids []string
	for _, op := range m.Operations {
		if op.IsPaginated {
			ids = append(ids, op.ID)
		}
	}
	return ids
}

// componentPrefix is how a reference to a component schema starts.
const componentPrefix = "#/components/schemas/"

// Build parses and validates raw, an OpenAPI 3 document, and normalizes it
// into a Model, after correcting the known schema mistakes in schemaFixes.
// The warnings describe what it changed: derived operationIds and dropped
// duplicate parameters.
func Build(ctx context.Context, raw []byte) (*Model, []string, error) {
	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = false
	doc, err := loader.LoadFromData(raw)
	if err != nil {
		return nil, nil, fmt.Errorf("parsing schema: %w", err)
	}
	applyFixes(doc)
	b := &builder{doc: doc}
	// Before validating, which rejects shared operationIds.
	derived, err := b.assignIDs()
	if err != nil {
		return nil, nil, err
	}
	if err := doc.Validate(ctx); err != nil {
		return nil, nil, fmt.Errorf("invalid schema: %w", err)
	}

	m := &Model{Schemas: map[string]*Schema{}}
	if doc.Components != nil {
		for name, sr := range doc.Components.Schemas {
			m.Schemas[name] = b.schema(sr)
		}
	}
	if doc.Paths != nil {
		for path, item := range doc.Paths.Map() {
			for method, op := range item.Operations() {
				o, err := b.operation(method, path, item, op)
				if err != nil {
					return nil, nil, fmt.Errorf("%s %s: %w", method, path, err)
				}
				o.DerivedID = derived[op]
				m.Operations = append(m.Operations, o)
			}
		}
	}
	if b.err != nil {
		return nil, nil, b.err
	}
	for i := range m.Operations {
		setFlags(&m.Operations[i], m.Schemas)
	}
	slices.SortFunc(m.Operations, func(a, b Operation) int { return strings.Compare(a.ID, b.ID) })
	slices.Sort(b.warnings)
	return m, b.warnings, nil
}

type builder struct {
	doc      *openapi3.T
	warnings []string
	err      error // the first unresolvable reference
}

func (b *builder) warn(format string, args ...any) {
	b.warnings = append(b.warnings, fmt.Sprintf(format, args...))
}

func (b *builder) operation(method, path string, item *openapi3.PathItem, op *openapi3.Operation) (Operation, error) {
	o := Operation{
		ID:          op.OperationID,
		Method:      strings.ToUpper(method),
		Path:        path,
		Tags:        op.Tags,
		Summary:     op.Summary,
		Description: description(op.Description),
		Deprecated:  op.Deprecated,
	}
	params, err := b.params(item.Parameters, op.Parameters, o.Method+" "+path)
	if err != nil {
		return o, err
	}
	o.Params = params
	if op.RequestBody != nil && op.RequestBody.Value != nil {
		body, err := b.body(op.RequestBody.Value)
		if err != nil {
			return o, err
		}
		o.Body = body
	}
	if op.Responses != nil {
		for status, rr := range op.Responses.Map() {
			if rr.Value == nil {
				continue
			}
			o.Responses = append(o.Responses, b.responses(status, rr.Value)...)
		}
	}
	slices.SortFunc(o.Responses, func(a, b Response) int {
		return strings.Compare(a.Status+" "+a.ContentType, b.Status+" "+b.ContentType)
	})
	return o, nil
}

// params merges the path item's parameters with the operation's (the
// operation's win for the same name and location), keeping the schema's
// order, and drops a query parameter that has the same name as a path
// parameter.
func (b *builder) params(itemParams, opParams openapi3.Parameters, where string) ([]Param, error) {
	var all []*openapi3.Parameter
	seen := map[string]int{}
	for _, list := range []openapi3.Parameters{itemParams, opParams} {
		for _, pr := range list {
			if pr == nil || pr.Value == nil {
				continue
			}
			key := pr.Value.In + " " + pr.Value.Name
			if i, ok := seen[key]; ok {
				all[i] = pr.Value
				continue
			}
			seen[key] = len(all)
			all = append(all, pr.Value)
		}
	}
	pathNames := map[string]bool{}
	for _, p := range all {
		switch p.In {
		case openapi3.ParameterInPath:
			pathNames[p.Name] = true
		case openapi3.ParameterInQuery:
		default:
			return nil, fmt.Errorf("parameter %q is in %s; only path and query parameters are supported", p.Name, p.In)
		}
	}
	var out []Param
	for _, p := range all {
		if p.In == openapi3.ParameterInQuery && pathNames[p.Name] {
			// drf-spectacular emits some path parameters again as query
			// parameters; the path one wins (PRD 5.4.1). Tracked upstream
			// in https://github.com/freeformz/paperless-ngx-mcp-code-mode/issues/19.
			b.warn("%s: dropped query parameter %q, which duplicates the path parameter", where, p.Name)
			continue
		}
		out = append(out, Param{
			Name:        p.Name,
			In:          p.In,
			Required:    p.Required,
			Description: p.Description,
			Deprecated:  p.Deprecated,
			Style:       p.Style,
			Explode:     p.Explode,
			Schema:      b.schema(p.Schema),
		})
	}
	return out, nil
}

func (b *builder) body(rb *openapi3.RequestBody) (*Body, error) {
	body := &Body{Required: rb.Required}
	var first []byte
	for ct, mt := range rb.Content {
		body.ContentTypes = append(body.ContentTypes, ct)
		s := b.schema(mt.Schema)
		enc, err := json.Marshal(s)
		if err != nil {
			return nil, err
		}
		switch {
		case first == nil:
			first, body.Schema = enc, s
		case string(enc) != string(first):
			return nil, fmt.Errorf("request body content types have different schemas")
		}
	}
	slices.Sort(body.ContentTypes)
	return body, nil
}

func (b *builder) responses(status string, r *openapi3.Response) []Response {
	success := strings.HasPrefix(status, "2")
	if len(r.Content) == 0 {
		return []Response{{Status: status}}
	}
	var out []Response
	for ct, mt := range r.Content {
		resp := Response{Status: status, ContentType: ct}
		if success {
			resp.Schema = b.schema(mt.Schema)
		}
		out = append(out, resp)
	}
	return out
}

// schema converts sr. A reference becomes a Schema naming the component; a
// single-element allOf around a reference, which is how drf-spectacular adds
// keywords such as nullable to a reference, becomes that reference with the
// keywords beside it.
func (b *builder) schema(sr *openapi3.SchemaRef) *Schema {
	if sr == nil {
		return nil
	}
	if sr.Ref != "" {
		return &Schema{Ref: b.refName(sr.Ref)}
	}
	v := sr.Value
	if v == nil {
		return nil
	}
	s := &Schema{
		Format:           v.Format,
		Nullable:         v.Nullable,
		ReadOnly:         v.ReadOnly,
		WriteOnly:        v.WriteOnly,
		Deprecated:       v.Deprecated,
		Description:      v.Description,
		Enum:             v.Enum,
		Default:          v.Default,
		Minimum:          v.Min,
		Maximum:          v.Max,
		ExclusiveMinimum: v.ExclusiveMin.Bool != nil && *v.ExclusiveMin.Bool,
		ExclusiveMaximum: v.ExclusiveMax.Bool != nil && *v.ExclusiveMax.Bool,
		MinLength:        v.MinLength,
		MaxLength:        v.MaxLength,
		Pattern:          v.Pattern,
		MinItems:         v.MinItems,
		MaxItems:         v.MaxItems,
		Items:            b.schema(v.Items),
		Required:         v.Required,
		OneOf:            b.schemas(v.OneOf),
		AnyOf:            b.schemas(v.AnyOf),
	}
	if v.Type != nil && len(*v.Type) > 0 {
		// OpenAPI 3.0 allows one type; nullable says whether null is allowed.
		s.Type = (*v.Type)[0]
	}
	if len(v.Properties) > 0 {
		s.Properties = make(map[string]*Schema, len(v.Properties))
		for name, p := range v.Properties {
			s.Properties[name] = b.schema(p)
		}
	}
	switch {
	case v.AdditionalProperties.Schema != nil:
		s.AdditionalProperties = b.schema(v.AdditionalProperties.Schema)
	case v.AdditionalProperties.Has != nil && *v.AdditionalProperties.Has:
		s.AdditionalProperties = &Schema{}
	}
	if len(v.AllOf) == 1 && v.AllOf[0].Ref != "" && s.Type == "" && s.Properties == nil {
		s.Ref = b.refName(v.AllOf[0].Ref)
	} else {
		s.AllOf = b.schemas(v.AllOf)
	}
	return s
}

func (b *builder) schemas(list openapi3.SchemaRefs) []*Schema {
	var out []*Schema
	for _, sr := range list {
		out = append(out, b.schema(sr))
	}
	return out
}

// refName returns the component name ref points at, recording an error for
// a reference outside components/schemas or to a component that doesn't
// exist. kin-openapi already rejects references that don't resolve, so this
// only guards the model's own invariant.
func (b *builder) refName(ref string) string {
	name, ok := strings.CutPrefix(ref, componentPrefix)
	if !ok || b.doc.Components == nil || b.doc.Components.Schemas[name] == nil {
		if b.err == nil {
			b.err = fmt.Errorf("reference %q is not to a component schema", ref)
		}
	}
	return name
}

// setFlags sets o's flags from its method and 2xx responses.
func setFlags(o *Operation, components map[string]*Schema) {
	switch o.Method {
	case "GET", "HEAD", "OPTIONS":
	default:
		o.IsWrite = true
	}
	for _, r := range o.Responses {
		if !strings.HasPrefix(r.Status, "2") || r.ContentType == "" {
			continue
		}
		// The download, preview and thumb operations declare
		// application/json but a binary string schema. Tracked upstream in
		// https://github.com/freeformz/paperless-ngx-mcp-code-mode/issues/18.
		if !isJSON(r.ContentType) || (r.Schema != nil && r.Schema.Type == "string" && r.Schema.Format == "binary") {
			o.IsBinaryResponse = true
		}
		if r.Schema != nil && r.Schema.Ref != "" && isPage(components[r.Schema.Ref]) {
			o.IsPaginated = true
		}
	}
}

func isJSON(contentType string) bool {
	mt, _, err := mime.ParseMediaType(contentType)
	return err == nil && (mt == "application/json" || strings.HasSuffix(mt, "+json"))
}

// isPage reports whether s is DRF's pagination envelope.
func isPage(s *Schema) bool {
	if s == nil || s.Properties == nil {
		return false
	}
	for _, p := range []string{"count", "next", "previous"} {
		if s.Properties[p] == nil {
			return false
		}
	}
	r := s.Properties["results"]
	return r != nil && r.Type == "array"
}

// derivedID is the operationId used when the schema's is missing or shared:
// the method and path in lower case, joined by underscores, such as
// get_api_documents_id_notes.
func derivedID(method, path string) string {
	var sb strings.Builder
	sep := false
	for _, r := range strings.ToLower(method + "_" + path) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			if sep && sb.Len() > 0 {
				sb.WriteByte('_')
			}
			sb.WriteRune(r)
			sep = false
			continue
		}
		sep = true
	}
	return sb.String()
}

// assignIDs replaces missing and shared operationIds in the document with
// derived ones, and returns the operations it renamed.
func (b *builder) assignIDs() (map[*openapi3.Operation]bool, error) {
	type entry struct {
		method, path string
		op           *openapi3.Operation
	}
	var all []entry
	count := map[string]int{}
	if b.doc.Paths != nil {
		for path, item := range b.doc.Paths.Map() {
			for method, op := range item.Operations() {
				all = append(all, entry{strings.ToUpper(method), path, op})
				count[op.OperationID]++
			}
		}
	}
	derived := map[*openapi3.Operation]bool{}
	for _, e := range all {
		old := e.op.OperationID
		if old != "" && count[old] == 1 {
			continue
		}
		e.op.OperationID = derivedID(e.method, e.path)
		derived[e.op] = true
		if old == "" {
			b.warn("%s %s has no operationId; using %s", e.method, e.path, e.op.OperationID)
		} else {
			b.warn("%s %s shares operationId %q; using %s", e.method, e.path, old, e.op.OperationID)
		}
	}
	ids := map[string]bool{}
	for _, e := range all {
		if ids[e.op.OperationID] {
			return nil, fmt.Errorf("operationId %q is not unique, even after deriving names from paths", e.op.OperationID)
		}
		ids[e.op.OperationID] = true
	}
	return derived, nil
}
