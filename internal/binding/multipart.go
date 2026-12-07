package binding

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime/multipart"
	"net/textproto"
	"slices"
	"strings"
	"sync"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/files"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/spec"
)

// multipartBody is a multipart/form-data request body built from a checked
// body object. Files are streamed from disk, and the length is known up
// front, so the request isn't chunked.
type multipartBody struct {
	io.Reader
	contentType string
	length      int64
	files       []*files.Upload
	once        sync.Once
}

// Close closes the body's files. It is safe to call more than once.
func (m *multipartBody) Close() error {
	var errs []error
	m.once.Do(func() {
		for _, f := range m.files {
			errs = append(errs, f.Close())
		}
	})
	return errors.Join(errs...)
}

// multipart encodes body, which c has checked against op's body schema, as
// multipart/form-data. The fields at binary, the paths c found, are local
// files opened through the upload roots; a path that can't be opened is a
// problem added to c. Other fields follow their schema: an array of scalars
// repeats its key, a scalar is sent as text (booleans as true and false),
// anything else (objects, arrays of objects, schemas of any type, such as
// custom_fields) as one JSON string, and null is left out.
func (b *Binding) multipart(c *checker, op *spec.Operation, body map[string]any, binary []string) (*multipartBody, error) {
	isFile := map[string]bool{}
	for _, p := range binary {
		name, ok := strings.CutPrefix(p, "body.")
		if !ok || strings.ContainsAny(name, ".[") {
			c.add(p, "is a file, which multipart can only send as a top-level body field", nil)
			continue
		}
		isFile[name] = true
	}
	root, _ := c.resolve(op.Body.Schema)
	props := map[string]*spec.Schema{}
	if root != nil {
		props = root.Properties
	}

	out := &multipartBody{}
	var segments []io.Reader
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	field := func(name, value string) error {
		w, err := mw.CreateFormField(name)
		if err != nil {
			return err
		}
		_, err = io.WriteString(w, value)
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(body)) {
		v := body[name]
		if v == nil {
			continue
		}
		if isFile[name] {
			path, _ := v.(string)
			f, err := b.opts.Uploads.Open(path)
			if err != nil {
				var ue *files.UploadError
				if !errors.As(err, &ue) {
					_ = out.Close()
					return nil, err
				}
				c.add("body."+name, ue.Reason, nil)
				continue
			}
			out.files = append(out.files, f)
			h := textproto.MIMEHeader{}
			h.Set("Content-Disposition", multipart.FileContentDisposition(name, f.Name))
			h.Set("Content-Type", "application/octet-stream")
			if _, err := mw.CreatePart(h); err != nil {
				_ = out.Close()
				return nil, err
			}
			segments = append(segments, bytes.NewReader(bytes.Clone(buf.Bytes())), io.LimitReader(f, f.Size))
			out.length += int64(buf.Len()) + f.Size
			buf.Reset()
			continue
		}
		var err error
		switch formKind(c, props[name], v) {
		case formRepeated:
			for _, x := range v.([]any) {
				if err = field(name, scalar(x)); err != nil {
					break
				}
			}
		case formScalar:
			err = field(name, scalar(v))
		default:
			var j []byte
			if j, err = json.Marshal(v); err == nil {
				err = field(name, string(j))
			}
		}
		if err != nil {
			_ = out.Close()
			return nil, fmt.Errorf("binding: encoding %s: %w", name, err)
		}
	}
	if len(c.problems) > 0 {
		_ = out.Close()
		return nil, nil
	}
	if err := mw.Close(); err != nil {
		_ = out.Close()
		return nil, err
	}
	segments = append(segments, bytes.NewReader(bytes.Clone(buf.Bytes())))
	out.length += int64(buf.Len())
	out.Reader = io.MultiReader(segments...)
	out.contentType = mw.FormDataContentType()
	return out, nil
}

type formEncoding int

const (
	formJSON formEncoding = iota
	formScalar
	formRepeated
)

// formKind is how a form sends v, a field with schema s.
func formKind(c *checker, s *spec.Schema, v any) formEncoding {
	s, _ = c.resolve(s)
	if s == nil {
		return formJSON
	}
	if len(s.Enum) > 0 || isScalarType(s.Type) {
		return formScalar
	}
	if s.Type == "array" {
		items, _ := c.resolve(s.Items)
		if _, ok := v.([]any); ok && items != nil && (len(items.Enum) > 0 || isScalarType(items.Type)) {
			return formRepeated
		}
	}
	// oneOf/anyOf of scalars (such as a nullable enum) send a scalar as text.
	if len(s.OneOf)+len(s.AnyOf) > 0 {
		switch v.(type) {
		case string, json.Number, bool:
			return formScalar
		}
	}
	return formJSON
}

func isScalarType(t string) bool {
	return t == "string" || t == "integer" || t == "number" || t == "boolean"
}
