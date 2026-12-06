// Package binding is the typed api object scripts call: one host function
// per operation, api.<operationId>(params?, body?), and api.paginate. Each
// call is checked against the operation model before anything is sent, and
// failures reach the script as ApiError, ValidationError, ReadOnlyError or
// NotSupportedError. See docs/PRD.md section 5.4.1.
package binding

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/paperless"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/sandbox"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/spec"
)

// The error classes the binding throws.
const (
	ApiError          = "ApiError"
	ValidationError   = "ValidationError"
	ReadOnlyError     = "ReadOnlyError"
	NotSupportedError = "NotSupportedError"
)

const (
	// errorBodyLimit is how much of a non-JSON error body ApiError keeps.
	errorBodyLimit = 4 << 10
	// errorReadLimit is how much of an error body is read.
	errorReadLimit = 64 << 10
	// messageBodyLimit is how much of the error body ApiError's message
	// quotes; the whole body is in its body field.
	messageBodyLimit = 300
	// pendingIssue14 ends the message of a NotSupportedError.
	pendingIssue14 = "uploads and binary responses arrive with issue #14"
)

//go:embed paginate.js
var paginateJS string

// paginatedMarker is where paginate.js takes the paginated operationIds.
const paginatedMarker = "__PAGINATED__"

// Options configure a Binding.
type Options struct {
	// Blocked reports whether a call to op is refused with ReadOnlyError,
	// such as server.ReadOnly's func for PAPERLESS_MCP_READ_ONLY.
	Blocked func(op spec.Operation) bool
}

// Binding turns the operation model into the sandbox's host functions.
type Binding struct {
	client *paperless.Client
	opts   Options
	ops    map[string]*spec.Operation
	ids    []string // every operationId, in model order
	// paginated are the operationIds api.paginate takes.
	paginated []string
	schemas   map[string]*spec.Schema
	script    string
}

// New returns the binding for m, sending requests through c.
func New(m *spec.Model, c *paperless.Client, opts Options) (*Binding, error) {
	if m == nil || c == nil {
		return nil, fmt.Errorf("binding: a model and a client are required")
	}
	b := &Binding{client: c, opts: opts, ops: map[string]*spec.Operation{}, schemas: m.Schemas}
	for i := range m.Operations {
		op := &m.Operations[i]
		b.ops[op.ID] = op
		b.ids = append(b.ids, op.ID)
	}
	b.paginated = m.PaginatedIDs()
	list, err := json.Marshal(b.paginated)
	if err != nil {
		return nil, fmt.Errorf("binding: %w", err)
	}
	if !strings.Contains(paginateJS, paginatedMarker) {
		return nil, fmt.Errorf("binding: paginate.js lacks %s", paginatedMarker)
	}
	b.script = strings.Replace(paginateJS, paginatedMarker, string(list), 1)
	return b, nil
}

// Config is the sandbox configuration for the binding under limits.
func (b *Binding) Config(limits sandbox.Limits) sandbox.Config {
	funcs := make([]sandbox.HostFunc, 0, len(b.ids))
	for _, id := range b.ids {
		op := b.ops[id]
		funcs = append(funcs, sandbox.HostFunc{
			Path:    "api." + id,
			Counted: true,
			Call: func(ctx context.Context, args json.RawMessage) (json.RawMessage, error) {
				return b.call(ctx, op, args)
			},
		})
	}
	// api.paginate's JavaScript replaces this function, keeping it to report
	// invalid arguments, so that they count as a call like any other
	// rejected one, with suggestions worked out here.
	funcs = append(funcs, sandbox.HostFunc{Path: "api.paginate", Counted: true, Call: b.paginateProblems})
	return sandbox.Config{
		Limits:       limits,
		Funcs:        funcs,
		ErrorClasses: []string{ApiError, ValidationError, ReadOnlyError, NotSupportedError},
		Script:       b.script,
		Missing:      b.missing,
	}
}

