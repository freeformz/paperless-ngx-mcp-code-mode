package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// limits are the defaults tests start from.
var limits = Limits{Timeout: 5 * time.Second, MaxCalls: 200, ResultMaxBytes: 24 << 10, LogMaxBytes: 8 << 10}

func newRuntime(t *testing.T, cfg Config) Runtime {
	t.Helper()
	if cfg.Limits == (Limits{}) {
		cfg.Limits = limits
	}
	rt, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return rt
}

func run(t *testing.T, cfg Config, code string) (*Result, error) {
	t.Helper()
	return newRuntime(t, cfg).Run(context.Background(), code)
}

func mustRun(t *testing.T, cfg Config, code string) *Result {
	t.Helper()
	res, err := run(t, cfg, code)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	return res
}

func wantResult(t *testing.T, res *Result, want string) {
	t.Helper()
	if got := string(res.Result); got != want {
		t.Errorf("Result = %s, want %s", got, want)
	}
}

// echo is a counted host function that returns its arguments.
func echo(path string) HostFunc {
	return HostFunc{Path: path, Counted: true, Call: func(_ context.Context, args json.RawMessage) (json.RawMessage, error) {
		return args, nil
	}}
}

func TestRunReturnsTheScriptsValueAsJSON(t *testing.T) {
	res := mustRun(t, Config{}, `
interface Doc { id: number; title: string }
const docs: Doc[] = [{ id: 1, title: "a" }, { id: 2, title: "b" }];
await null;
return docs.map((d) => d.id as number);
`)
	wantResult(t, res, "[1,2]")
}

func TestRunSerializesValuesJSONCantHold(t *testing.T) {
	cases := map[string]string{
		"undefined":                           "null",
		"":                                    "null",
		"123n":                                `"123"`,
		"2n ** 70n":                           `"1180591620717411303424"`,
		"new Map([['a', 1], [2, 'b']])":       `{"2":"b","a":1}`,
		"new Set([1, 2, 2])":                  "[1,2]",
		"new Date(0)":                         `"1970-01-01T00:00:00.000Z"`,
		"[NaN, Infinity, undefined, () => 1]": "[null,null,null,null]",
		"{ a: undefined, b: 1 }":              `{"b":1}`,
		"(() => { const o: any = { n: 1 }; o.self = o; return o })()": `{"n":1,"self":"[Circular]"}`,
		"(() => { const x = [1]; return [x, x] })()":                  "[[1],[1]]",
		"new TypeError('bad')":                                        `{"name":"TypeError","message":"bad"}`,
	}
	for expr, want := range cases {
		t.Run(expr, func(t *testing.T) {
			wantResult(t, mustRun(t, Config{}, "return "+expr), want)
		})
	}
}

func TestRunHostFunctions(t *testing.T) {
	var gotArgs json.RawMessage
	cfg := Config{
		ErrorClasses: []string{"ApiError"},
		Funcs: []HostFunc{
			{Path: "api.get", Counted: true, Call: func(_ context.Context, args json.RawMessage) (json.RawMessage, error) {
				gotArgs = args
				return json.RawMessage(`{"id":7}`), nil
			}},
			{Path: "api.missing", Counted: true, Call: func(context.Context, json.RawMessage) (json.RawMessage, error) {
				return nil, &HostError{Class: "ApiError", Message: "not found", Props: map[string]any{"status": 404}}
			}},
			{Path: "api.broken", Counted: true, Call: func(context.Context, json.RawMessage) (json.RawMessage, error) {
				return nil, errors.New("connection refused")
			}},
		},
	}
	res := mustRun(t, cfg, `
const doc = await api.get({ id: 7, tags: [1, 2] }, undefined);
const out: any[] = [doc.id];
try { await api.missing({}); } catch (e) {
  out.push(e instanceof ApiError, e instanceof Error, e.name, e.message, e.status);
}
await api.broken().catch((e) => out.push(e.constructor === Error, e.message));
return out;
`)
	wantResult(t, res, `[7,true,true,"ApiError","not found",404,true,"connection refused"]`)
	if string(gotArgs) != `[{"id":7,"tags":[1,2]},null]` {
		t.Errorf("host function got args %s", gotArgs)
	}
	if res.Calls != 3 {
		t.Errorf("Calls = %d, want 3", res.Calls)
	}
}

