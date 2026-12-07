package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/sandbox"
)

// newExecuteTool is execute's definition. Its description gives opts' limits;
// readOnly, whether the policies refuse every write, sets its annotations.
func newExecuteTool(opts Options, readOnly bool) mcp.Tool {
	l := opts.Limits
	return mcp.NewTool("execute",
		mcp.WithDescription("Run JavaScript or TypeScript against the Paperless-ngx API. code is the body of an async function: "+
			"await calls and return the value you want. It can use api.<operationId>(params, body) (see describe), "+
			"api.paginate(operationId, params, {max}), console.log/warn/error and sleep(ms). "+
			fmt.Sprintf("Limits: %s, %d API calls, a %s result (a larger one is truncated) and %s of logs. ",
				l.Timeout, l.MaxCalls, size(l.ResultMaxBytes), size(l.LogMaxBytes))+
			"Errors to catch with instanceof: ApiError {status, body}, ValidationError {problems}, RefusedError {refusals, problems} (by a call policy), NotSupportedError. "+
			"Returns {result, logs, calls, truncated, hint}."),
		mcp.WithString("code", mcp.Required(), mcp.Description("The body of an async function, in JavaScript or TypeScript.")),
		mcp.WithReadOnlyHintAnnotation(readOnly),
		mcp.WithDestructiveHintAnnotation(!readOnly),
		mcp.WithIdempotentHintAnnotation(false),
		mcp.WithOpenWorldHintAnnotation(true),
	)
}

// size is n bytes, in KiB when it is a whole number of them.
func size(n int) string {
	if n > 0 && n%1024 == 0 {
		return fmt.Sprintf("%dKiB", n/1024)
	}
	return fmt.Sprintf("%d bytes", n)
}

// executed is execute's result on success. Empty logs and a false truncated
// are left out to save tokens.
type executed struct {
	Result    json.RawMessage `json:"result"`
	Logs      string          `json:"logs,omitempty"`
	Calls     int             `json:"calls"`
	Truncated bool            `json:"truncated,omitempty"`
	Hint      string          `json:"hint,omitempty"`
}

// failed is execute's result when the script fails or breaks a limit.
type failed struct {
	Error string `json:"error"`
	Logs  string `json:"logs,omitempty"`
	Calls int    `json:"calls"`
}

type executor struct {
	rt  sandbox.Runtime
	log *slog.Logger
}

func (e *executor) handle(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	code, err := req.RequireString("code")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if e.rt == nil {
		return mcp.NewToolResultError("execute is not available: the server has no sandbox."), nil
	}
	start := time.Now()
	res, err := e.rt.Run(ctx, code)
	if res == nil {
		res = &sandbox.Result{}
	}
	e.log.Info("execute", "outcome", outcome(err), "calls", res.Calls, "truncated", res.Truncated,
		"took", time.Since(start).Round(time.Millisecond))
	if err != nil {
		return jsonResult(failed{Error: err.Error(), Logs: res.Logs, Calls: res.Calls}, true)
	}
	result := res.Result
	if len(result) == 0 {
		result = json.RawMessage("null")
	}
	return jsonResult(executed{Result: result, Logs: res.Logs, Calls: res.Calls, Truncated: res.Truncated, Hint: res.Hint}, false)
}

// jsonResult is v as a text result, without escaping <, > and &.
func jsonResult(v any, isError bool) (*mcp.CallToolResult, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return mcp.NewToolResultError("execute: encoding the result: " + err.Error()), nil
	}
	res := mcp.NewToolResultText(string(bytes.TrimSuffix(b.Bytes(), []byte("\n"))))
	res.IsError = isError
	return res, nil
}

// outcome names how a Run ended, for the log.
func outcome(err error) string {
	var se *sandbox.ScriptError
	switch {
	case err == nil:
		return "ok"
	case errors.As(err, &se):
		return se.Name
	case errors.Is(err, sandbox.ErrTimeout):
		return "timeout"
	case errors.Is(err, sandbox.ErrCallLimit):
		return "call limit"
	case errors.Is(err, sandbox.ErrStalled):
		return "stalled"
	case errors.Is(err, context.Canceled):
		return "cancelled"
	}
	return "error"
}
