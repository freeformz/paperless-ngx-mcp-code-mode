// Package server is the MCP server: its instructions and its three tools,
// search, describe and execute.
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/sandbox"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/spec"
)

// Name is the server's name in the MCP handshake.
const Name = "paperless-ngx-mcp-code-mode"

// Depth limits for describe.
const (
	defaultDepth = 1
	maxDepth     = 3
)

// suggestLimit is how many suggestions a miss lists.
const suggestLimit = 5

// Options configure the server.
type Options struct {
	// Artifacts are the processed spec. Required.
	Artifacts *spec.Artifacts
	// Version is the server's version in the MCP handshake.
	Version string
	// ReadOnly is PAPERLESS_MCP_READ_ONLY: search and describe mark the
	// operations that ReadOnly(true) blocks, and describe says why an
	// allow-listed POST isn't blocked.
	ReadOnly bool
	// Runtime runs execute's code, with the typed binding installed. Nil
	// makes execute return an error.
	Runtime sandbox.Runtime
	// Limits are the Runtime's limits, which execute's description gives.
	// Required with a Runtime.
	Limits sandbox.Limits
	// Logger gets one line per execute: its outcome, calls and duration,
	// never the code, result or logs. Nil logs nothing.
	Logger *slog.Logger
	// Search returns the operationIds of up to limit operations matching
	// query, best first. Required.
	Search func(ctx context.Context, query string, limit int) ([]string, error)
	// Suggest returns up to limit operations or schemas whose names are
	// close to name, best first, for describe's error when name matches
	// neither. Nil suggests nothing.
	Suggest func(ctx context.Context, name string, limit int) ([]string, error)
}

// readOnlyAllowed are the POST operations that only read, so read-only mode
// allows them, with the reason describe shows; checked against paperless-ngx
// 3.5.1's views. PRD 5.4 lists them, and the POSTs considered and left out.
var readOnlyAllowed = map[string]string{
	"documents_selection_data_create": "it only counts tags, correspondents, document types, storage paths and custom fields across the selected documents.",
	"storage_paths_test":              "it only renders a storage-path template against a document.",
	"bulk_download":                   "it only builds a ZIP of the selected documents, in a temporary file that it deletes.",
}

// ReadOnly returns the func that says whether read-only mode refuses op:
// when on is true, every write but the allow-listed POSTs that only read.
func ReadOnly(on bool) func(spec.Operation) bool {
	return func(op spec.Operation) bool {
		_, allowed := readOnlyAllowed[op.ID]
		return on && op.IsWrite && !allowed
	}
}

// MissingFromAllowList returns the allow-listed operationIds that m lacks,
// sorted, such as those a newer paperless renamed.
func MissingFromAllowList(m *spec.Model) []string {
	have := make(map[string]bool, len(m.Operations))
	for _, op := range m.Operations {
		have[op.ID] = true
	}
	var missing []string
	for id := range readOnlyAllowed {
		if !have[id] {
			missing = append(missing, id)
		}
	}
	slices.Sort(missing)
	return missing
}

// New returns the MCP server.
func New(opts Options) (*server.MCPServer, error) {
	if opts.Artifacts == nil || opts.Artifacts.Model == nil {
		return nil, errors.New("no operation model")
	}
	if opts.Search == nil {
		return nil, errors.New("no search index")
	}
	if opts.Runtime != nil && opts.Limits == (sandbox.Limits{}) {
		return nil, errors.New("a Runtime needs its Limits")
	}
	log := opts.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	ops := make(map[string]spec.Operation, len(opts.Artifacts.Model.Operations))
	for _, op := range opts.Artifacts.Model.Operations {
		ops[op.ID] = op
	}
	d := &describer{opts: opts, ops: ops}

	s := server.NewMCPServer(Name, opts.Version,
		server.WithToolCapabilities(false),
		server.WithInstructions(Instructions),
		server.WithInputSchemaValidation(),
		server.WithStrictInputSchemaDefault(),
		server.WithRecovery(),
	)
	s.AddTool(describeTool, d.handle)
	s.AddTool(searchTool, d.search)
	s.AddTool(newExecuteTool(opts), (&executor{rt: opts.Runtime, log: log}).handle)
	return s, nil
}

