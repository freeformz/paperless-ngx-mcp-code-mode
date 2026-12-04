package sandbox

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"unicode/utf8"
)

// ErrResultTooLarge means a result can't be cut to fit its cap: even with one
// item per array and empty strings, it is too big, usually because an object
// has too many keys. Objects never lose keys, so the script has to aggregate.
var ErrResultTooLarge = errors.New("the result is too large to return even when truncated; aggregate or filter it in code and return less")

// charsPerLevel is how many characters of each string a truncation level
// keeps per item it keeps of each array. Strings and arrays are cut together,
// so one level number describes the whole cut.
const charsPerLevel = 16

// Truncate cuts the JSON document data to at most max bytes, keeping it
// valid JSON and keeping its shape. It finds the largest level L at which
// keeping L items of every array (at least 1) and L*16 characters of every
// string, at every depth, fits. A cut array ends with {"…": "N more items"},
// and a cut string ends with "…". Objects keep every key, in order.
//
// It reports whether anything was cut, and returns ErrResultTooLarge if even
// the smallest cut doesn't fit.
func Truncate(data []byte, max int) ([]byte, bool, error) {
	if len(data) <= max {
		return data, false, nil
	}
	root, err := parseNode(json.NewDecoder(bytes.NewReader(data)))
	if err != nil {
		return nil, false, fmt.Errorf("parsing the result: %w", err)
	}
	top := root.maxLevel()
	var best []byte
	lo, hi := 0, top
	for lo <= hi {
		mid := (lo + hi) / 2
		var b bytes.Buffer
		root.write(&b, mid)
		if b.Len() <= max {
			best, lo = b.Bytes(), mid+1
		} else {
			hi = mid - 1
		}
	}
	if best == nil {
		return nil, false, ErrResultTooLarge
	}
	return best, true, nil
}

type nodeKind int

const (
	rawNode nodeKind = iota // a number, true, false or null, kept as written
	strNode
	arrNode
	objNode
)

// node is a parsed JSON value that keeps object keys in order.
type node struct {
	kind  nodeKind
	raw   string
	keys  []string
	elems []*node
}

func parseNode(d *json.Decoder) (*node, error) {
	d.UseNumber()
	tok, err := d.Token()
	if err != nil {
		return nil, err
	}
	return parseFrom(d, tok)
}

func parseFrom(d *json.Decoder, tok json.Token) (*node, error) {
	switch v := tok.(type) {
	case json.Delim:
		n := &node{kind: arrNode}
		if v == '{' {
			n.kind = objNode
		}
		for d.More() {
			if n.kind == objNode {
				k, err := d.Token()
				if err != nil {
					return nil, err
				}
				key, ok := k.(string)
				if !ok {
					return nil, fmt.Errorf("object key %v is not a string", k)
				}
				n.keys = append(n.keys, key)
			}
			t, err := d.Token()
			if err != nil {
				return nil, err
			}
			e, err := parseFrom(d, t)
			if err != nil {
				return nil, err
			}
			n.elems = append(n.elems, e)
		}
		if _, err := d.Token(); err != nil { // the closing delimiter
			return nil, err
		}
		return n, nil
	case string:
		return &node{kind: strNode, raw: v}, nil
	case json.Number:
		return &node{raw: v.String()}, nil
	case bool:
		return &node{raw: strconv.FormatBool(v)}, nil
	case nil:
		return &node{raw: "null"}, nil
	}
	return nil, fmt.Errorf("unexpected JSON token %v", tok)
}

// maxLevel is the smallest level at which nothing is cut.
func (n *node) maxLevel() int {
	switch n.kind {
	case strNode:
		return (utf8.RuneCountInString(n.raw) + charsPerLevel - 1) / charsPerLevel
	case arrNode, objNode:
		m := 0
		if n.kind == arrNode {
			m = len(n.elems)
		}
		for _, e := range n.elems {
			m = max(m, e.maxLevel())
		}
		return m
	}
	return 0
}

func (n *node) write(w *bytes.Buffer, level int) {
	switch n.kind {
	case rawNode:
		w.WriteString(n.raw)
	case strNode:
		s := n.raw
		if limit := level * charsPerLevel; utf8.RuneCountInString(s) > limit {
			i := 0
			for range limit {
				_, size := utf8.DecodeRuneInString(s[i:])
				i += size
			}
			s = s[:i] + "…"
		}
		writeString(w, s)
	case arrNode:
		keep := min(len(n.elems), max(level, 1))
		w.WriteByte('[')
		for i, e := range n.elems[:keep] {
			if i > 0 {
				w.WriteByte(',')
			}
			e.write(w, level)
		}
		if more := len(n.elems) - keep; more > 0 {
			if keep > 0 {
				w.WriteByte(',')
			}
			fmt.Fprintf(w, `{"…":"%d more items"}`, more)
		}
		w.WriteByte(']')
	case objNode:
		w.WriteByte('{')
		for i, k := range n.keys {
			if i > 0 {
				w.WriteByte(',')
			}
			writeString(w, k)
			w.WriteByte(':')
			n.elems[i].write(w, level)
		}
		w.WriteByte('}')
	}
}

// writeString writes s as a JSON string without HTML escaping.
func writeString(w io.Writer, s string) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s) // encoding a string can't fail
	_, _ = w.Write(bytes.TrimSuffix(b.Bytes(), []byte("\n")))
}
