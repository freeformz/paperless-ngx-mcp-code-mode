// Package binding is the typed api object scripts call: one host function
// per operation, api.<operationId>(params?, body?), and api.paginate. Each
// call is checked against the operation model before anything is sent, and
// failures reach the script as ApiError, ValidationError, RefusedError or
// NotSupportedError. See docs/PRD.md section 5.4.1.
package binding

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/files"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/paperless"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/policy"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/sandbox"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/spec"
)

// The error classes the binding throws.
const (
	ApiError          = "ApiError"
	ValidationError   = "ValidationError"
	RefusedError      = "RefusedError"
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
)

//go:embed paginate.js
var paginateJS string

// paginatedMarker is where paginate.js takes the paginated operationIds.
const paginatedMarker = "__PAGINATED__"

// Options configure a Binding.
type Options struct {
	// Policies are PAPERLESS_MCP_POLICIES: a call that one of them refuses
	// throws RefusedError and sends nothing. The zero Set has none, so it
	// allows every call; the mcp command always passes the configured list.
	Policies policy.Set
	// Downloads is where binary responses are written. Without it, a call
	// that returns a file throws NotSupportedError.
	Downloads *files.Downloads
	// Uploads are the roots binary body fields are read from. Without them,
	// every upload is refused as disabled.
	Uploads *files.Uploads
	// Logger gets the server's warnings, such as an operation the schema
	// says returns JSON returning a file. Nil discards them.
	Logger *slog.Logger
}

