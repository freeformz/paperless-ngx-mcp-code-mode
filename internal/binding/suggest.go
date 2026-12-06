package binding

import (
	"cmp"
	"slices"
)

// maxSuggestions is how many names a suggestion lists.
const maxSuggestions = 3

// minEditLen is the shortest name suggest matches by edit distance.
const minEditLen = 3

// suggest returns the candidates that name may be a typo of: those within 2
// edits of it, closest first, or, when there are none, those sharing a
// prefix of 4 letters or more with it, longest first. A name shorter than
// minEditLen gets no edit matches: 2 edits turn x into id.
func suggest(name string, candidates []string) []string {
	type match struct {
		s            string
		dist, shared int
	}
	var ms []match
	for _, c := range candidates {
		if c == name {
			continue
		}
		d, p := distance(name, c), prefix(name, c)
		if (d <= 2 && len(name) >= minEditLen) || p >= 4 {
			ms = append(ms, match{c, d, p})
		}
	}
	if slices.ContainsFunc(ms, func(m match) bool { return m.dist <= 2 }) {
		ms = slices.DeleteFunc(ms, func(m match) bool { return m.dist > 2 })
	}
	slices.SortStableFunc(ms, func(a, b match) int {
		return cmp.Or(cmp.Compare(a.dist, b.dist), cmp.Compare(b.shared, a.shared), cmp.Compare(a.s, b.s))
	})
	var out []string
	for _, m := range ms[:min(len(ms), maxSuggestions)] {
		out = append(out, m.s)
	}
	return out
}

// distance is the Levenshtein distance between a and b, in bytes: names
// here are ASCII.
func distance(a, b string) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

// prefix is the length of a and b's common prefix.
func prefix(a, b string) int {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n
}
