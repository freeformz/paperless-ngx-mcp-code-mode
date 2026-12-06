// The prelude runs in every fresh VM before the user's script. It evaluates
// to a function that takes the host object (Go functions and the lists of
// host functions and error classes) and returns run(main), which starts the
// user's __main and reports its outcome through host.done.
//
// Nothing here is reachable from the script except what it defines on
// globalThis: the host object stays in this closure.
(function (host) {
  "use strict";
  const hLog = host.log, hCall = host.call, hTimer = host.timer, hCancelTimer = host.cancelTimer, hDone = host.done;
  const hMissing = host.missing;

  const define = (name, value) =>
    Object.defineProperty(globalThis, name, { value, writable: true, configurable: true, enumerable: false });

  // plain turns a value into what JSON can hold: BigInt as a decimal
  // string, Map as an object, Set as an array, NaN and Infinity as null, a
  // cycle as "[Circular]", and an Error as its name, message and own fields.
  const plain = (v, ancestors) => {
    if (v !== null && typeof v === "object" && typeof v.toJSON === "function") v = v.toJSON();
    switch (typeof v) {
      case "bigint": return v.toString();
      case "number": return Number.isFinite(v) ? v : null;
      case "string": case "boolean": return v;
      case "undefined": case "function": case "symbol": return undefined;
    }
    if (v === null) return null;
    if (ancestors.includes(v)) return "[Circular]";
    ancestors.push(v);
    let out;
    if (Array.isArray(v) || v instanceof Set) {
      out = [];
      for (const x of v) { const p = plain(x, ancestors); out.push(p === undefined ? null : p); }
    } else {
      out = {};
      const entries = v instanceof Map ? [...v].map(([k, x]) => [String(k), x])
        : v instanceof Error ? [["name", v.name], ["message", v.message], ...Object.entries(v)]
        : Object.entries(v);
      for (const [k, x] of entries) {
        const p = plain(x, ancestors);
        if (p !== undefined) Object.defineProperty(out, k, { value: p, enumerable: true, writable: true, configurable: true });
      }
    }
    ancestors.pop();
    return out;
  };
  const ser = (v) => JSON.stringify(plain(v, [])) ?? "null";

  // fmt formats one console argument the way Node does: strings as they
  // are, everything else as JSON.
  const fmt = (v) => {
    if (typeof v === "string") return v;
    if (v === undefined) return "undefined";
    if (v instanceof Error) return v.name + ": " + v.message;
    try { return ser(v); } catch (e) { return String(v); }
  };

  const console = {};
  for (const level of ["log", "info", "debug", "warn", "error"]) {
    console[level] = (...args) => { hLog(level, args.map(fmt).join(" ")); };
  }
  define("console", Object.freeze(console));

  const classes = Object.create(null);
  for (const name of host.errorClasses) {
    const C = class extends Error {
      constructor(message, props) { super(message); if (props) Object.assign(this, props); }
    };
    Object.defineProperty(C.prototype, "name", { value: name, writable: true, configurable: true });
    Object.defineProperty(C, "name", { value: name });
    classes[name] = C;
    define(name, C);
  }

  // unwrap turns a host call's envelope into its value or throws its error,
  // with the stack of the call site: after an await, the stack would hold
  // only prelude frames.
  const unwrap = (s, site) => {
    const r = JSON.parse(s);
    if (!("e" in r)) return r.v;
    const C = classes[r.e.class];
    const err = C ? new C(r.e.message, r.e.props) : new Error(r.e.message);
    err.stack = err.name + ": " + err.message + "\n" + String(site.stack).split("\n").slice(1).join("\n");
    throw err;
  };

  // namespaces are the top-level objects install creates, such as api.
  const namespaces = [];
  const install = (path, f) => {
    const parts = path.split(".");
    let obj = globalThis;
    for (const p of parts.slice(0, -1)) {
      if (!Object.prototype.hasOwnProperty.call(obj, p)) {
        if (obj === globalThis) { define(p, {}); namespaces.push(p); } else obj[p] = {};
      }
      obj = obj[p];
    }
    const last = parts[parts.length - 1];
    if (obj === globalThis) define(last, f); else obj[last] = f;
  };
  host.funcs.forEach((path, i) => {
    install(path, async (...args) => {
      const site = new Error();
      return unwrap(await hCall(i, ser(args)), site);
    });
  });

  const checkMs = (name, ms) => {
    if (typeof ms !== "number" || !Number.isFinite(ms) || ms < 0) {
      throw new RangeError(name + ": ms must be a finite number of milliseconds, 0 or more, got " + fmt(ms));
    }
  };
  define("sleep", async (ms) => { checkMs("sleep", ms); await hTimer(ms, 0); });

  let nextTimer = 1;
  const pending = new Set();
  define("setTimeout", (fn, ms = 0, ...args) => {
    if (typeof fn !== "function") throw new TypeError("setTimeout: the callback must be a function");
    ms = Number(ms);
    if (!Number.isFinite(ms) || ms < 0) ms = 0;
    const id = nextTimer++;
    pending.add(id);
    hTimer(ms, id).then(() => {
      if (!pending.delete(id)) return; // cleared
      try { fn(...args); } catch (e) { hLog("error", "Uncaught exception in a setTimeout callback: " + fmt(e)); }
    });
    return id;
  });
  define("clearTimeout", (id) => { if (pending.delete(id)) hCancelTimer(id); });

  const clone = (v, seen) => {
    if (typeof v === "function" || typeof v === "symbol") {
      throw new TypeError("structuredClone: a " + typeof v + " can't be cloned");
    }
    if (v === null || typeof v !== "object") return v;
    if (seen.has(v)) return seen.get(v);
    let out;
    if (v instanceof Date) { out = new Date(v.getTime()); seen.set(v, out); return out; }
    if (v instanceof Map) {
      out = new Map(); seen.set(v, out);
      for (const [k, x] of v) out.set(clone(k, seen), clone(x, seen));
      return out;
    }
    if (v instanceof Set) {
      out = new Set(); seen.set(v, out);
      for (const x of v) out.add(clone(x, seen));
      return out;
    }
    out = Array.isArray(v) ? [] : {};
    seen.set(v, out);
    for (const k of Object.keys(v)) out[k] = clone(v[k], seen);
    return out;
  };
  define("structuredClone", (v) => clone(v, new Map()));

  // goja's Number.prototype.toLocaleString throws for a locale argument.
  // This formats like en-US: grouped integer digits and up to 3 fraction
  // digits, honouring minimumFractionDigits, maximumFractionDigits and
  // useGrouping.
  Object.defineProperty(Number.prototype, "toLocaleString", {
    value: function (locales, options) {
      const n = Number(this);
      if (Number.isNaN(n)) return "NaN";
      if (!Number.isFinite(n)) return n > 0 ? "∞" : "-∞";
      const o = options || {};
      const minF = Math.min(20, Math.max(0, o.minimumFractionDigits ?? 0));
      const maxF = Math.min(20, Math.max(minF, o.maximumFractionDigits ?? Math.max(minF, 3)));
      let [int, frac = ""] = Math.abs(n).toFixed(maxF).split(".");
      frac = frac.replace(/0+$/, "");
      while (frac.length < minF) frac += "0";
      if (o.useGrouping !== false) int = int.replace(/\B(?=(\d{3})+(?!\d))/g, ",");
      return (n < 0 ? "-" : "") + int + (frac ? "." + frac : "");
    },
    writable: true, configurable: true,
  });

  const errInfo = (e) => JSON.stringify(e instanceof Error
    ? { name: e.name, message: e.message, stack: String(e.stack ?? "") }
    : { name: "Uncaught", message: fmt(e), stack: "" });

  // seal freezes each namespace once the host script has added to it, and,
  // with host.missing, puts it behind a Proxy that throws a TypeError for a
  // member it lacks. then is let through so that awaiting a namespace works,
  // and toJSON so that serializing one does.
  const passThrough = new Set(["then", "toJSON"]);
  const seal = () => {
    for (const name of namespaces) {
      const ns = Object.freeze(globalThis[name]);
      if (!hMissing) continue;
      define(name, new Proxy(ns, {
        get(t, k, r) {
          if (typeof k === "string" && !(k in t) && !passThrough.has(k)) throw new TypeError(hMissing(name + "." + k));
          return Reflect.get(t, k, r);
        },
      }));
    }
  };

  return (main) => {
    seal();
    main().then(
      (v) => {
        let s;
        try { s = ser(v); } catch (e) { hDone(false, errInfo(e)); return; }
        hDone(true, s);
      },
      (e) => { hDone(false, errInfo(e)); },
    );
  };
})
