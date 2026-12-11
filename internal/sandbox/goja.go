package sandbox

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dlclark/regexp2/v2"
	"github.com/dop251/goja"
	"github.com/dop251/goja/parser"
)

//go:embed prelude.js
var preludeSrc string

var prelude = sync.OnceValues(func() (*goja.Program, error) {
	return goja.Compile("prelude.js", preludeSrc, true)
})

func init() {
	// goja can't interrupt a regular expression match, so a catastrophic
	// pattern would outlive the deadline. This is process-wide, and the
	// sandbox is the only user of regexp2.
	regexp2.DefaultMatchTimeout = RegexMatchTimeout
}

// builtinGlobals lists every global a script has before host functions and
// error classes are added: the ECMAScript built-ins and the prelude's own.
var builtinGlobals = sync.OnceValues(func() (map[string]bool, error) {
	pre, err := prelude()
	if err != nil {
		return nil, fmt.Errorf("sandbox: compiling the prelude: %w", err)
	}
	vm := goja.New()
	setup, err := vm.RunProgram(pre)
	if err != nil {
		return nil, fmt.Errorf("sandbox: running the prelude: %w", err)
	}
	setupFn, ok := goja.AssertFunction(setup)
	if !ok {
		return nil, errors.New("sandbox: the prelude is not a function")
	}
	host, err := newHostObject(vm, map[string]any{"funcs": []string{}, "errorClasses": []string{}})
	if err != nil {
		return nil, fmt.Errorf("sandbox: %w", err)
	}
	if _, err := setupFn(goja.Undefined(), host); err != nil {
		return nil, fmt.Errorf("sandbox: running the prelude: %w", err)
	}
	names := map[string]bool{}
	for o := vm.GlobalObject(); o != nil; o = o.Prototype() {
		for _, k := range o.GetOwnPropertyNames() {
			names[k] = true
		}
	}
	return names, nil
})

type gojaRuntime struct {
	cfg    Config
	script *goja.Program // Config.Script, compiled
	slots  chan struct{}
}

// compileScript compiles Config.Script.
func compileScript(src string) (*goja.Program, error) {
	prg, err := goja.Compile("host-script.js", src, false)
	if err != nil {
		return nil, fmt.Errorf("sandbox: compiling the host script: %w", err)
	}
	return prg, nil
}

func (r *gojaRuntime) Run(parent context.Context, code string) (res *Result, err error) {
	res = &Result{}
	l := r.cfg.Limits
	ctx, cancel := context.WithTimeout(parent, l.Timeout)
	defer cancel()
	timeoutErr := func() error {
		if perr := parent.Err(); perr != nil {
			return perr
		}
		return fmt.Errorf("%w (limit %s)", ErrTimeout, l.Timeout)
	}
	select {
	case r.slots <- struct{}{}:
		defer func() { <-r.slots }()
	case <-ctx.Done():
		return res, timeoutErr()
	}

	js, sm, err := transform(code)
	if err != nil {
		return res, err
	}
	ex := &execution{
		cfg:       r.cfg,
		script:    r.script,
		ctx:       ctx,
		jobs:      make(chan func() error),
		callSlots: make(chan struct{}, MaxInflightCalls),
		logs:      logBuffer{max: l.LogMaxBytes},
	}
	defer func() {
		res.Logs = ex.logs.String()
		res.Calls = ex.calls
	}()
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("sandbox: internal error: %v", p)
		}
	}()
	defer func() {
		cancel()     // host calls in flight see the cancellation
		ex.wg.Wait() // and none outlives the Run
	}()

	payload, err := ex.run(js, sm)
	switch {
	case ex.fatal != nil:
		return res, ex.fatal
	case ctx.Err() != nil:
		return res, timeoutErr()
	case err != nil:
		return res, err
	}
	out, truncated, err := Truncate([]byte(payload), l.ResultMaxBytes)
	if err != nil {
		return res, err
	}
	res.Result, res.Truncated = out, truncated
	if truncated {
		res.Hint = fmt.Sprintf("The result was cut to fit %d bytes. Return fewer items, only the fields you need and excerpts of long text, or aggregate in code.", l.ResultMaxBytes)
	}
	return res, nil
}

// execution is the state of one Run. Its fields are only touched on the
// Run's goroutine, except the channels and wg.
type execution struct {
	cfg       Config
	script    *goja.Program
	ctx       context.Context
	vm        *goja.Runtime
	jobs      chan func() error
	callSlots chan struct{}
	wg        sync.WaitGroup

	inflight int
	calls    int
	fatal    error
	logs     logBuffer
	// timers holds the cancel channels of setTimeout timers in flight.
	timers map[int]chan struct{}
	// outcome is set when the script's promise settles.
	outcome *outcome
}

// outcome is how the script's promise settled: payload is the result's JSON
// when ok, else the error as {name, message, stack}.
type outcome struct {
	ok      bool
	payload string
}

