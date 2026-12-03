// Package search is the full-text index over the operation model that the
// search tool queries and describe's suggestions use. It is built in memory
// at startup: the model is small, so the index takes milliseconds to build
// and isn't cached.
package search

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/blevesearch/bleve/v2"
	"github.com/blevesearch/bleve/v2/analysis/analyzer/custom"
	"github.com/blevesearch/bleve/v2/analysis/analyzer/keyword"
	"github.com/blevesearch/bleve/v2/analysis/lang/en"
	"github.com/blevesearch/bleve/v2/analysis/token/lowercase"
	unicodetok "github.com/blevesearch/bleve/v2/analysis/tokenizer/unicode"
	"github.com/blevesearch/bleve/v2/mapping"
	"github.com/blevesearch/bleve/v2/search/query"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/spec"
)

// Query limits. More words or characters than this is an error: every word
// costs a few dozen clauses.
const (
	maxWords = 10
	maxChars = 200
)

// rawAnalyzer lowercases and tokenizes, without stop words or stemming, for
// fuzzy and prefix queries: stemming would move a typo further from the
// indexed term.
const rawAnalyzer = "raw"

// Document kinds.
const (
	kindOp     = "op"
	kindSchema = "schema"
)

// nameFields are the fields indexed twice, stemmed under their own name and
// raw under name+"_raw", with their boosts. prose is only stemmed.
var nameFields = []struct {
	name  string
	boost float64
}{
	{"name", 3},
	{"path", 3},
	{"tags", 3},
	{"fields", 3},
	{"enums", 3},
	{"params", 2},
	{"verbs", 2},
}

const proseBoost = 1

// idBoost is the boost of an exact operationId.
const idBoost = 10

// verbs are the words a method is searchable by.
var verbs = map[string]string{
	"GET":    "get list retrieve",
	"POST":   "create add",
	"PUT":    "update edit",
	"PATCH":  "update edit",
	"DELETE": "delete remove destroy",
}

// Index is the search index.
type Index struct {
	idx bleve.Index
	ops int
	all int
}

// Build indexes m's operations and schemas.
func Build(m *spec.Model) (*Index, error) {
	if m == nil {
		return nil, errors.New("no model")
	}
	im, err := indexMapping()
	if err != nil {
		return nil, err
	}
	idx, err := bleve.NewMemOnly(im)
	if err != nil {
		return nil, fmt.Errorf("creating the search index: %w", err)
	}
	b := idx.NewBatch()
	for _, op := range m.Operations {
		if err := b.Index("op:"+op.ID, opDoc(m, op)); err != nil {
			idx.Close()
			return nil, fmt.Errorf("indexing %s: %w", op.ID, err)
		}
	}
	names := make([]string, 0, len(m.Schemas))
	for name := range m.Schemas {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		doc := map[string]any{"kind": kindSchema, "id": name, "idlower": strings.ToLower(name)}
		setName(doc, "name", words(name))
		if err := b.Index("schema:"+name, doc); err != nil {
			idx.Close()
			return nil, fmt.Errorf("indexing schema %s: %w", name, err)
		}
	}
	if err := idx.Batch(b); err != nil {
		idx.Close()
		return nil, fmt.Errorf("building the search index: %w", err)
	}
	return &Index{idx: idx, ops: len(m.Operations), all: len(m.Operations) + len(names)}, nil
}

// Close releases the index.
func (x *Index) Close() error { return x.idx.Close() }

// Docs is how many documents the index holds.
func (x *Index) Docs() int { return x.all }

func indexMapping() (*mapping.IndexMappingImpl, error) {
	im := bleve.NewIndexMapping()
	if err := im.AddCustomAnalyzer(rawAnalyzer, map[string]any{
		"type":          custom.Name,
		"tokenizer":     unicodetok.Name,
		"token_filters": []string{lowercase.Name},
	}); err != nil {
		return nil, err
	}
	text := func(analyzer string) *mapping.FieldMapping {
		f := bleve.NewTextFieldMapping()
		f.Analyzer = analyzer
		f.Store = false
		f.IncludeInAll = false
		f.IncludeTermVectors = false
		return f
	}
	kw := func() *mapping.FieldMapping {
		f := bleve.NewKeywordFieldMapping()
		f.Analyzer = keyword.Name
		f.Store = false
		f.IncludeInAll = false
		return f
	}
	dm := bleve.NewDocumentStaticMapping()
	for _, f := range []string{"kind", "id", "idlower"} {
		dm.AddFieldMappingsAt(f, kw())
	}
	for _, f := range nameFields {
		dm.AddFieldMappingsAt(f.name, text(en.AnalyzerName))
		dm.AddFieldMappingsAt(f.name+"_raw", text(rawAnalyzer))
	}
	dm.AddFieldMappingsAt("prose", text(en.AnalyzerName))
	im.DefaultMapping = dm
	im.DefaultAnalyzer = en.AnalyzerName
	return im, nil
}

// setName sets a name field's stemmed and raw copies.
func setName(doc map[string]any, field string, ws []string) {
	if len(ws) == 0 {
		return
	}
	s := strings.Join(ws, " ")
	doc[field] = s
	doc[field+"_raw"] = s
}

