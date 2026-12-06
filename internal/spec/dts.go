package spec

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// uploadNote documents a binary request field: the binding takes a local path
// and uploads the file it names.
const uploadNote = "A local file path; it must be inside PAPERLESS_MCP_UPLOAD_DIRS."

// downloadedFile declares what a call to a binary operation returns.
const downloadedFile = `/** What a binary operation returns: the response body, written to a file. */
interface DownloadedFile {
  /** Where the file was written, inside PAPERLESS_MCP_DOWNLOAD_DIR. */
  path: string;
  contentType: string;
  bytes: number;
  filename: string;
}
`

// DTS renders m as TypeScript declarations: every component schema as a named
// type, and an Api interface with one method per operation, which refer to
// the components by name. The output depends only on m.
func DTS(m *Model) ([]byte, error) {
	if m == nil {
		return nil, fmt.Errorf("no model")
	}
	r := Renderer{Model: m}
	var b bytes.Buffer
	b.WriteString("// TypeScript declarations for the Paperless-ngx API, generated from its schema.\n\n")
	b.WriteString(downloadedFile)

	names := make([]string, 0, len(m.Schemas))
	for name := range m.Schemas {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		decl, err := r.declare(name, m.Schemas[name])
		if err != nil {
			return nil, err
		}
		b.WriteString("\n")
		b.WriteString(decl)
	}

	b.WriteString("\ninterface Api {\n")
	for i, op := range m.Operations {
		sig, err := r.Signature(op)
		if err != nil {
			return nil, err
		}
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(indent(sig, "  "))
		b.WriteString("\n")
	}
	paginated := m.PaginatedIDs()
	if len(paginated) > 0 {
		b.WriteString("\n" + paginateSig)
	}
	b.WriteString("}\n")
	if len(paginated) > 0 {
		b.WriteString("\n/** The operations api.paginate takes. */\ntype PaginatedOperation =\n")
		for i, id := range paginated {
			b.WriteString("  | " + strconv.Quote(id))
			if i == len(paginated)-1 {
				b.WriteString(";")
			}
			b.WriteString("\n")
		}
		b.WriteString(pageItem)
	}
	b.WriteString("\ndeclare const api: Api;\n")
	return b.Bytes(), nil
}

// paginateSig declares api.paginate as a member of the Api interface.
const paginateSig = `  /**
   * Yields every item of a paginated operation's results, fetching pages
   * until next is null. page_size defaults to 100; each page is one API call.
   * max stops after that many items.
   */
  paginate<K extends PaginatedOperation>(operationId: K, ...args: PaginateArgs<K>): AsyncIterable<PageItem<K>>;
`

// pageItem declares the item type of a paginated operation, and paginate's
// arguments after the operationId: params is required when the operation's
// are, and page, if given, is the first page.
const pageItem = `
/** api.paginate's arguments after the operationId. */
type PaginateArgs<K extends PaginatedOperation> = undefined extends Parameters<Api[K]>[0]
  ? [params?: Parameters<Api[K]>[0], opts?: { max?: number }]
  : [params: Parameters<Api[K]>[0], opts?: { max?: number }];

/** The type of one item of a paginated operation's results. */
type PageItem<K extends PaginatedOperation> = Awaited<ReturnType<Api[K]>> extends { results: (infer T)[] } ? T : never;
`

// Renderer renders parts of a Model as TypeScript. References to components
// are inlined up to Depth levels deep and named beyond that, so a cycle ends
// at a name. Depth 0 names every component.
type Renderer struct {
	Model *Model
	Depth int

	// named, when set, collects the components a rendering names rather
	// than inlines.
	named map[string]bool
}

// Describe renders op's signature like Signature, and also returns the
// types it names rather than inlines, sorted: components, and DownloadedFile
// for a binary operation.
func (r Renderer) Describe(op Operation) (string, []string, error) {
	r.named = map[string]bool{}
	sig, err := r.Signature(op)
	if err != nil {
		return "", nil, err
	}
	return sig, r.namedList(), nil
}