// paginateProblems is the ValidationError for api.paginate's arguments,
// (operationId, params?, opts?), which paginate.js found invalid.
func (b *Binding) paginateProblems(_ context.Context, args json.RawMessage) (json.RawMessage, error) {
	c := &checker{schemas: b.schemas}
	v, err := decode(args)
	if err != nil {
		return nil, err
	}
	list, _ := v.([]any)
	get := func(i int) any {
		if i < len(list) {
			return list[i]
		}
		return nil
	}
	if id, ok := get(0).(string); !ok || !slices.Contains(b.paginated, id) {
		msg := "must be a paginated operation, got " + describe(get(0))
		var sugg []string
		if ok {
			sugg = suggest(id, b.paginated)
		}
		if len(sugg) == 0 {
			msg += "; they are the *_list operations: " + strings.Join(b.paginated, ", ")
		}
		c.add("operationId", msg, sugg)
	}
	if p := get(1); p != nil {
		if _, ok := p.(map[string]any); !ok {
			c.add("params", "must be an object, got "+describe(p), nil)
		}
	}
	if o, ok := get(2).(map[string]any); ok && o["max"] != nil {
		if n, ok := o["max"].(json.Number); !ok || !isInteger(n) || strings.HasPrefix(n.String(), "-") {
			c.add("opts.max", "must be an integer, 0 or more, got "+describe(o["max"]), nil)
		}
	} else if get(2) != nil && !ok {
		c.add("opts", "must be an object, got "+describe(get(2)), nil)
	}
	if len(c.problems) == 0 {
		c.add("arguments", "are invalid", nil)
	}
	return nil, c.err(&spec.Operation{ID: "paginate"})
}

// missing is the message for a script reading api.<name> that doesn't exist.
func (b *Binding) missing(path string) string {
	name := strings.TrimPrefix(path, "api.")
	s := suggest(name, append([]string{"paginate"}, b.ids...))
	if len(s) == 0 {
		return path + " is not an operation; use the search tool to find one"
	}
	for i := range s {
		s[i] = "api." + s[i]
	}
	return path + " is not an operation; did you mean " + orList(s) + "?"
}

// call runs one api call: it checks it, sends it and returns the response's
// JSON.
func (b *Binding) call(ctx context.Context, op *spec.Operation, args json.RawMessage) (json.RawMessage, error) {
	if b.opts.Blocked != nil && b.opts.Blocked(*op) {
		return nil, &sandbox.HostError{
			Class:   ReadOnlyError,
			Message: op.ID + " is a write, and PAPERLESS_MCP_READ_ONLY is on",
			Props:   map[string]any{"operationId": op.ID},
		}
	}
	req, err := b.prepare(ctx, op, args)
	if err != nil {
		return nil, err
	}
	resp, err := b.client.Do(req)
	if err != nil {
		return nil, b.apiError(op, req, 0, b.client.Scrub(err.Error()), nil)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, b.errorResponse(op, req, resp)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, b.apiError(op, req, 0, "reading the response: "+b.client.Scrub(err.Error()), nil)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return json.RawMessage("null"), nil
	}
	if ct := resp.Header.Get("Content-Type"); !isJSON(ct) {
		return nil, notSupported(op, fmt.Sprintf("%s returned %s, not JSON; %s", op.ID, ct, pendingIssue14))
	}
	if !json.Valid(data) {
		return nil, b.apiError(op, req, resp.StatusCode, "the response is not valid JSON", nil)
	}
	return data, nil
}

// errorResponse is the ApiError for a non-2xx response.
func (b *Binding) errorResponse(op *spec.Operation, req *http.Request, resp *http.Response) error {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, errorReadLimit))
	text := b.client.Scrub(strings.ToValidUTF8(string(raw), ""))
	var body any = nil
	var quoted string
	var compact bytes.Buffer
	if json.Valid([]byte(text)) && json.Compact(&compact, []byte(text)) == nil {
		body = json.RawMessage(compact.Bytes())
		quoted = compact.String()
	} else {
		if len(text) > errorBodyLimit {
			text = strings.ToValidUTF8(text[:errorBodyLimit], "") + "…"
		}
		if text != "" {
			body = text
		}
		quoted = strings.Join(strings.Fields(text), " ")
	}
	if len(quoted) > messageBodyLimit {
		quoted = strings.ToValidUTF8(quoted[:messageBodyLimit], "") + "…"
	}
	msg := strconv.Itoa(resp.StatusCode) + " " + http.StatusText(resp.StatusCode)
	if quoted != "" {
		msg += ": " + quoted
	}
	return b.apiError(op, req, resp.StatusCode, msg, body)
}

