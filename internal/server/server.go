// Package server is the MCP server: its instructions and its three tools,
// search, describe and execute.
package server

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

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
	// Blocked reports whether execute refuses op, such as a write in
	// read-only mode. Nil blocks nothing.
	Blocked func(op spec.Operation) bool
	// Suggest returns up to limit operations or schemas whose names are
	// close to name, best first, for describe's error when name matches
	// neither. Nil suggests nothing.
	Suggest func(ctx context.Context, name string, limit int) ([]string, error)
}

// ReadOnly returns a Blocked func that blocks every write when on is true.
func ReadOnly(on bool) func(spec.Operation) bool {
	return func(op spec.Operation) bool { return on && op.IsWrite }
}

// New returns the MCP server.
func New(opts Options) (*server.MCPServer, error) {
	if opts.Artifacts == nil || opts.Artifacts.Model == nil {
		return nil, errors.New("no operation model")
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
	s.AddTool(searchTool, notYet("search is not implemented yet (#9). Use describe with an operationId."))
	s.AddTool(executeTool, notYet("execute is not implemented yet (#10)."))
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

// The placeholders until #9 and #10.
var (
	searchTool = mcp.NewTool("search",
		mcp.WithDescription("Find API operations. Not implemented yet."),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithOpenWorldHintAnnotation(false),
	)
	executeTool = mcp.NewTool("execute",
		mcp.WithDescription("Run code against the API. Not implemented yet."),
	)
)

func notYet(msg string) server.ToolHandlerFunc {
	return func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return mcp.NewToolResultError(msg), nil
	}
}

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
	near, err := d.opts.Suggest(ctx, name, suggestLimit)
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
		if opts.Blocked != nil && opts.Blocked(op) {
			line += " Blocked: PAPERLESS_MCP_READ_ONLY is on, so execute refuses it."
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
