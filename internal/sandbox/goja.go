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

type gojaRuntime struct {
	cfg   Config
	slots chan struct{}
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
		res.Hint = fmt.Sprintf("The result was cut to fit %d bytes. Filter or aggregate in code and return less.", l.ResultMaxBytes)
	}
	return res, nil
}

// execution is the state of one Run. Its fields are only touched on the
// Run's goroutine, except the channels and wg.
type execution struct {
	cfg       Config
	ctx       context.Context
	vm        *goja.Runtime
	jobs      chan func() error
	callSlots chan struct{}
	wg        sync.WaitGroup

	inflight int
	calls    int
	fatal    error
	logs     logBuffer

	done    bool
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
	runV, err := setupFn(goja.Undefined(), ex.hostObject())
	if err != nil {
		return "", fmt.Errorf("sandbox: running the prelude: %w", err)
	}
	runFn, ok := goja.AssertFunction(runV)
	if !ok {
		return "", errors.New("sandbox: the prelude returned no run function")
	}

	main, err := vm.RunProgram(prg)
	if err != nil {
		return "", ex.convert(err)
	}
	if _, ok := goja.AssertFunction(main); !ok {
		return "", &ScriptError{Name: "SyntaxError", Message: "the code must be the body of a function; it closes the wrapper early"}
	}
	if _, err := runFn(goja.Undefined(), main); err != nil {
		return "", ex.convert(err)
	}
	for !ex.done {
		if ex.fatal != nil {
			return "", ex.fatal
		}
		if ex.inflight == 0 {
			return "", ErrStalled
		}
		select {
		case job := <-ex.jobs:
			if err := job(); err != nil {
				return "", ex.convert(err)
			}
		case <-ex.ctx.Done():
			return "", ex.ctx.Err()
		}
	}
	if !ex.ok {
		return "", scriptErrorFrom(ex.payload)
	}
	return ex.payload, nil
}

func (ex *execution) hostObject() *goja.Object {
	vm := ex.vm
	o := vm.NewObject()
	paths := make([]string, len(ex.cfg.Funcs))
	for i, f := range ex.cfg.Funcs {
		paths[i] = f.Path
	}
	classes := ex.cfg.ErrorClasses
	if classes == nil {
		classes = []string{}
	}
	set := func(k string, v any) {
		if err := o.Set(k, v); err != nil {
			panic(err) // recovered by Run; setting on a fresh object can't fail
		}
	}
	set("funcs", paths)
	set("errorClasses", classes)
	set("log", func(level, msg string) { ex.logs.add(level, msg) })
	set("done", func(ok bool, payload string) { ex.done, ex.ok, ex.payload = true, ok, payload })
	set("call", ex.call)
	set("timer", ex.timer)
	return o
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
	return ex.start(f.Path, func(ctx context.Context) string {
		select {
		case ex.callSlots <- struct{}{}:
			defer func() { <-ex.callSlots }()
		case <-ctx.Done():
			return envelope(nil, ctx.Err())
		}
		out, err := f.Call(ctx, json.RawMessage(args))
		return envelope(out, err)
	})
}

// timer resolves after ms milliseconds, or never if the Run ends first.
func (ex *execution) timer(ms float64) goja.Value {
	d := time.Duration(math.Min(ms, float64(24*time.Hour/time.Millisecond)) * float64(time.Millisecond))
	return ex.start("timer", func(ctx context.Context) string {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-t.C:
		case <-ctx.Done():
		}
		return ""
	})
}

// start runs work on a goroutine and returns a promise of its result, which
// the event loop in run settles on the VM's goroutine. A panic in work ends
// the Run with an error.
func (ex *execution) start(name string, work func(context.Context) string) goja.Value {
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

// convert turns an error from goja into the Run's error.
func (ex *execution) convert(err error) error {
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