func (b *Binding) apiError(op *spec.Operation, req *http.Request, status int, msg string, body any) error {
	return &sandbox.HostError{
		Class:   ApiError,
		Message: op.ID + ": " + msg,
		Props: map[string]any{
			"status":      status,
			"operationId": op.ID,
			"method":      op.Method,
			"path":        req.URL.EscapedPath(),
			"body":        body,
		},
	}
}

func notSupported(op *spec.Operation, reason string) error {
	return &sandbox.HostError{
		Class:   NotSupportedError,
		Message: reason,
		Props:   map[string]any{"operationId": op.ID, "reason": reason},
	}
}

// prepare checks a call's arguments against op and builds its request.
func (b *Binding) prepare(ctx context.Context, op *spec.Operation, args json.RawMessage) (*http.Request, error) {
	if op.IsBinaryResponse {
		return nil, notSupported(op, op.ID+" returns a file; "+pendingIssue14)
	}
	if op.Body != nil && !acceptsJSON(op.Body.ContentTypes) {
		return nil, notSupported(op, op.ID+" takes a multipart upload; "+pendingIssue14)
	}

	c := &checker{schemas: b.schemas}
	var list []json.RawMessage
	if err := json.Unmarshal(args, &list); err != nil {
		return nil, fmt.Errorf("binding: reading the arguments: %w", err)
	}
	if len(list) > 2 {
		c.add("arguments", fmt.Sprintf("takes (params?, body?), got %d arguments", len(list)), nil)
		return nil, c.err(op)
	}
	params := map[string]any{}
	if len(list) > 0 {
		v, err := decode(list[0])
		if err != nil {
			return nil, err
		}
		switch p := v.(type) {
		case nil:
		case map[string]any:
			params = p
		default:
			c.add("params", "must be an object, got "+describe(v), nil)
		}
	}
	var body json.RawMessage
	if len(list) > 1 && string(bytes.TrimSpace(list[1])) != "null" {
		body = list[1]
	}
	c.params(op, params)
	switch {
	case op.Body == nil && body != nil:
		c.add("body", "this operation takes no body", nil)
	case op.Body != nil && body == nil && op.Body.Required:
		c.add("body", "is required", nil)
	case op.Body != nil && body != nil:
		v, err := decode(body)
		if err != nil {
			return nil, err
		}
		c.value("body", v, op.Body.Schema)
	}
	if len(c.problems) > 0 {
		return nil, c.err(op)
	}
	if len(c.binary) > 0 {
		return nil, notSupported(op, fmt.Sprintf("%s: %s is a file upload; %s", op.ID, c.binary[0], pendingIssue14))
	}

	path, query := op.Path, url.Values{}
	for _, p := range op.Params {
		v, ok := params[p.Name]
		if !ok || v == nil {
			continue
		}
		switch p.In {
		case "path":
			path = strings.ReplaceAll(path, "{"+p.Name+"}", url.PathEscape(scalar(v)))
		case "query":
			items, isArray := v.([]any)
			if !isArray {
				query.Set(p.Name, scalar(v))
				continue
			}
			strs := make([]string, len(items))
			for i, x := range items {
				strs[i] = scalar(x)
			}
			if p.Explode == nil || *p.Explode {
				query[p.Name] = strs
			} else {
				query.Set(p.Name, strings.Join(strs, ","))
			}
		}
	}
	u := b.client.OriginURL(path)
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, op.Method, u, rd)
	if err != nil {
		return nil, fmt.Errorf("binding: building the request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

// decode parses JSON keeping numbers as json.Number, so integers can be
// told from other numbers.
func decode(raw json.RawMessage) (any, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return nil, fmt.Errorf("binding: reading the arguments: %w", err)
	}
	return v, nil
}

// scalar is a checked path or query value as text.
func scalar(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case bool:
		return strconv.FormatBool(x)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func acceptsJSON(types []string) bool {
	for _, t := range types {
		if isJSON(t) {
			return true
		}
	}
	return false
}

func isJSON(contentType string) bool {
	mt, _, err := mime.ParseMediaType(contentType)
	return err == nil && (mt == "application/json" || strings.HasSuffix(mt, "+json"))
}