// Binding turns the operation model into the sandbox's host functions.
type Binding struct {
	client *paperless.Client
	opts   Options
	ops    map[string]*spec.Operation
	pops   map[string]policy.Op // what the policies see of each operation
	ids    []string             // every operationId, in model order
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
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	b := &Binding{client: c, opts: opts, ops: map[string]*spec.Operation{}, pops: map[string]policy.Op{}, schemas: m.Schemas}
	for i := range m.Operations {
		op := &m.Operations[i]
		b.ops[op.ID] = op
		b.pops[op.ID] = policy.NewOp(op.ID, op.Method, op.Path, op.Tags, op.IsWrite)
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
		ErrorClasses: []string{ApiError, ValidationError, RefusedError, NotSupportedError},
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
// JSON, or, for a file, where it was saved.
func (b *Binding) call(ctx context.Context, op *spec.Operation, args json.RawMessage) (json.RawMessage, error) {
	req, err := b.prepare(ctx, op, args)
	if err != nil {
		return nil, err
	}
	if req.Body != nil {
		// The client closes it, but not when it refuses to send.
		defer req.Body.Close()
	}
	resp, err := b.client.Do(req)
	if err != nil {
		return nil, b.apiError(op, req, 0, b.client.Scrub(err.Error()), nil)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, b.errorResponse(op, req, resp)
	}
	if op.IsBinaryResponse {
		return b.download(ctx, op, req, resp, resp.Body)
	}
	body := bufio.NewReader(resp.Body)
	if _, err := body.Peek(1); err == io.EOF {
		return json.RawMessage("null"), nil
	}
	if ct := resp.Header.Get("Content-Type"); !isJSON(ct) {
		// The schema says JSON, so the schema is wrong; report it upstream
		// (PRD 5.7). The file is still the answer.
		b.opts.Logger.Warn("an operation the schema says returns JSON returned a file; the schema may be wrong",
			"operation", op.ID, "content_type", b.client.Scrub(ct))
		return b.download(ctx, op, req, resp, body)
	}
	data, err := io.ReadAll(body)
	if err != nil {
		return nil, b.apiError(op, req, 0, "reading the response: "+b.client.Scrub(err.Error()), nil)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return json.RawMessage("null"), nil
	}
	if !json.Valid(data) {
		return nil, b.apiError(op, req, resp.StatusCode, "the response is not valid JSON", nil)
	}
	return b.redact(op, data)
}

// download saves a file response's body r to the download directory and
// returns a files.Downloaded.
func (b *Binding) download(ctx context.Context, op *spec.Operation, req *http.Request, resp *http.Response, r io.Reader) (json.RawMessage, error) {
	if b.opts.Downloads == nil {
		return nil, notSupported(op, op.ID+" returns a file, and no download directory is configured")
	}
	// The headers reach the script in the result, so the token is scrubbed
	// from them: from the name before the file gets it, so the path matches.
	ct := b.client.Scrub(resp.Header.Get("Content-Type"))
	name := files.Filename(resp.Header.Get("Content-Disposition"), ct, fallbackName(op, req), b.client.Scrub)
	path, n, err := b.opts.Downloads.Save(ctx, r, name)
	if err != nil {
		return nil, b.apiError(op, req, 0, "saving the response: "+b.client.Scrub(err.Error()), nil)
	}
	if ct == "" {
		ct = "application/octet-stream"
	}
	return json.Marshal(files.Downloaded{Path: path, ContentType: ct, Bytes: n, Filename: name})
}

// fallbackName names a download that paperless gave no filename: the
// operationId and the path parameters' values, such as
// documents_thumb_retrieve-42.
func fallbackName(op *spec.Operation, req *http.Request) string {
	name := op.ID
	tmpl := strings.Split(op.Path, "/")
	got := strings.Split(req.URL.EscapedPath(), "/")
	if len(tmpl) != len(got) {
		return name
	}
	for i, seg := range tmpl {
		if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
			v, err := url.PathUnescape(got[i])
			if err != nil {
				v = got[i]
			}
			name += "-" + v
		}
	}
	return name
}

// errorResponse is the ApiError for a non-2xx response.
func (b *Binding) errorResponse(op *spec.Operation, req *http.Request, resp *http.Response) error {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, errorReadLimit))
	text := b.client.Scrub(strings.ToValidUTF8(string(raw), ""))
	var body any = nil
	var quoted string
	var compact bytes.Buffer
	if clean, err := b.client.ScrubJSON([]byte(text)); err == nil && json.Compact(&compact, clean) == nil {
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

// refused is the RefusedError for a call the policies refused, with the
// validation problems, if any, as well.
func refused(op *spec.Operation, refusals []policy.Refusal, c *checker) error {
	msgs := make([]string, len(refusals))
	for i, r := range refusals {
		msgs[i] = r.Message
	}
	msg := op.ID + ": " + strings.Join(msgs, "; ")
	props := map[string]any{"operationId": op.ID, "refusals": refusals}
	if len(c.problems) > 0 {
		props["problems"] = c.problems
		msg += "; the arguments are also invalid: " + c.summary()
	}
	return &sandbox.HostError{Class: RefusedError, Message: msg, Props: props}
}

// prepare checks a call's arguments against op and its policies, and builds
// its request. Every policy runs, and the refusals come with the validation
// problems in one RefusedError.
func (b *Binding) prepare(ctx context.Context, op *spec.Operation, args json.RawMessage) (*http.Request, error) {
	c := &checker{schemas: b.schemas}
	var list []json.RawMessage
	if err := json.Unmarshal(args, &list); err != nil {
		return nil, fmt.Errorf("binding: reading the arguments: %w", err)
	}
	if len(list) > 2 {
		c.add("arguments", fmt.Sprintf("takes (params?, body?), got %d arguments", len(list)), nil)
		if r := b.opts.Policies.Check(b.pops[op.ID], nil, nil, false); len(r) > 0 {
			return nil, refused(op, r, c)
		}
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
	var bodyValue any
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
		bodyValue = v
		c.value("body", v, op.Body.Schema)
	}
	if r := b.opts.Policies.Check(b.pops[op.ID], sentParams(op, params), bodyValue, len(c.problems) == 0); len(r) > 0 {
		return nil, refused(op, r, c)
	}
	if len(c.problems) > 0 {
		return nil, c.err(op)
	}
	var form *multipartBody
	if op.Body != nil && body != nil && (len(c.binary) > 0 || !acceptsJSON(op.Body.ContentTypes)) {
		if !slices.Contains(op.Body.ContentTypes, "multipart/form-data") {
			return nil, notSupported(op, op.ID+" takes a file but not as multipart/form-data")
		}
		obj, ok := bodyValue.(map[string]any)
		if !ok {
			return nil, notSupported(op, op.ID+" takes multipart/form-data, which needs an object body")
		}
		f, err := b.multipart(c, op, obj, c.binary)
		if err != nil {
			return nil, err
		}
		if len(c.problems) > 0 {
			return nil, c.err(op)
		}
		form = f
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
	if form != nil {
		rd = form
	}
	req, err := http.NewRequestWithContext(ctx, op.Method, u, rd)
	if err != nil {
		if form != nil {
			_ = form.Close()
		}
		return nil, fmt.Errorf("binding: building the request: %w", err)
	}
	switch {
	case form != nil:
		req.ContentLength = form.length
		req.Header.Set("Content-Type", form.contentType)
	case body != nil:
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

// sentParams is params as the request will carry them, which is what the
// policies see: a null parameter is left out, and the string items of an
// explode=false array are split at their commas, since they are sent
// comma-joined, so ["id,content"] reads as ["id", "content"].
func sentParams(op *spec.Operation, params map[string]any) map[string]any {
	commaJoined := map[string]bool{}
	for _, p := range op.Params {
		if p.In == "query" && p.Explode != nil && !*p.Explode {
			commaJoined[p.Name] = true
		}
	}
	out := make(map[string]any, len(params))
	for k, v := range params {
		if v == nil {
			continue
		}
		if items, ok := v.([]any); ok && commaJoined[k] {
			var split []any
			for _, x := range items {
				if s, ok := x.(string); ok {
					for _, part := range strings.Split(s, ",") {
						split = append(split, part)
					}
					continue
				}
				split = append(split, x)
			}
			v = split
		}
		out[k] = v
	}
	return out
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
