// api.paginate, added to the api namespace before the user's code runs.
// The binding replaces the placeholder below with the paginated operationIds.
(function () {
  "use strict";
  const paginated = __PAGINATED__;
  const fns = Object.create(null);
  for (const id of paginated) fns[id] = api[id];
  // reject is the host function at api.paginate, which this replaces. It
  // throws the ValidationError for invalid arguments, as a counted call.
  const reject = api.paginate;
  const done = { done: true, value: undefined };

  // paginate yields every item of op's results, fetching pages of
  // page_size (100 unless params sets one) from params.page (or 1) until
  // next is null. Each page is one call. opts.max stops after that many
  // items. Invalid arguments throw on the first next().
  api.paginate = function paginate(op, params, opts) {
    const max = opts == null ? undefined : opts.max;
    const valid = typeof op === "string" && op in fns &&
      (params == null || (typeof params === "object" && !Array.isArray(params))) &&
      (opts == null || (typeof opts === "object" && !Array.isArray(opts))) &&
      (max == null || (Number.isInteger(max) && max >= 0));
    const base = Object.assign({}, params);
    if (base.page_size == null) base.page_size = 100;
    if (base.page == null) base.page = 1;
    let items = [], i = 0, more = true, yielded = 0;

    const step = async () => {
      if (!valid) {
        more = false;
        await reject(op, params, opts);
        return done;
      }
      if (max != null && yielded >= max) return done;
      while (i >= items.length) {
        if (!more) return done;
        const res = await fns[op](Object.assign({}, base));
        base.page++;
        items = (res && res.results) || [];
        i = 0;
        more = res != null && res.next != null && items.length > 0;
      }
      yielded++;
      return { done: false, value: items[i++] };
    };
    // Calls to next run one after another, so overlapping ones can't fetch
    // the same page twice.
    let queue = Promise.resolve();
    return {
      [Symbol.asyncIterator]() { return this; },
      next() {
        const r = queue.then(step);
        queue = r.catch(() => {});
        return r;
      },
      async return(value) {
        more = false;
        items = [];
        return { done: true, value };
      },
    };
  };
})();