func opDoc(m *spec.Model, op spec.Operation) map[string]any {
	doc := map[string]any{"kind": kindOp, "id": op.ID, "idlower": strings.ToLower(op.ID)}
	setName(doc, "name", words(op.ID))
	setName(doc, "path", words(op.Path))
	var tags []string
	for _, t := range op.Tags {
		tags = append(tags, words(t)...)
	}
	setName(doc, "tags", tags)
	var params, enums []string
	for _, p := range op.Params {
		params = append(params, words(p.Name)...)
		enums = append(enums, enumWords(m, p.Schema, 1)...)
	}
	setName(doc, "params", params)
	fields, bodyEnums := shapeWords(m, op)
	setName(doc, "fields", fields)
	setName(doc, "enums", append(enums, bodyEnums...))
	setName(doc, "verbs", strings.Fields(verbs[op.Method]))
	if op.Description != "" {
		doc["prose"] = op.Description
	}
	return doc
}

// shapeWords are the words of the top-level field names and enum values of
// op's body and 2xx responses, and the names of the components they are.
func shapeWords(m *spec.Model, op spec.Operation) (fields, enums []string) {
	var roots []*spec.Schema
	if op.Body != nil {
		roots = append(roots, op.Body.Schema)
	}
	for _, r := range op.Responses {
		if strings.HasPrefix(r.Status, "2") && r.Schema != nil {
			s := r.Schema
			if op.IsPaginated {
				if env := resolve(m, s); env != nil {
					if res := env.Properties["results"]; res != nil {
						s = res
					}
				}
			}
			roots = append(roots, s)
		}
	}
	for _, root := range roots {
		for _, obj := range objects(m, root, map[*spec.Schema]bool{}) {
			if obj.ref != "" {
				fields = append(fields, words(obj.ref)...)
			}
			for name, p := range obj.s.Properties {
				fields = append(fields, words(name)...)
				enums = append(enums, enumWords(m, p, 1)...)
			}
		}
	}
	slices.Sort(fields)
	slices.Sort(enums)
	return slices.Compact(fields), slices.Compact(enums)
}

type object struct {
	ref string
	s   *spec.Schema
}

// objects are the schemas s stands for: s itself after references, an
// array's items, and each part of a composition.
func objects(m *spec.Model, s *spec.Schema, seen map[*spec.Schema]bool) []object {
	if s == nil || seen[s] {
		return nil
	}
	seen[s] = true
	ref := s.Ref
	if ref != "" {
		c := m.Schemas[ref]
		if c == nil {
			return nil
		}
		out := objects(m, c, seen)
		if len(out) > 0 && out[0].ref == "" && out[0].s == c {
			out[0].ref = ref
		} else {
			out = append([]object{{ref: ref, s: &spec.Schema{}}}, out...)
		}
		return out
	}
	var out []object
	if len(s.Properties) > 0 {
		out = append(out, object{s: s})
	}
	if s.Items != nil {
		out = append(out, objects(m, s.Items, seen)...)
	}
	for _, group := range [][]*spec.Schema{s.AllOf, s.OneOf, s.AnyOf} {
		for _, part := range group {
			out = append(out, objects(m, part, seen)...)
		}
	}
	return out
}

// resolve follows s's reference, if any.
func resolve(m *spec.Model, s *spec.Schema) *spec.Schema {
	if s != nil && s.Ref != "" {
		return m.Schemas[s.Ref]
	}
	return s
}

// enumWords are the words of the string enum values of s, following up to
// hops references, and through arrays and compositions.
func enumWords(m *spec.Model, s *spec.Schema, hops int) []string {
	if s == nil {
		return nil
	}
	if s.Ref != "" {
		if hops <= 0 {
			return nil
		}
		return enumWords(m, m.Schemas[s.Ref], hops-1)
	}
	var out []string
	for _, v := range s.Enum {
		if str, ok := v.(string); ok {
			out = append(out, words(str)...)
		}
	}
	out = append(out, enumWords(m, s.Items, hops)...)
	for _, group := range [][]*spec.Schema{s.AllOf, s.OneOf, s.AnyOf} {
		for _, part := range group {
			out = append(out, enumWords(m, part, hops)...)
		}
	}
	return out
}

// words splits an identifier, a path or a query into lowercase words: at
// anything but a letter or a digit, at a lower-to-upper change, and at the
// end of an acronym (AISuggestions is "ai suggestions"). Digits stay with
// the word they follow.
func words(s string) []string {
	var out []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			out = append(out, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	rs := []rune(s)
	for i, r := range rs {
		switch {
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			flush()
			continue
		case unicode.IsUpper(r) && len(cur) > 0:
			prev := cur[len(cur)-1]
			nextLower := i+1 < len(rs) && unicode.IsLower(rs[i+1])
			if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && nextLower) {
				flush()
			}
		}
		cur = append(cur, r)
	}
	flush()
	return out
}

