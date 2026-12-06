// Package sandbox runs the JavaScript and TypeScript that execute receives.
// Each Run gets a fresh goja VM with no filesystem, network or environment;
// the script reaches the host only through the host functions in Config.
// See docs/PRD.md section 5.4.
package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Fixed engine limits. They aren't configurable.
const (
	// MaxConcurrentRuns is how many Runs of one Runtime execute at once. A
	// Run waiting for a slot spends its own time limit waiting.
	MaxConcurrentRuns = 4
	// MaxInflightCalls is how many host calls one Run has in flight at once,
	// so Promise.all over many items can't open many requests together.
	MaxInflightCalls = 4
	// MaxCallStackSize bounds recursion; goja has no limit by default.
	MaxCallStackSize = 10000
	// RegexMatchTimeout bounds one regular expression match, which goja
	// can't interrupt. A match that runs longer throws a catchable error.
	RegexMatchTimeout = time.Second
	// maxFrames is how many stack frames a ScriptError keeps.
	maxFrames = 20
)

// Limits bound one Run.
type Limits struct {
	// Timeout covers the whole Run: waiting for a slot, the transform, the
	// script and its host calls.
	Timeout time.Duration
	// MaxCalls bounds the calls to counted host functions.
	MaxCalls int
	// ResultMaxBytes caps the result's JSON; a larger result is truncated.
	ResultMaxBytes int
	// LogMaxBytes caps the captured console output.
	LogMaxBytes int
}

// HostFunc is a Go function the script can call. In the script it is an
// async function at Path (such as "api.documents_list"), whose arguments
// reach Call as a JSON array, and whose promise resolves to Call's JSON
// result. An error rejects the promise: a *HostError with its class, any
// other error as a plain Error with its message.
type HostFunc struct {
	Path string
	// Counted calls count toward Limits.MaxCalls.
	Counted bool
	// Call runs on its own goroutine. ctx is done when the Run ends.
	Call func(ctx context.Context, args json.RawMessage) (json.RawMessage, error)
}

// HostError is an error a HostFunc returns to throw a specific error class
// in the script. Class must be one of Config.ErrorClasses; Props become
// fields of the error object.
type HostError struct {
	Class   string
	Message string
	Props   map[string]any
}

func (e *HostError) Error() string { return e.Class + ": " + e.Message }

// Config is everything a Runtime needs.
type Config struct {
	Limits Limits
	Funcs  []HostFunc
	// ErrorClasses are defined as global subclasses of Error, so scripts can
	// test caught errors with instanceof.
	ErrorClasses []string
	// Script, if set, is JavaScript run as a script after the host
	// functions are installed and before the user's code, to add helpers
	// written in JavaScript, such as api.paginate. It runs in sloppy mode
	// at global scope, so it should wrap itself in a function. Its own
	// failure fails the Run.
	Script string
	// Missing, if set, is asked for the message of the TypeError thrown
	// when a script reads a member that a host function namespace (such as
	// api) doesn't have; path is the whole name, such as "api.documnets".
	// It is called on the VM's goroutine and must not block. Without it, a
	// missing member reads as undefined.
	Missing func(path string) string
}

// Result is what a Run returns, whether or not it fails.
type Result struct {
	// Result is the script's return value as JSON, possibly truncated.
	Result json.RawMessage `json:"result"`
	// Logs is the console output, one line per call, capped.
	Logs string `json:"logs"`
	// Calls is how many counted host calls the script made.
	Calls int `json:"calls"`
	// Truncated reports that Result was cut to fit; Hint then says so.
	Truncated bool   `json:"truncated"`
	Hint      string `json:"hint,omitempty"`
}

// Runtime runs scripts. It is safe for concurrent use.
type Runtime interface {
	// Run runs code as the body of an async function and returns its
	// result. On failure, the Result still holds the logs and call count.
	Run(ctx context.Context, code string) (*Result, error)
}

// Errors for limits. Run wraps them with the limit's value.
var (
	ErrTimeout   = errors.New("the script ran out of time")
	ErrCallLimit = errors.New("the script made too many API calls")
	ErrStalled   = errors.New("the script is waiting on a promise that nothing will ever settle")
)

// Frame is one stack frame in the user's code.
type Frame struct {
	Func string
	Line int
	Col  int
}

func (f Frame) String() string {
	if f.Func == "" {
		return fmt.Sprintf("at %s:%d:%d", sourceName, f.Line, f.Col)
	}
	return fmt.Sprintf("at %s (%s:%d:%d)", f.Func, sourceName, f.Line, f.Col)
}

// ScriptError is a syntax error or an uncaught exception, with positions in
// the user's own code.
type ScriptError struct {
	Name    string
	Message string
	Frames  []Frame
	// LineText is the offending line, for syntax errors.
	LineText string
}

func (e *ScriptError) Error() string {
	var b strings.Builder
	b.WriteString(e.Name)
	if e.Message != "" {
		b.WriteString(": " + e.Message)
	}
	if e.LineText != "" {
		b.WriteString("\n    " + strings.TrimSpace(e.LineText))
	}
	for _, f := range e.Frames {
		b.WriteString("\n    " + f.String())
	}
	return b.String()
}

var identRE = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*$`)

// New returns a Runtime for cfg. It checks that the host function paths and
// error class names are identifiers that don't clash with each other or
// with any global a script already has.
func New(cfg Config) (Runtime, error) {
	reserved, err := builtinGlobals()
	if err != nil {
		return nil, err
	}
	l := cfg.Limits
	if l.Timeout <= 0 || l.MaxCalls <= 0 || l.ResultMaxBytes <= 0 || l.LogMaxBytes <= 0 {
		return nil, fmt.Errorf("sandbox: every limit must be positive: %+v", l)
	}
	names := map[string]bool{}
	for _, c := range cfg.ErrorClasses {
		if !identRE.MatchString(c) || reserved[c] || names[c] {
			return nil, fmt.Errorf("sandbox: invalid or duplicate error class %q", c)
		}
		names[c] = true
	}
	paths := map[string]bool{}
	for _, f := range cfg.Funcs {
		parts := strings.Split(f.Path, ".")
		for _, p := range parts {
			if !identRE.MatchString(p) {
				return nil, fmt.Errorf("sandbox: invalid host function path %q", f.Path)
			}
		}
		if reserved[parts[0]] || names[parts[0]] || paths[f.Path] || f.Call == nil {
			return nil, fmt.Errorf("sandbox: host function %q clashes with another global or has no Call", f.Path)
		}
		paths[f.Path] = true
	}
	for p := range paths {
		for q := range paths {
			if strings.HasPrefix(q, p+".") {
				return nil, fmt.Errorf("sandbox: host function %q is also a namespace of %q", p, q)
			}
		}
	}
	rt := &gojaRuntime{cfg: cfg, slots: make(chan struct{}, MaxConcurrentRuns)}
	if cfg.Script != "" {
		prg, err := compileScript(cfg.Script)
		if err != nil {
			return nil, err
		}
		rt.script = prg
	}
	return rt, nil
}