func (ex *execution) run(js string, sourceMap []byte) (string, error) {
	pre, err := prelude()
	if err != nil {
		return "", fmt.Errorf("sandbox: compiling the prelude: %w", err)
	}
	// goja maps positions through the source map itself. The loader ignores
	// the path, so no script can make goja read a file.
	ast, err := goja.Parse("script.js", js+"\n//# sourceMappingURL=script.js.map",
		parser.WithSourceMapLoader(func(string) ([]byte, error) { return sourceMap, nil }))
	if err != nil {
		return "", &ScriptError{Name: "SyntaxError", Message: err.Error()}
	}
	prg, err := goja.CompileAST(ast, false)
	if err != nil {
		return "", &ScriptError{Name: "SyntaxError", Message: err.Error()}
	}

	vm := goja.New()
	ex.vm = vm
	vm.SetMaxCallStackSize(MaxCallStackSize)
	stop := context.AfterFunc(ex.ctx, func() { vm.Interrupt(ErrTimeout) })
	defer stop()

	setup, err := vm.RunProgram(pre)
	if err != nil {
		return "", fmt.Errorf("sandbox: running the prelude: %w", err)
	}
	setupFn, ok := goja.AssertFunction(setup)
	if !ok {
		return "", errors.New("sandbox: the prelude is not a function")
	}
	host, err := ex.hostObject()
	if err != nil {
		return "", fmt.Errorf("sandbox: %w", err)
	}
	runV, err := setupFn(goja.Undefined(), host)
	if err != nil {
		return "", fmt.Errorf("sandbox: running the prelude: %w", err)
	}
	runFn, ok := goja.AssertFunction(runV)
	if !ok {
		return "", errors.New("sandbox: the prelude returned no run function")
	}
	if ex.script != nil {
		if _, err := vm.RunProgram(ex.script); err != nil {
			if ex.fatal != nil {
				return "", ex.fatal
			}
			return "", fmt.Errorf("sandbox: running the host script: %w", err)
		}
	}

	main, err := vm.RunProgram(prg)
	if err != nil {
		return "", ex.runError(err)
	}
	if _, ok := goja.AssertFunction(main); !ok {
		return "", &ScriptError{Name: "SyntaxError", Message: "the code must be the body of a function; it closes the wrapper early"}
	}
	if _, err := runFn(goja.Undefined(), main); err != nil {
		return "", ex.runError(err)
	}
	for ex.outcome == nil {
		if ex.fatal != nil {
			return "", ex.fatal
		}
		if ex.inflight == 0 {
			return "", ErrStalled
		}
		select {
		case job := <-ex.jobs:
			if err := job(); err != nil {
				return "", ex.runError(err)
			}
		case <-ex.ctx.Done():
			return "", ex.ctx.Err()
		}
	}
	if !ex.outcome.ok {
		return "", scriptErrorFrom(ex.outcome.payload)
	}
	return ex.outcome.payload, nil
}

func (ex *execution) hostObject() (*goja.Object, error) {
	paths := make([]string, len(ex.cfg.Funcs))
	for i, f := range ex.cfg.Funcs {
		paths[i] = f.Path
	}
	fields := map[string]any{
		"funcs":        paths,
		"errorClasses": nonNil(ex.cfg.ErrorClasses),
		"log":          func(level, msg string) { ex.logs.add(level, msg) },
		"done":         func(ok bool, payload string) { ex.outcome = &outcome{ok: ok, payload: payload} },
		"call":         ex.call,
		"timer":        ex.timer,
		"cancelTimer":  ex.cancelTimer,
	}
	if ex.cfg.Missing != nil {
		fields["missing"] = ex.cfg.Missing
	}
	return newHostObject(ex.vm, fields)
}

// newHostObject builds the object the prelude receives.
func newHostObject(vm *goja.Runtime, fields map[string]any) (*goja.Object, error) {
	o := vm.NewObject()
	for k, v := range fields {
		if err := o.Set(k, v); err != nil {
			return nil, fmt.Errorf("building the host object: %w", err)
		}
	}
	return o, nil
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// call starts host function i with the JSON array args.
func (ex *execution) call(i int, args string) goja.Value {
	if i < 0 || i >= len(ex.cfg.Funcs) {
		ex.abort(fmt.Errorf("sandbox: no host function %d", i))
		return goja.Undefined()
	}
	f := ex.cfg.Funcs[i]
	if f.Counted {
		if ex.calls >= ex.cfg.Limits.MaxCalls {
			ex.abort(fmt.Errorf("%w (limit %d)", ErrCallLimit, ex.cfg.Limits.MaxCalls))
			return goja.Undefined()
		}
		ex.calls++
	}
	return ex.goAsync(f.Path, func(ctx context.Context) string {
		select {
		case ex.callSlots <- struct{}{}:
			defer func() { <-ex.callSlots }()
		case <-ctx.Done():
			return envelope(nil, ctx.Err())
		}
		out, err := f.Call(ctx, json.RawMessage(args))
		return envelope(out, err)
	}, nil)
}

// timer resolves after ms milliseconds, or early if cancelTimer(id) is
// called, so a cleared setTimeout stops counting as in flight. id 0 (sleep)
// can't be cancelled.
func (ex *execution) timer(ms float64, id int) goja.Value {
	d := time.Duration(math.Min(ms, float64(24*time.Hour/time.Millisecond)) * float64(time.Millisecond))
	stop := make(chan struct{})
	if id != 0 {
		if ex.timers == nil {
			ex.timers = map[int]chan struct{}{}
		}
		ex.timers[id] = stop
	}
	return ex.goAsync("timer", func(ctx context.Context) string {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-t.C:
		case <-stop:
		case <-ctx.Done():
		}
		return ""
	}, func() { delete(ex.timers, id) })
}