// Declaration renders the component name as a declaration, inlining the
// components its properties refer to up to Depth levels deep. It also
// returns the components it names rather than inlines, sorted.
// "DownloadedFile", the type binary operations return, is declared too.
func (r Renderer) Declaration(name string) (string, []string, error) {
	if name == "DownloadedFile" {
		return downloadedFile, nil, nil
	}
	s, ok := r.Model.Schemas[name]
	if !ok {
		return "", nil, fmt.Errorf("no component named %q", name)
	}
	r.named = map[string]bool{}
	decl, err := r.declare(name, s)
	if err != nil {
		return "", nil, err
	}
	return decl, r.namedList(), nil
}

func (r Renderer) namedList() []string {
	names := make([]string, 0, len(r.named))
	for name := range r.named {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// Type renders s as a TypeScript type expression.
func (r Renderer) Type(s *Schema) (string, error) {
	t, err := r.typ(s, r.Depth, "")
	return t.text, err
}

// Signature renders op as a method of the Api interface, with its JSDoc:
// op(params, body): Promise<Result>.
func (r Renderer) Signature(op Operation) (string, error) {
	var b strings.Builder
	var doc []string
	if op.Summary != "" {
		doc = append(doc, op.Summary)
	}
	if op.Description != "" && op.Description != op.Summary {
		if len(doc) > 0 {
			doc = append(doc, "")
		}
		doc = append(doc, strings.Split(op.Description, "\n")...)
	}
	if len(doc) > 0 {
		doc = append(doc, "")
	}
	doc = append(doc, op.Method+" "+op.Path)
	if op.Deprecated {
		doc = append(doc, "@deprecated")
	}
	b.WriteString(jsdoc(doc, ""))

	params, required, err := r.params(op.Params)
	if err != nil {
		return "", fmt.Errorf("%s: %w", op.ID, err)
	}
	b.WriteString(propertyName(op.ID))
	b.WriteString("(params")
	// A required body can't follow an optional params, so params is
	// required then too, even if only as {}.
	if !required && (op.Body == nil || !op.Body.Required) {
		b.WriteString("?")
	}
	b.WriteString(": ")
	b.WriteString(params)
	if op.Body != nil {
		body, err := r.typ(op.Body.Schema, r.Depth, "")
		if err != nil {
			return "", fmt.Errorf("%s: request body: %w", op.ID, err)
		}
		b.WriteString(", body")
		if !op.Body.Required {
			b.WriteString("?")
		}
		b.WriteString(": ")
		b.WriteString(body.text)
	}
	result, err := r.result(op)
	if err != nil {
		return "", fmt.Errorf("%s: response: %w", op.ID, err)
	}
	b.WriteString("): Promise<")
	b.WriteString(result)
	b.WriteString(">;")
	return b.String(), nil
}

// params renders an operation's parameters as one object type, and reports
// whether any of them is required.
func (r Renderer) params(params []Param) (string, bool, error) {
	if len(params) == 0 {
		return "{}", false, nil
	}
	var b strings.Builder
	required := false
	b.WriteString("{\n")
	for _, p := range params {
		t, err := r.typ(p.Schema, r.Depth, "  ")
		if err != nil {
			return "", false, fmt.Errorf("parameter %q: %w", p.Name, err)
		}
		doc := splitLines(p.Description)
		if len(doc) == 0 && p.Schema != nil {
			doc = splitLines(p.Schema.Description)
		}
		doc = append(doc, constraints(p.Schema)...)
		if p.Deprecated && !slices.Contains(doc, "@deprecated") {
			doc = append(doc, "@deprecated")
		}
		b.WriteString(jsdoc(doc, "  "))
		b.WriteString("  ")
		b.WriteString(propertyName(p.Name))
		if p.Required {
			required = true
		} else {
			b.WriteString("?")
		}
		b.WriteString(": ")
		b.WriteString(t.text)
		b.WriteString(";\n")
	}
	b.WriteString("}")
	return b.String(), required, nil
}

// result renders what an operation's promise resolves to.
func (r Renderer) result(op Operation) (string, error) {
	if op.IsBinaryResponse {
		if r.named != nil {
			r.named["DownloadedFile"] = true
		}
		return "DownloadedFile", nil
	}
	var types []string
	for _, resp := range op.Responses {
		if !strings.HasPrefix(resp.Status, "2") || resp.Schema == nil {
			continue
		}
		t, err := r.typ(resp.Schema, r.Depth, "")
		if err != nil {
			return "", err
		}
		if !slices.Contains(types, t.text) {
			types = append(types, t.text)
		}
	}
	if len(types) == 0 {
		return "void", nil
	}
	return strings.Join(types, " | "), nil
}

// declare renders component name as a declaration: an interface for an
// object with properties, a type alias for anything else.
func (r Renderer) declare(name string, s *Schema) (string, error) {
	if !isIdentifier(name) || reserved[name] {
		return "", fmt.Errorf("component %q isn't a valid TypeScript type name", name)
	}
	doc := jsdoc(splitLines(s.Description), "")
	if isPlainObject(s) {
		body, err := r.object(s, r.Depth, "")
		if err != nil {
			return "", fmt.Errorf("component %s: %w", name, err)
		}
		return doc + "interface " + name + " " + body + "\n", nil
	}
	t, err := r.typ(s, r.Depth, "")
	if err != nil {
		return "", fmt.Errorf("component %s: %w", name, err)
	}
	return doc + "type " + name + " = " + t.text + ";\n", nil
}

// isPlainObject reports whether s can be declared as an interface.
func isPlainObject(s *Schema) bool {
	return s.Ref == "" && (s.Type == "object" || s.Type == "") && len(s.Properties) > 0 &&
		!s.Nullable && len(s.Enum) == 0 && len(s.OneOf) == 0 && len(s.AnyOf) == 0 && len(s.AllOf) == 0
}

// tsType is a rendered type expression and how it binds.
type tsType struct {
	text string
	// compound is true for a union or an intersection, which needs
	// parentheses inside an array or an intersection.
	compound bool
}

func atom(s string) tsType { return tsType{text: s} }

// typ renders s, inlining references while depth is above zero. ind is the
// indentation of the line the type starts on, for multi-line objects.
func (r Renderer) typ(s *Schema, depth int, ind string) (tsType, error) {
	if s == nil {
		return atom("unknown"), nil
	}
	t, err := r.base(s, depth, ind)
	if err != nil {
		return tsType{}, err
	}
	if s.Nullable && !r.allowsNull(s, t) {
		t = tsType{text: t.text + " | null", compound: true}
	}
	return t, nil
}

// allowsNull reports whether t, rendered from s, already allows null: it
// is unknown, null, or a union with null or a component that is null, such
// as drf-spectacular's NullEnum.
func (r Renderer) allowsNull(s *Schema, t tsType) bool {
	if t.text == "unknown" || t.text == "null" || strings.HasSuffix(t.text, " | null") {
		return true
	}
	for _, o := range append(slices.Clone(s.OneOf), s.AnyOf...) {
		if o.Ref != "" {
			if c, ok := r.Model.Schemas[o.Ref]; ok && isNull(c) {
				return true
			}
		} else if isNull(o) {
			return true
		}
	}
	return false
}

// isNull reports whether s only allows null.
func isNull(s *Schema) bool {
	return len(s.Enum) == 1 && s.Enum[0] == nil
}

func (r Renderer) base(s *Schema, depth int, ind string) (tsType, error) {
	if s.Ref != "" {
		c, ok := r.Model.Schemas[s.Ref]
		if !ok {
			return tsType{}, fmt.Errorf("reference to unknown component %q", s.Ref)
		}
		if depth <= 0 {
			if r.named != nil {
				r.named[s.Ref] = true
			}
			return atom(s.Ref), nil
		}
		return r.typ(c, depth-1, ind)
	}
	if len(s.Enum) > 0 {
		return enum(s.Enum)
	}
	if len(s.OneOf) > 0 || len(s.AnyOf) > 0 {
		return r.join(append(slices.Clone(s.OneOf), s.AnyOf...), " | ", depth, ind)
	}
	if len(s.AllOf) > 0 {
		return r.join(s.AllOf, " & ", depth, ind)
	}
	switch s.Type {
	case "string":
		return atom("string"), nil
	case "integer", "number":
		return atom("number"), nil
	case "boolean":
		return atom("boolean"), nil
	case "array":
		item, err := r.typ(s.Items, depth, ind)
		if err != nil {
			return tsType{}, err
		}
		if item.compound {
			return atom("(" + item.text + ")[]"), nil
		}
		return atom(item.text + "[]"), nil
	case "object", "":
		if s.Type == "" && len(s.Properties) == 0 && s.AdditionalProperties == nil {
			return atom("unknown"), nil
		}
		o, err := r.object(s, depth, ind)
		return atom(o), err
	}
	return tsType{}, fmt.Errorf("unsupported schema type %q", s.Type)
}

// join renders schemas as a union or an intersection.
func (r Renderer) join(schemas []*Schema, sep string, depth int, ind string) (tsType, error) {
	var parts []string
	for _, s := range schemas {
		t, err := r.typ(s, depth, ind)
		if err != nil {
			return tsType{}, err
		}
		text := t.text
		if sep == " & " && t.compound {
			text = "(" + text + ")"
		}
		if !slices.Contains(parts, text) {
			parts = append(parts, text)
		}
	}
	if len(parts) == 1 {
		return atom(parts[0]), nil
	}
	return tsType{text: strings.Join(parts, sep), compound: true}, nil
}

// object renders an object type's braces and members.
func (r Renderer) object(s *Schema, depth int, ind string) (string, error) {
	if len(s.Properties) == 0 && s.AdditionalProperties == nil {
		return "{ [key: string]: unknown }", nil
	}
	names := make([]string, 0, len(s.Properties))
	for name := range s.Properties {
		names = append(names, name)
	}
	slices.Sort(names)
	inner := ind + "  "
	var b strings.Builder
	b.WriteString("{\n")
	for _, name := range names {
		p := s.Properties[name]
		t, err := r.typ(p, depth, inner)
		if err != nil {
			return "", fmt.Errorf("property %q: %w", name, err)
		}
		b.WriteString(jsdoc(schemaDoc(p), inner))
		b.WriteString(inner)
		if p != nil && p.ReadOnly {
			b.WriteString("readonly ")
		}
		b.WriteString(propertyName(name))
		if !slices.Contains(s.Required, name) {
			b.WriteString("?")
		}
		b.WriteString(": ")
		b.WriteString(t.text)
		b.WriteString(";\n")
	}
	if s.AdditionalProperties != nil {
		// Every property must fit the index signature, so it only says more
		// than unknown when the object declares no properties.
		value := atom("unknown")
		if len(s.Properties) == 0 {
			var err error
			if value, err = r.typ(s.AdditionalProperties, depth, inner); err != nil {
				return "", fmt.Errorf("additional properties: %w", err)
			}
		}
		b.WriteString(inner)
		b.WriteString("[key: string]: ")
		b.WriteString(value.text)
		b.WriteString(";\n")
	}
	b.WriteString(ind)
	b.WriteString("}")
	return b.String(), nil
}

// enum renders enum values as a union of literals.
func enum(values []any) (tsType, error) {
	var parts []string
	for _, v := range values {
		lit, err := json.Marshal(v)
		if err != nil {
			return tsType{}, fmt.Errorf("enum value %v: %w", v, err)
		}
		if !slices.Contains(parts, string(lit)) {
			parts = append(parts, string(lit))
		}
	}
	return tsType{text: strings.Join(parts, " | "), compound: len(parts) > 1}, nil
}

// schemaDoc is the JSDoc for a property or parameter with schema s: its
// description, then the constraints TypeScript can't express.
func schemaDoc(s *Schema) []string {
	if s == nil {
		return nil
	}
	return append(splitLines(s.Description), constraints(s)...)
}

// constraints are the JSDoc lines for what s says that TypeScript can't.
func constraints(s *Schema) []string {
	if s == nil {
		return nil
	}
	// Prose comes before the tags, which run to the end of their line.
	var doc []string
	if s.Type == "string" && s.Format == "binary" {
		doc = append(doc, uploadNote)
	} else if s.Format != "" && s.Format != "double" && s.Format != "float" {
		doc = append(doc, "@format "+s.Format)
	}
	if s.Minimum != nil && !isInt64Limit(*s.Minimum) {
		doc = append(doc, bound("@minimum", "@exclusiveMinimum", *s.Minimum, s.ExclusiveMinimum))
	}
	if s.Maximum != nil && !isInt64Limit(*s.Maximum) {
		doc = append(doc, bound("@maximum", "@exclusiveMaximum", *s.Maximum, s.ExclusiveMaximum))
	}
	if s.MinLength > 0 {
		doc = append(doc, "@minLength "+strconv.FormatUint(s.MinLength, 10))
	}
	if s.MaxLength != nil {
		doc = append(doc, "@maxLength "+strconv.FormatUint(*s.MaxLength, 10))
	}
	if s.MinItems > 0 {
		doc = append(doc, "@minItems "+strconv.FormatUint(s.MinItems, 10))
	}
	if s.MaxItems != nil {
		doc = append(doc, "@maxItems "+strconv.FormatUint(*s.MaxItems, 10))
	}
	if s.Pattern != "" {
		doc = append(doc, "@pattern "+s.Pattern)
	}
	if s.Default != nil {
		if d, err := json.Marshal(s.Default); err == nil {
			doc = append(doc, "@default "+string(d))
		}
	}
	if s.Deprecated {
		doc = append(doc, "@deprecated")
	}
	return doc
}

// isInt64Limit reports whether v is a 64-bit integer bound, which Django's
// SQLite backend puts on every integer field. It says no more than "integer".
func isInt64Limit(v float64) bool {
	return v == float64(math.MaxInt64) || v == float64(math.MinInt64)
}

func bound(tag, exclusiveTag string, v float64, exclusive bool) string {
	if exclusive {
		tag = exclusiveTag
	}
	return tag + " " + strconv.FormatFloat(v, 'f', -1, 64)
}

func splitLines(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// jsdoc renders lines as a JSDoc comment at indentation ind, or nothing when
// there are no lines.
func jsdoc(lines []string, ind string) string {
	if len(lines) == 0 {
		return ""
	}
	lines = slices.Clone(lines)
	for i, l := range lines {
		lines[i] = strings.TrimRight(strings.ReplaceAll(l, "*/", "*\\/"), " \t\r")
	}
	if len(lines) == 1 {
		return ind + "/** " + lines[0] + " */\n"
	}
	var b strings.Builder
	b.WriteString(ind)
	b.WriteString("/**\n")
	for _, l := range lines {
		b.WriteString(ind)
		b.WriteString(" *")
		if l != "" {
			b.WriteString(" ")
			b.WriteString(l)
		}
		b.WriteString("\n")
	}
	b.WriteString(ind)
	b.WriteString(" */\n")
	return b.String()
}

// indent prefixes every non-empty line of s with ind.
func indent(s, ind string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = ind + l
		}
	}
	return strings.Join(lines, "\n")
}

// propertyName renders name as a property or method name, quoted unless it
// is an identifier.
func propertyName(name string) string {
	if isIdentifier(name) {
		return name
	}
	q, _ := json.Marshal(name)
	return string(q)
}

func isIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i, c := range s {
		switch {
		case c == '_' || c == '$' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z'):
		case i > 0 && c >= '0' && c <= '9':
		default:
			return false
		}
	}
	return true
}

// reserved are the words a TypeScript type can't be named.
var reserved = map[string]bool{
	"any": true, "boolean": true, "break": true, "case": true, "catch": true, "class": true, "const": true,
	"continue": true, "debugger": true, "default": true, "delete": true, "do": true, "else": true, "enum": true,
	"export": true, "extends": true, "false": true, "finally": true, "for": true, "function": true, "if": true,
	"import": true, "in": true, "instanceof": true, "never": true, "new": true, "null": true, "number": true,
	"object": true, "return": true, "string": true, "super": true, "switch": true, "symbol": true, "this": true,
	"throw": true, "true": true, "try": true, "typeof": true, "undefined": true, "unknown": true, "var": true,
	"void": true, "while": true, "with": true, "Api": true, "DownloadedFile": true,
}
