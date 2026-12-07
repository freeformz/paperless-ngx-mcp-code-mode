package binding

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/sandbox"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/spec"
)

// Problem is one thing wrong with a call's arguments.
type Problem struct {
	// Path names the value, such as params.tags__id__all[1] or body.method.
	Path    string `json:"path"`
	Message string `json:"message"`
	// Suggestions are up to 3 names or values the script may have meant.
	Suggestions []string `json:"suggestions,omitempty"`
}

// checker checks values against the model's schemas. It is strict: no value
// is coerced, so "42" is not an integer and 1.5 is not one either. Formats,
// patterns, lengths and ranges are left to paperless.
//
// The integer checks on array items also guard against paperless ignoring a
// whole tags__id__all (and similar) filter that holds a non-integer, which
// would match every document. Tracked in
// https://github.com/freeformz/paperless-ngx-mcp-code-mode/issues/35
// (paperless-ngx limits new issues to collaborators).
type checker struct {
	schemas  map[string]*spec.Schema
	problems []Problem
	// binary holds the paths of non-null values for binary fields, which
	// are file uploads.
	binary []string
}

func (c *checker) add(path, msg string, suggestions []string) {
	c.problems = append(c.problems, Problem{Path: path, Message: msg, Suggestions: suggestions})
}

// err is the ValidationError for the problems found.
func (c *checker) err(op *spec.Operation) error {
	return &sandbox.HostError{
		Class:   ValidationError,
		Message: op.ID + ": " + c.summary(),
		Props:   map[string]any{"operationId": op.ID, "problems": c.problems},
	}
}

// summary is every problem, with its suggestions, in one line.
func (c *checker) summary() string {
	msgs := make([]string, len(c.problems))
	for i, p := range c.problems {
		msgs[i] = p.Path + " " + p.Message
		if len(p.Suggestions) > 0 {
			msgs[i] += " (did you mean " + orList(p.Suggestions) + "?)"
		}
	}
	return strings.Join(msgs, "; ")
}

// params checks a call's path and query parameters. A null parameter is
// left out, like an undefined one.
func (c *checker) params(op *spec.Operation, params map[string]any) {
	byName := map[string]*spec.Param{}
	names := make([]string, 0, len(op.Params))
	for i := range op.Params {
		byName[op.Params[i].Name] = &op.Params[i]
		names = append(names, op.Params[i].Name)
	}
	for _, k := range slices.Sorted(maps.Keys(params)) {
		p, ok := byName[k]
		if !ok {
			c.add("params."+k, "unknown parameter", suggest(k, names))
			continue
		}
		if params[k] != nil {
			c.value("params."+k, params[k], p.Schema)
		}
	}
	for _, p := range op.Params {
		if p.Required && params[p.Name] == nil {
			c.add("params."+p.Name, "is required", nil)
		}
	}
}

// resolve follows s's references. A reference's own nullable counts.
func (c *checker) resolve(s *spec.Schema) (*spec.Schema, bool) {
	nullable := false
	for i := 0; s != nil && s.Ref != ""; i++ {
		nullable = nullable || s.Nullable
		if i > 32 {
			return nil, true // a reference cycle; accept rather than loop
		}
		s = c.schemas[s.Ref]
	}
	if s == nil {
		return nil, true
	}
	return s, nullable || s.Nullable
}

// value checks v, the value at path, against s.
func (c *checker) value(path string, v any, s *spec.Schema) {
	s, nullable := c.resolve(s)
	if s == nil || (v == nil && nullable) {
		return
	}
	if branches := append(slices.Clone(s.OneOf), s.AnyOf...); len(branches) > 0 {
		c.branches(path, v, branches)
		return
	}
	for _, a := range s.AllOf {
		c.value(path, v, a)
	}
	if len(s.Enum) > 0 {
		if !slices.ContainsFunc(s.Enum, func(e any) bool { return sameValue(e, v) }) {
			c.enumProblem(path, v, s.Enum)
		}
		return
	}
	free := s.Type == "" && len(s.Properties) == 0 && s.AdditionalProperties == nil && len(s.AllOf) == 0
	if free {
		return
	}
	if v == nil {
		if len(s.AllOf) == 0 {
			c.add(path, "must not be null", nil)
		}
		return
	}
	switch s.Type {
	case "string":
		if _, ok := v.(string); !ok {
			c.add(path, "must be a string, got "+describe(v), nil)
		} else if s.Format == "binary" {
			c.binary = append(c.binary, path)
		}
	case "integer":
		if n, ok := v.(json.Number); !ok || !isInteger(n) {
			c.add(path, "must be an integer, got "+describe(v), nil)
		}
	case "number":
		if _, ok := v.(json.Number); !ok {
			c.add(path, "must be a number, got "+describe(v), nil)
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			c.add(path, "must be a boolean, got "+describe(v), nil)
		}
	case "array":
		items, ok := v.([]any)
		if !ok {
			c.add(path, "must be an array, got "+describe(v), nil)
			return
		}
		for i, x := range items {
			c.value(fmt.Sprintf("%s[%d]", path, i), x, s.Items)
		}
	case "object", "":
		if len(s.AllOf) > 0 && s.Type == "" && len(s.Properties) == 0 {
			return // checked through allOf
		}
		obj, ok := v.(map[string]any)
		if !ok {
			c.add(path, "must be an object, got "+describe(v), nil)
			return
		}
		c.object(path, obj, s)
	}
}