func TestRunHostCallsRunConcurrentlyUpToTheCap(t *testing.T) {
	var cur, peak atomic.Int32
	slow := HostFunc{Path: "slow", Counted: true, Call: func(ctx context.Context, _ json.RawMessage) (json.RawMessage, error) {
		n := cur.Add(1)
		defer cur.Add(-1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
		return json.RawMessage("1"), nil
	}}
	start := time.Now()
	res := mustRun(t, Config{Funcs: []HostFunc{slow}}, `
const xs = await Promise.all(Array.from({ length: 8 }, () => slow()));
return xs.length;
`)
	elapsed := time.Since(start)
	wantResult(t, res, "8")
	if got := peak.Load(); got != MaxInflightCalls {
		t.Errorf("peak concurrent host calls = %d, want %d", got, MaxInflightCalls)
	}
	// Two waves of 100ms: well under eight calls in a row.
	if elapsed > 600*time.Millisecond {
		t.Errorf("8 calls of 100ms took %s; they didn't run concurrently", elapsed)
	}
}

func TestRunCallLimitCantBeCaught(t *testing.T) {
	cfg := Config{
		Limits: Limits{Timeout: 5 * time.Second, MaxCalls: 3, ResultMaxBytes: 1 << 10, LogMaxBytes: 1 << 10},
		Funcs: []HostFunc{echo("api.x"), {Path: "free", Call: func(context.Context, json.RawMessage) (json.RawMessage, error) {
			return nil, nil
		}}},
	}
	res, err := run(t, cfg, `
for (let i = 0; i < 5; i++) await free();
try {
  for (let i = 0; i < 5; i++) { try { await api.x(i); } catch (e) {} }
} finally {
  return "escaped";
}
`)
	if !errors.Is(err, ErrCallLimit) {
		t.Fatalf("Run() error = %v, want ErrCallLimit", err)
	}
	if res.Calls != 3 {
		t.Errorf("Calls = %d, want 3 (uncounted calls excluded)", res.Calls)
	}
}

func TestRunDeadline(t *testing.T) {
	canceled := make(chan bool, 10)
	cfg := Config{
		Limits: Limits{Timeout: 300 * time.Millisecond, MaxCalls: 10, ResultMaxBytes: 1 << 10, LogMaxBytes: 1 << 10},
		Funcs: []HostFunc{{Path: "hang", Counted: true, Call: func(ctx context.Context, _ json.RawMessage) (json.RawMessage, error) {
			select {
			case <-ctx.Done():
				canceled <- true
				return nil, ctx.Err()
			case <-time.After(10 * time.Second):
				canceled <- false
				return nil, nil
			}
		}}},
	}
	cases := map[string]string{
		"tight loop":          "while (true) {}",
		"loop with try":       "for (;;) { try { while (true) {} } catch (e) {} finally { continue } }",
		"loop after await":    "await null; while (true) {}",
		"slow host call":      "await hang()",
		"sleep":               "await sleep(10_000)",
		"caught host timeout": "try { await hang() } catch (e) { return 'caught' }",
	}
	for name, code := range cases {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			_, err := run(t, cfg, code)
			if !errors.Is(err, ErrTimeout) {
				t.Fatalf("Run() error = %v, want ErrTimeout", err)
			}
			if d := time.Since(start); d > 2*time.Second {
				t.Errorf("Run() took %s to stop at a 300ms limit", d)
			}
		})
	}
	close(canceled)
	n := 0
	for ok := range canceled {
		n++
		if !ok {
			t.Error("a host call's context wasn't cancelled at the deadline")
		}
	}
	if n != 2 {
		t.Errorf("%d host calls returned, want 2", n)
	}
}

func TestRunParentCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(100 * time.Millisecond); cancel() }()
	_, err := newRuntime(t, Config{}).Run(ctx, "while (true) {}")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v, want context.Canceled", err)
	}
}

func TestRunStalledPromiseFailsAtOnce(t *testing.T) {
	start := time.Now()
	_, err := run(t, Config{}, "await new Promise(() => {})")
	if !errors.Is(err, ErrStalled) {
		t.Fatalf("Run() error = %v, want ErrStalled", err)
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("took %s", d)
	}
}

func TestRunClearedTimerDoesntKeepAStalledScriptAlive(t *testing.T) {
	start := time.Now()
	_, err := run(t, Config{}, "clearTimeout(setTimeout(() => {}, 60_000)); await new Promise(() => {})")
	if !errors.Is(err, ErrStalled) {
		t.Fatalf("Run() error = %v, want ErrStalled", err)
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("took %s", d)
	}
}

func TestRunConcurrentRunsAreCapped(t *testing.T) {
	var cur, peak atomic.Int32
	block := HostFunc{Path: "block", Call: func(context.Context, json.RawMessage) (json.RawMessage, error) {
		n := cur.Add(1)
		defer cur.Add(-1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
		return nil, nil
	}}
	rt := newRuntime(t, Config{Funcs: []HostFunc{block}})
	var wg sync.WaitGroup
	errs := make(chan error, MaxConcurrentRuns+2)
	for range MaxConcurrentRuns + 2 {
		wg.Go(func() {
			_, err := rt.Run(context.Background(), "await block()")
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("Run() error = %v", err)
		}
	}
	if got := peak.Load(); got != MaxConcurrentRuns {
		t.Errorf("peak concurrent runs = %d, want %d", got, MaxConcurrentRuns)
	}
}

func TestRunWaitingForASlotCountsAgainstTheDeadline(t *testing.T) {
	release := make(chan struct{})
	// block ignores its context, so each Run holding a slot keeps it until
	// release: a Run waits for its host calls to return.
	block := HostFunc{Path: "block", Call: func(context.Context, json.RawMessage) (json.RawMessage, error) {
		<-release
		return nil, nil
	}}
	cfg := Config{
		Limits: Limits{Timeout: 500 * time.Millisecond, MaxCalls: 10, ResultMaxBytes: 1 << 10, LogMaxBytes: 1 << 10},
		Funcs:  []HostFunc{block},
	}
	rt := newRuntime(t, cfg)
	var wg sync.WaitGroup
	for range MaxConcurrentRuns {
		wg.Go(func() { _, _ = rt.Run(context.Background(), "await block()") })
	}
	time.Sleep(200 * time.Millisecond) // let them take every slot
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := rt.Run(ctx, "return 1")
	close(release)
	wg.Wait()
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("Run() error = %v, want ErrTimeout while every slot was taken", err)
	}
}

func TestRunCapturesConsole(t *testing.T) {
	res := mustRun(t, Config{}, `
console.log("plain", 1, { a: [1] }, undefined, null);
console.info("info");
console.debug("debug");
console.warn("careful");
console.error(new RangeError("boom"));
return 0;
`)
	want := "plain 1 {\"a\":[1]} undefined null\ninfo\ndebug\n[warn] careful\n[error] RangeError: boom"
	if res.Logs != want {
		t.Errorf("Logs = %q, want %q", res.Logs, want)
	}
}

func TestRunCapsLogs(t *testing.T) {
	cfg := Config{Limits: Limits{Timeout: 5 * time.Second, MaxCalls: 10, ResultMaxBytes: 1 << 10, LogMaxBytes: 100}}
	res := mustRun(t, cfg, `for (let i = 0; i < 50; i++) console.log("line " + i); return 0`)
	want := "line 0\nline 1\nline 2\nline 3\nline 4\nline 5\nline 6\nline 7\nline 8\n… 41 more lines"
	if res.Logs != want {
		t.Errorf("Logs = %q, want %q", res.Logs, want)
	}
	if len(res.Logs) > 100 {
		t.Errorf("Logs are %d bytes, over the cap of 100", len(res.Logs))
	}

	res = mustRun(t, cfg, `console.log("é".repeat(200)); console.log("next"); return 0`)
	want = strings.Repeat("é", 32) + "…\n… 1 more lines"
	if res.Logs != want {
		t.Errorf("Logs = %q, want %q", res.Logs, want)
	}
}

func TestRunKeepsLogsAndCallsOnFailure(t *testing.T) {
	res, err := run(t, Config{Funcs: []HostFunc{echo("api.x")}}, `console.log("before"); await api.x(); throw new Error("after")`)
	if err == nil {
		t.Fatal("Run() error = nil")
	}
	if res.Logs != "before" || res.Calls != 1 {
		t.Errorf("Result = %+v, want the log line and 1 call", res)
	}
}

func TestRunTruncatesLargeResults(t *testing.T) {
	cfg := Config{Limits: Limits{Timeout: 5 * time.Second, MaxCalls: 10, ResultMaxBytes: 40, LogMaxBytes: 1 << 10}}
	res := mustRun(t, cfg, "return Array.from({ length: 20 }, (_, i) => i)")
	wantResult(t, res, `[0,1,2,3,4,5,6,{"…":"13 more items"}]`)
	if !res.Truncated || res.Hint == "" {
		t.Errorf("Truncated = %v, Hint = %q; want true and a hint", res.Truncated, res.Hint)
	}

	_, err := run(t, cfg, "return Object.fromEntries(Array.from({ length: 50 }, (_, i) => ['key' + i, i]))")
	if !errors.Is(err, ErrResultTooLarge) {
		t.Errorf("Run() error = %v, want ErrResultTooLarge", err)
	}
}

func scriptError(t *testing.T, err error) *ScriptError {
	t.Helper()
	var se *ScriptError
	if !errors.As(err, &se) {
		t.Fatalf("Run() error = %v (%T), want a *ScriptError", err, err)
	}
	return se
}

func TestRunErrorsPointAtTheUsersLines(t *testing.T) {
	_, err := run(t, Config{}, `type T = { a: number };
const f = (x: T): number => {
  return (x as any).missing.field;
};
const t: T = { a: 1 };
await null;
f(t);`)
	se := scriptError(t, err)
	if se.Name != "TypeError" {
		t.Errorf("Name = %q, want TypeError", se.Name)
	}
	if len(se.Frames) < 2 || se.Frames[0].Line != 3 || se.Frames[len(se.Frames)-1].Line != 7 {
		t.Errorf("Frames = %v, want line 3 first and line 7 last", se.Frames)
	}
}

func TestRunHostErrorsPointAtTheCallSite(t *testing.T) {
	cfg := Config{Funcs: []HostFunc{{Path: "api.fail", Counted: true, Call: func(context.Context, json.RawMessage) (json.RawMessage, error) {
		return nil, errors.New("nope")
	}}}}
	_, err := run(t, cfg, "const a = 1;\n\nawait api.fail();")
	se := scriptError(t, err)
	if se.Message != "nope" || len(se.Frames) == 0 || se.Frames[0].Line != 3 {
		t.Errorf("error = %v, want message nope at line 3", se)
	}
}

func TestRunSyntaxError(t *testing.T) {
	_, err := run(t, Config{}, "const a = 1;\nconst b = ;")
	se := scriptError(t, err)
	if se.Name != "SyntaxError" || len(se.Frames) != 1 || se.Frames[0].Line != 2 || se.Frames[0].Col != 11 || se.LineText != "const b = ;" {
		t.Errorf("error = %#v, want a SyntaxError at 2:11 with the line text", se)
	}
}

func TestRunUncaughtNonError(t *testing.T) {
	se := scriptError(t, func() error { _, err := run(t, Config{}, `throw { code: 1 }`); return err }())
	if se.Message != `{"code":1}` {
		t.Errorf("Message = %q", se.Message)
	}
}

func TestRunRunawayRecursion(t *testing.T) {
	_, err := run(t, Config{}, "const f = (n: number): number => f(n + 1) + 1; return f(0)")
	se := scriptError(t, err)
	if se.Name != "RangeError" {
		t.Errorf("error = %v, want a RangeError", se)
	}
}

func TestRunCatastrophicRegexIsCatchable(t *testing.T) {
	start := time.Now()
	res := mustRun(t, Config{}, `
try { return /^(a+)+$/.test("a".repeat(40) + "b") } catch (e) { return "caught" }
`)
	wantResult(t, res, `"caught"`)
	if d := time.Since(start); d > 4*time.Second {
		t.Errorf("took %s", d)
	}
}

func TestRunHostPanicIsAnError(t *testing.T) {
	cfg := Config{Funcs: []HostFunc{{Path: "boom", Call: func(context.Context, json.RawMessage) (json.RawMessage, error) {
		panic("kaboom")
	}}}}
	_, err := run(t, cfg, "try { await boom() } catch (e) { return 'caught' }")
	if err == nil || !strings.Contains(err.Error(), "kaboom") {
		t.Fatalf("Run() error = %v, want one naming the panic", err)
	}
}

func TestRunShims(t *testing.T) {
	cases := map[string]struct{ code, want string }{
		"setTimeout order": {`
const out: number[] = [];
setTimeout(() => out.push(2), 20);
const id = setTimeout(() => out.push(99), 10);
setTimeout((x: number) => out.push(x), 0, 1);
clearTimeout(id);
await sleep(50);
return out;`, "[1,2]"},
		"sleep rejects bad ms": {code: "try { await sleep(-1) } catch (e) { return e.name }", want: `"RangeError"`},
		"structuredClone": {`
const d = new Date(5);
const src: any = { d, m: new Map([["k", [1]]]), s: new Set([1]) };
src.self = src;
const c = structuredClone(src);
return [c !== src, c.self === c, c.d instanceof Date && c.d !== d && c.d.getTime() === 5, c.m.get("k")[0], c.s.has(1)];`,
			"[true,true,true,1,true]"},
		"toLocaleString": {`return [(1234.5).toLocaleString("en-US"), (1234567).toLocaleString(), (0.123456).toLocaleString(), (-9876.5).toLocaleString("en-US", { minimumFractionDigits: 2 })]`,
			`["1,234.5","1,234,567","0.123","-9,876.50"]`},
		"async generators": {`
async function* g() { yield 1; await null; yield 2; }
const out = [];
for await (const x of g()) out.push(x);
return out;`, "[1,2]"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) { wantResult(t, mustRun(t, Config{}, tc.code), tc.want) })
	}
}