// cancelTimer ends timer id early. Its promise still resolves, and the
// prelude ignores it.
func (ex *execution) cancelTimer(id int) {
	if stop, ok := ex.timers[id]; ok {
		close(stop)
		delete(ex.timers, id)
	}
}

// goAsync runs work on a goroutine and returns a promise of its result,
// which the event loop in run settles on the VM's goroutine, after calling
// settled (if not nil) there. A panic in work ends the Run with an error.
func (ex *execution) goAsync(name string, work func(context.Context) string, settled func()) goja.Value {
	p, resolve, _ := ex.vm.NewPromise()
	ex.inflight++
	ex.wg.Add(1)
	go func() {
		defer ex.wg.Done()
		var s string
		var perr error
		func() {
			defer func() {
				if r := recover(); r != nil {
					perr = fmt.Errorf("sandbox: host function %s panicked: %v", name, r)
				}
			}()
			s = work(ex.ctx)
		}()
		job := func() error {
			ex.inflight--
			if settled != nil {
				settled()
			}
			if perr != nil {
				ex.abort(perr)
				return nil
			}
			return resolve(s)
		}
		select {
		case ex.jobs <- job:
		case <-ex.ctx.Done():
		}
	}()
	return ex.vm.ToValue(p)
}

// abort ends the Run with err, which the script can't catch.
func (ex *execution) abort(err error) {
	if ex.fatal == nil {
		ex.fatal = err
	}
	ex.vm.Interrupt(err)
}

// runError turns an error from goja into the Run's error.
func (ex *execution) runError(err error) error {
	if ex.fatal != nil {
		return ex.fatal
	}
	var ie *goja.InterruptedError
	if errors.As(err, &ie) {
		if e, ok := ie.Value().(error); ok {
			return e
		}
		return ErrTimeout
	}
	var so *goja.StackOverflowError
	if errors.As(err, &so) {
		return &ScriptError{Name: "RangeError", Message: "Maximum call stack size exceeded"}
	}
	var exc *goja.Exception
	if errors.As(err, &exc) {
		se := &ScriptError{Name: "Error", Message: exc.Error()}
		if obj, ok := exc.Value().(*goja.Object); ok {
			if n := obj.Get("name"); n != nil {
				se.Name = n.String()
			}
			if m := obj.Get("message"); m != nil {
				se.Message = m.String()
			}
		}
		se.Frames = userFrames(exc.String())
		return se
	}
	return err
}

// envelope encodes a host call's outcome for the prelude's unwrap.
func envelope(out json.RawMessage, err error) string {
	if err == nil {
		if len(out) == 0 {
			out = json.RawMessage("null")
		}
		return `{"v":` + string(out) + "}"
	}
	e := map[string]any{"class": "Error", "message": err.Error()}
	var he *HostError
	if errors.As(err, &he) {
		e["class"], e["message"], e["props"] = he.Class, he.Message, he.Props
	}
	b, merr := json.Marshal(map[string]any{"e": e})
	if merr != nil {
		b, _ = json.Marshal(map[string]any{"e": map[string]any{"class": "Error", "message": err.Error()}})
	}
	return string(b)
}

// scriptErrorFrom builds the ScriptError for an uncaught exception that the
// prelude reported as {name, message, stack}.
func scriptErrorFrom(payload string) error {
	var info struct{ Name, Message, Stack string }
	if err := json.Unmarshal([]byte(payload), &info); err != nil {
		return fmt.Errorf("sandbox: reading the script's error: %w", err)
	}
	return &ScriptError{Name: info.Name, Message: info.Message, Frames: userFrames(info.Stack)}
}

// frameRE matches goja's "at fn (file:line:col(pc))" and "at file:line:col(pc)".
var frameRE = regexp.MustCompile(`^\s*at (?:(.*?) \()?([^\s()]+):(\d+):(\d+)`)

// userFrames keeps the frames in the user's code, with lines relative to
// the code as written. goja has already applied the source map.
func userFrames(stack string) []Frame {
	var out []Frame
	for _, ln := range strings.Split(stack, "\n") {
		m := frameRE.FindStringSubmatch(ln)
		if m == nil || m[2] != sourceName {
			continue
		}
		line, _ := strconv.Atoi(m[3])
		col, _ := strconv.Atoi(m[4])
		fn := m[1]
		if fn == "__main" {
			fn = ""
		}
		out = append(out, Frame{Func: fn, Line: line - wrapperRows, Col: col})
		if len(out) == maxFrames {
			break
		}
	}
	return out
}