// fuzziness is how many edits a fuzzy query allows for word.
func fuzziness(word string) int {
	switch n := len([]rune(word)); {
	case n >= 6:
		return 2
	case n >= 4:
		return 1
	}
	return 0
}

// wordQuery matches one query word in fields: stemmed, fuzzy and as a
// prefix.
func wordQuery(word string, fields []string, prose bool) query.Query {
	var qs []query.Query
	add := func(q interface {
		query.Query
		SetField(string)
		SetBoost(float64)
	}, field string, boost float64) {
		q.SetField(field)
		q.SetBoost(boost)
		qs = append(qs, q)
	}
	for _, f := range nameFields {
		if !slices.Contains(fields, f.name) {
			continue
		}
		add(bleve.NewMatchQuery(word), f.name, f.boost)
		if n := fuzziness(word); n > 0 {
			fq := bleve.NewFuzzyQuery(word)
			fq.SetFuzziness(n)
			fq.SetPrefix(1)
			add(fq, f.name+"_raw", f.boost)
		}
		if len([]rune(word)) >= 3 {
			add(bleve.NewPrefixQuery(word), f.name+"_raw", f.boost)
		}
	}
	if prose {
		add(bleve.NewMatchQuery(word), "prose", proseBoost)
	}
	return bleve.NewDisjunctionQuery(qs...)
}

func allFields() []string {
	out := make([]string, len(nameFields))
	for i, f := range nameFields {
		out[i] = f.name
	}
	return out
}

// queryWords splits q into its words, or explains why it can't be searched.
func queryWords(q string) ([]string, error) {
	if strings.TrimSpace(q) == "" {
		return nil, errors.New("the query is empty")
	}
	if len(q) > maxChars {
		return nil, fmt.Errorf("the query is over %d characters", maxChars)
	}
	ws := words(q)
	if len(ws) == 0 {
		return nil, errors.New("the query has no words")
	}
	if len(ws) > maxWords {
		return nil, fmt.Errorf("the query has over %d words", maxWords)
	}
	return ws, nil
}

func kindQuery(kind string) query.Query {
	q := bleve.NewTermQuery(kind)
	q.SetField("kind")
	return q
}

func idQuery(field, term string, boost float64) query.Query {
	q := bleve.NewTermQuery(term)
	q.SetField(field)
	q.SetBoost(boost)
	return q
}

// Search returns the operationIds of up to limit operations that match q,
// best first: those matching every word, then those matching some.
func (x *Index) Search(ctx context.Context, q string, limit int) ([]string, error) {
	if limit < 1 {
		return nil, errors.New("limit must be at least 1")
	}
	ws, err := queryWords(q)
	if err != nil {
		return nil, err
	}
	perWord := make([]query.Query, len(ws))
	for i, w := range ws {
		perWord[i] = wordQuery(w, allFields(), true)
	}
	exact := idQuery("id", strings.TrimSpace(q), idBoost)

	var ids []string
	seen := map[string]bool{}
	for _, min := range []int{len(ws), 0} {
		if len(ids) >= limit || (min == 0 && len(ws) == 1) {
			break
		}
		words := bleve.NewDisjunctionQuery(perWord...)
		words.SetMin(float64(min))
		bq := bleve.NewBooleanQuery()
		bq.AddMust(kindQuery(kindOp), words)
		bq.AddShould(exact)
		hits, err := x.run(ctx, bq, limit+len(ids))
		if err != nil {
			return nil, err
		}
		for _, id := range hits {
			id, ok := strings.CutPrefix(id, "op:")
			if !ok || seen[id] {
				continue
			}
			seen[id] = true
			ids = append(ids, id)
			if len(ids) == limit {
				break
			}
		}
	}
	return ids, nil
}

// Suggest returns up to limit operation or schema names close to name, best
// first, for a name that is neither.
func (x *Index) Suggest(ctx context.Context, name string, limit int) ([]string, error) {
	if limit < 1 {
		return nil, errors.New("limit must be at least 1")
	}
	name = strings.TrimSpace(name)
	ws, err := queryWords(name)
	if err != nil {
		return nil, err
	}
	whole := bleve.NewFuzzyQuery(strings.ToLower(name))
	whole.SetField("idlower")
	whole.SetFuzziness(2)
	whole.SetBoost(20)
	clauses := []query.Query{whole, idQuery("id", name, 20)}
	for _, w := range ws {
		clauses = append(clauses, wordQuery(w, []string{"name"}, false))
	}
	hits, err := x.run(ctx, bleve.NewDisjunctionQuery(clauses...), limit)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(hits))
	for _, id := range hits {
		_, n, ok := strings.Cut(id, ":")
		if ok {
			out = append(out, n)
		}
	}
	return out, nil
}

func (x *Index) run(ctx context.Context, q query.Query, size int) ([]string, error) {
	req := bleve.NewSearchRequestOptions(q, size, 0, false)
	req.SortBy([]string{"-_score", "_id"})
	res, err := x.idx.SearchInContext(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("searching: %w", err)
	}
	ids := make([]string, len(res.Hits))
	for i, h := range res.Hits {
		ids[i] = h.ID
	}
	return ids, nil
}