var describeTool = mcp.NewTool("describe",
	mcp.WithDescription("Show one API operation's TypeScript signature for api.<operationId>(params, body), "+
		"with notes (write, binary, paginated, upload), or one schema's declaration. "+
		"Types nested deeper than depth are given by name; describe a name to see it."),
	mcp.WithString("operation", mcp.Required(),
		mcp.Description("An operationId, or a schema name such as Document or #/components/schemas/Document.")),
	mcp.WithInteger("depth", mcp.Min(0), mcp.Max(maxDepth),
		mcp.Description("Levels of named types to inline: for an operation, counted from its params, body and result; for a schema, from its properties. Default 1.")),
	mcp.WithReadOnlyHintAnnotation(true),
	mcp.WithDestructiveHintAnnotation(false),
	mcp.WithIdempotentHintAnnotation(true),
	mcp.WithOpenWorldHintAnnotation(false),
)

// Limits for search.
const (
	defaultLimit = 10
	maxLimit     = 50
)

// summaryMax is how much of an operation's description a search hit shows.
const summaryMax = 100

var searchTool = mcp.NewTool("search",
	mcp.WithDescription("Find API operations by words, tolerating typos. Returns one line per operation, "+
		"best first: operationId METHOD path — description, with [write], [blocked] or [deprecated]. Describe one next."),
	mcp.WithString("query", mcp.Required(),
		mcp.Description("Words for what you want to do, such as \"add tag to documents\" or \"download pdf\".")),
	mcp.WithInteger("limit", mcp.Min(1), mcp.Max(maxLimit), mcp.Description("Most operations to return. Default 10.")),
	mcp.WithReadOnlyHintAnnotation(true),
	mcp.WithDestructiveHintAnnotation(false),
	mcp.WithIdempotentHintAnnotation(true),
	mcp.WithOpenWorldHintAnnotation(false),
)

type describer struct {
	opts Options
	ops  map[string]spec.Operation
}

// handle serves describe. Every failure is a tool error, which the model
// sees, rather than a protocol error.
func (d *describer) handle(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	name, ok := args["operation"].(string)
	if !ok || strings.TrimSpace(name) == "" {
		return mcp.NewToolResultError("operation is required: an operationId or a schema name"), nil
	}
	name = strings.TrimSpace(name)
	depth := defaultDepth
	if v, ok := args["depth"]; ok {
		n, ok := wholeNumber(v)
		if !ok || n < 0 || n > maxDepth {
			return mcp.NewToolResultErrorf("depth must be a whole number from 0 to %d", maxDepth), nil
		}
		depth = n
	}
	text, err := d.describe(ctx, name, depth)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return mcp.NewToolResultText(text), nil
}

// search serves search.
func (d *describer) search(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	q, ok := args["query"].(string)
	if !ok || strings.TrimSpace(q) == "" {
		return mcp.NewToolResultError("query is required: words for the operation you want"), nil
	}
	limit := defaultLimit
	if v, ok := args["limit"]; ok {
		n, ok := wholeNumber(v)
		if !ok || n < 1 || n > maxLimit {
			return mcp.NewToolResultErrorf("limit must be a whole number from 1 to %d", maxLimit), nil
		}
		limit = n
	}
	ids, err := d.opts.Search(ctx, q, limit)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	var b strings.Builder
	for _, id := range ids {
		op, ok := d.ops[id]
		if !ok {
			continue
		}
		b.WriteString(hitLine(d.opts, op))
		b.WriteString("\n")
	}
	if b.Len() == 0 {
		return mcp.NewToolResultText(fmt.Sprintf("No operations match %q. Try other or fewer words, or a resource name such as documents, tags or mail_rules.", q)), nil
	}
	return mcp.NewToolResultText(b.String()), nil
}

// hitLine is a search hit: operationId, method, path, the start of the
// description, and marks.
func hitLine(opts Options, op spec.Operation) string {
	line := op.ID + " " + op.Method + " " + op.Path
	if s := summary(op); s != "" {
		line += " — " + s
	}
	if op.IsWrite {
		line += " [write]"
	}
	if ReadOnly(opts.ReadOnly)(op) {
		line += " [blocked]"
	}
	if op.Deprecated {
		line += " [deprecated]"
	}
	return line
}

// summary is op's summary, or its description's first line, cut on a word
// boundary to about summaryMax characters.
func summary(op spec.Operation) string {
	s := op.Summary
	if s == "" {
		s, _, _ = strings.Cut(strings.TrimSpace(op.Description), "\n")
	}
	s = strings.TrimSpace(s)
	if len(s) <= summaryMax {
		return s
	}
	cut := strings.LastIndexByte(s[:summaryMax], ' ')
	if cut <= 0 {
		cut = summaryMax
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
	}
	return strings.TrimRight(s[:cut], " ,.;:") + "…"
}

