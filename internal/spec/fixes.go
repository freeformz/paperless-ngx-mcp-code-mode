package spec

import (
	"slices"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
)

// A schemaFix corrects a known mistake in the Paperless-ngx schema before
// it is validated. Each one is reported upstream, and checks that the
// mistake is still there, so it does nothing on a schema that has been
// fixed. TestSchemaFixesStillNeeded fails once the fixture no longer has the
// mistake, which is the time to remove the fix.
type schemaFix struct {
	// schemas and property name what the fix changes.
	schemas  []string
	property string
	// broken reports whether p still has the mistake; fix corrects it.
	broken func(p *openapi3.Schema) bool
	fix    func(p *openapi3.Schema)
}

var schemaFixes = []schemaFix{
	{
		// The mail rule serializer declares action_parameter as a CharField
		// with default="" but without allow_blank=True, so the schema has
		// minLength 1 beside default "", and the API rejects "" although it
		// returns "" for a rule created without the field. The model field
		// allows blanks, so the fix is to drop minLength.
		// Upstream: https://github.com/paperless-ngx/paperless-ngx/issues/14961
		schemas:  []string{"MailRuleRequest", "PatchedMailRuleRequest"},
		property: "action_parameter",
		broken: func(p *openapi3.Schema) bool {
			return p.Default == "" && p.MinLength > 0
		},
		fix: func(p *openapi3.Schema) { p.MinLength = 0 },
	},
}

// internalDocstrings are operation descriptions that are Django code
// comments rather than documentation: drf-spectacular takes a view's
// docstring as its operations' description, and these views' docstrings
// describe their implementation. Build drops them, so they neither show in
// describe nor skew search. TestDocFixesStillNeeded fails once the fixture
// no longer has one, which is the time to remove it.
// Upstream: https://github.com/paperless-ngx/paperless-ngx/issues/14973
var internalDocstrings = []string{
	"Mixin to add document count to queryset, permissions-aware if needed",
	"Pass a user object to serializer",
	"Prefetch Django-Guardian permissions for a list before serialization, to avoid N+1 queries.",
	"Build a children map once to avoid per-parent queries in the serializer.",
}

// description is an operation's description, without an internal docstring.
func description(s string) string {
	if slices.Contains(internalDocstrings, strings.TrimSpace(s)) {
		return ""
	}
	return s
}

// applyFixes applies each schemaFix whose mistake is in doc.
func applyFixes(doc *openapi3.T) {
	for _, f := range schemaFixes {
		for _, name := range f.schemas {
			if p := property(doc, name, f.property); p != nil && f.broken(p) {
				f.fix(p)
			}
		}
	}
}

// property returns the named property of a component schema, or nil.
func property(doc *openapi3.T, schema, prop string) *openapi3.Schema {
	if doc.Components == nil {
		return nil
	}
	s := doc.Components.Schemas[schema]
	if s == nil || s.Value == nil {
		return nil
	}
	p := s.Value.Properties[prop]
	if p == nil || p.Ref != "" {
		return nil
	}
	return p.Value
}