// esbuild drops sourceMappingURL comments from the script today, and our
// loader ignores the path anyway; this guards the whole pipeline: a bogus
// map that was loaded would move the frames off script.ts.
func TestRunIgnoresSourceMapsTheScriptNames(t *testing.T) {
	bogus := filepath.Join(t.TempDir(), "evil.map")
	if err := os.WriteFile(bogus, []byte(`{"version":3,"sources":["x"],"mappings":"AAAA"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := run(t, Config{}, "\nthrow new Error('here')\n//# sourceMappingURL="+bogus)
	se := scriptError(t, err)
	if len(se.Frames) == 0 || se.Frames[0].Line != 2 {
		t.Errorf("Frames = %v, want line 2 from our own source map", se.Frames)
	}
}

func TestRunGlobalsGolden(t *testing.T) {
	cfg := Config{ErrorClasses: []string{"ApiError"}, Funcs: []HostFunc{echo("api.documents_list")}}
	res := mustRun(t, cfg, `
// Every global, then the own properties of each global object and of its
// prototype, so a new method on a built-in shows up too.
const names = new Set<string>();
for (let o: any = globalThis; o; o = Object.getPrototypeOf(o)) {
  for (const k of Object.getOwnPropertyNames(o)) names.add(k);
}
const out = new Set<string>(names);
for (const g of names) {
  let v: any;
  try { v = (globalThis as any)[g]; } catch { continue; }
  if (v === globalThis || v === null || (typeof v !== "object" && typeof v !== "function")) continue;
  for (const k of Object.getOwnPropertyNames(v)) out.add(g + "." + k);
  const p = v.prototype;
  if (p && typeof p === "object") for (const k of Object.getOwnPropertyNames(p)) out.add(g + ".prototype." + k);
}
return [...out].sort();
`)
	var names []string
	if err := json.Unmarshal(res.Result, &names); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(names, "\n") + "\n"
	path := filepath.Join("..", "..", "testdata", "golden", "sandbox-globals.txt")
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("the globals a script can reach changed; review them and rerun with -update.\ngot:\n%s", got)
	}
}

func TestNewRejectsBadConfig(t *testing.T) {
	f := func(path string) HostFunc { return echo(path) }
	cases := map[string]Config{
		"zero limits":      {},
		"bad path":         {Limits: limits, Funcs: []HostFunc{f("api.no-dash")}},
		"reserved global":  {Limits: limits, Funcs: []HostFunc{f("console.x")}},
		"duplicate":        {Limits: limits, Funcs: []HostFunc{f("a.b"), f("a.b")}},
		"path is a prefix": {Limits: limits, Funcs: []HostFunc{f("a"), f("a.b")}},
		"class clash":      {Limits: limits, ErrorClasses: []string{"api"}, Funcs: []HostFunc{f("api.x")}},
		"bad class":        {Limits: limits, ErrorClasses: []string{"Not Valid"}},
		"built-in class":   {Limits: limits, ErrorClasses: []string{"Error"}},
		"built-in global":  {Limits: limits, Funcs: []HostFunc{f("JSON.x")}},
		"prelude global":   {Limits: limits, Funcs: []HostFunc{f("sleep")}},
	}
	for name, cfg := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := New(cfg); err == nil {
				t.Error("New() error = nil")
			}
		})
	}
}


func TestRunScriptExtendsNamespacesBeforeTheUserCode(t *testing.T) {
	cfg := Config{
		Funcs:  []HostFunc{echo("api.get")},
		Script: `api.twice = async (x) => [await api.get(x), await api.get(x)];`,
	}
	res := mustRun(t, cfg, `return await api.twice(1);`)
	wantResult(t, res, "[[1],[1]]")
	if res.Calls != 2 {
		t.Errorf("Calls = %d, want 2", res.Calls)
	}
}

func TestRunScriptErrorFailsTheRun(t *testing.T) {
	if _, err := New(Config{Limits: limits, Script: "this is not javascript"}); err == nil {
		t.Fatal("New() accepted a Script that doesn't compile")
	}
	_, err := run(t, Config{Script: `throw new Error("boom")`}, "return 1")
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("Run() error = %v, want the script's error", err)
	}
}

func TestRunMissingNamespaceMember(t *testing.T) {
	var asked []string
	cfg := Config{
		Funcs: []HostFunc{echo("api.get")},
		Missing: func(path string) string {
			asked = append(asked, path)
			return path + " is not an operation; did you mean api.get?"
		},
	}
	res := mustRun(t, cfg, `
const out: any[] = [];
try { api.gte({}); } catch (e) { out.push(e instanceof TypeError, e.message); }
out.push(typeof (await api), JSON.stringify(api), "get" in api, Object.isFrozen(api), typeof api.toString);
return out;
`)
	wantResult(t, res, `[true,"api.gte is not an operation; did you mean api.get?","object","{}",true,true,"function"]`)
	if len(asked) != 1 || asked[0] != "api.gte" {
		t.Errorf("Missing was asked about %q, want only api.gte", asked)
	}
}

func TestRunWithoutMissingReadsUndefined(t *testing.T) {
	res := mustRun(t, Config{Funcs: []HostFunc{echo("api.get")}}, `return [typeof api.gte, Object.isFrozen(api)];`)
	wantResult(t, res, `["undefined",true]`)
}