// wholeNumber returns v as an int when it is a whole JSON number.
func wholeNumber(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), n >= math.MinInt32 && n <= math.MaxInt32
	case float64:
		if n != math.Trunc(n) || n < math.MinInt32 || n > math.MaxInt32 {
			return 0, false
		}
		return int(n), true
	}
	return 0, false
}

// describe renders the operation or schema called name at depth.
func (d *describer) describe(ctx context.Context, name string, depth int) (string, error) {
	r := spec.Renderer{Model: d.opts.Artifacts.Model, Depth: depth}
	if op, ok := d.ops[name]; ok {
		sig, names, err := r.Describe(op)
		if err != nil {
			return "", err
		}
		return sig + "\n" + notes(d.opts, op) + typesByName(names), nil
	}
	schema := strings.TrimPrefix(name, "#/components/schemas/")
	if _, ok := d.opts.Artifacts.Model.Schemas[schema]; ok || schema == "DownloadedFile" {
		decl, names, err := r.Declaration(schema)
		if err != nil {
			return "", err
		}
		return decl + typesByName(names), nil
	}
	return "", d.miss(ctx, name)
}

// miss is the error for a name that is neither an operation nor a schema.
func (d *describer) miss(ctx context.Context, name string) error {
	msg := fmt.Sprintf("no operation or schema named %q", name)
	if d.opts.Suggest == nil {
		return errors.New(msg + "; use search to find operations")
	}
	near, err := d.opts.Suggest(ctx, strings.TrimPrefix(name, "#/components/schemas/"), suggestLimit)
	if err != nil || len(near) == 0 {
		return errors.New(msg + "; use search to find operations")
	}
	return fmt.Errorf("%s; did you mean %s?", msg, strings.Join(near, ", "))
}

// notes lists what the signature doesn't say about op, or nothing.
func notes(opts Options, op spec.Operation) string {
	var lines []string
	if op.IsWrite {
		line := "Write: it changes data in paperless."
		if ReadOnly(opts.ReadOnly)(op) {
			line += " Blocked: PAPERLESS_MCP_READ_ONLY is on, so execute refuses it."
		} else if reason, ok := readOnlyAllowed[op.ID]; ok && opts.ReadOnly {
			line += " Allowed in read-only mode: " + reason
		}
		lines = append(lines, line)
	}
	if op.IsBinaryResponse {
		lines = append(lines, "Binary response: the body is written to a file in the download folder, "+
			"and the call returns a DownloadedFile {path, contentType, bytes, filename}.")
	}
	if op.IsPaginated {
		lines = append(lines, fmt.Sprintf("Paginated: one call returns one page {count, next, previous, results}; "+
			"for await (const x of api.paginate(%q, params, {max})) iterates every result.", op.ID))
	}
	if isUpload(opts.Artifacts.Model, op) {
		lines = append(lines, "Upload: a binary field takes a local file path, which must be inside "+
			"PAPERLESS_MCP_UPLOAD_DIRS; the file is sent as multipart/form-data.")
	}
	if op.Deprecated {
		lines = append(lines, "Deprecated.")
	}
	if len(lines) == 0 {
		return ""
	}
	return "\nNotes:\n- " + strings.Join(lines, "\n- ") + "\n"
}

// typesByName lists the types a rendering names rather than inlines.
func typesByName(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return "\nTypes by name: " + strings.Join(names, ", ") + ". Describe one by its name to see it.\n"
}

// isUpload reports whether op takes multipart/form-data with a binary field.
func isUpload(m *spec.Model, op spec.Operation) bool {
	if op.Body == nil || !slices.Contains(op.Body.ContentTypes, "multipart/form-data") {
		return false
	}
	return hasBinary(m, op.Body.Schema, map[string]bool{})
}

// hasBinary reports whether s, or a schema inside it, is a binary string.
func hasBinary(m *spec.Model, s *spec.Schema, seen map[string]bool) bool {
	if s == nil {
		return false
	}
	if s.Ref != "" {
		if seen[s.Ref] {
			return false
		}
		seen[s.Ref] = true
		return hasBinary(m, m.Schemas[s.Ref], seen)
	}
	if s.Type == "string" && s.Format == "binary" {
		return true
	}
	if hasBinary(m, s.Items, seen) || hasBinary(m, s.AdditionalProperties, seen) {
		return true
	}
	for _, p := range s.Properties {
		if hasBinary(m, p, seen) {
			return true
		}
	}
	for _, group := range [][]*spec.Schema{s.OneOf, s.AnyOf, s.AllOf} {
		for _, o := range group {
			if hasBinary(m, o, seen) {
				return true
			}
		}
	}
	return false
}