// object checks obj's fields. Unknown fields are errors unless the schema
// allows additional properties or declares no properties at all.
func (c *checker) object(path string, obj map[string]any, s *spec.Schema) {
	names := slices.Sorted(maps.Keys(s.Properties))
	for _, k := range slices.Sorted(maps.Keys(obj)) {
		switch prop, ok := s.Properties[k]; {
		case ok:
			c.value(path+"."+k, obj[k], prop)
		case s.AdditionalProperties != nil:
			c.value(path+"."+k, obj[k], s.AdditionalProperties)
		case len(s.Properties) > 0:
			c.add(path+"."+k, "unknown field", suggest(k, names))
		}
	}
	for _, r := range s.Required {
		if _, ok := obj[r]; !ok {
			c.add(path+"."+r, "is required", nil)
		}
	}
}

// branches checks v against oneOf or anyOf branches: it passes if any
// branch does.
func (c *checker) branches(path string, v any, branches []*spec.Schema) {
	var values []any
	var names []string
	allEnums := true
	for _, br := range branches {
		sub := &checker{schemas: c.schemas}
		sub.value(path, v, br)
		if len(sub.problems) == 0 {
			c.binary = append(c.binary, sub.binary...)
			return
		}
		r, _ := c.resolve(br)
		switch {
		case r != nil && len(r.Enum) > 0:
			values = append(values, r.Enum...)
		default:
			allEnums = false
		}
		switch {
		case br.Ref != "":
			names = append(names, br.Ref)
		case r != nil && r.Type != "":
			names = append(names, r.Type)
		}
	}
	if allEnums {
		c.enumProblem(path, v, values)
		return
	}
	c.add(path, "matches none of the allowed types ("+orList(names)+"), got "+describe(v), nil)
}

func (c *checker) enumProblem(path string, v any, enum []any) {
	lits := make([]string, len(enum))
	var strs []string
	for i, e := range enum {
		b, _ := json.Marshal(e)
		lits[i] = string(b)
		if s, ok := e.(string); ok && s != "" {
			strs = append(strs, s)
		}
	}
	var sugg []string
	if s, ok := v.(string); ok {
		sugg = suggest(s, strs)
	}
	got, _ := json.Marshal(v)
	c.add(path, "must be one of "+orList(lits)+", got "+cut(string(got)), sugg)
}

// sameValue reports whether the enum value e equals the decoded value v.
func sameValue(e, v any) bool {
	if n, ok := v.(json.Number); ok {
		f, err := n.Float64()
		if err != nil {
			return false
		}
		switch x := e.(type) {
		case float64:
			return x == f
		case int:
			return float64(x) == f
		case int64:
			return float64(x) == f
		}
		return false
	}
	return e == v
}

// isInteger reports whether n is written as an integer that fits int64. JS
// writes integral numbers without a fraction, and writes large ones with an
// exponent (1e+21), which paperless wouldn't parse.
func isInteger(n json.Number) bool {
	_, err := strconv.ParseInt(n.String(), 10, 64)
	return err == nil
}

// describe names a decoded value's type, and its value when that is short,
// for messages: the string "x", the number 1.5, an array.
func describe(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		b, _ := json.Marshal(x)
		return "the string " + cut(string(b))
	case json.Number:
		return "the number " + x.String()
	case bool:
		return "the boolean " + strconv.FormatBool(x)
	case []any:
		return "an array"
	case map[string]any:
		return "an object"
	}
	return fmt.Sprintf("%T", v)
}

// cut shortens s for a message.
func cut(s string) string {
	const limit = 60
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	return string([]rune(s)[:limit]) + "…"
}

// orList joins items as "a, b or c".
func orList(items []string) string {
	if len(items) <= 1 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], ", ") + " or " + items[len(items)-1]
}
