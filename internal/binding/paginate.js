// api.paginate, added to the api namespace before the user's code runs.
// The binding replaces the placeholder below with the paginated operationIds.
(function () {
  "use strict";
  const paginated = __PAGINATED__;
  const fns = Object.create(null);
  for (const id of paginated) fns[id] = api[id];
  const fail = (path, message) => {
    throw new ValidationError("paginate: " + path + " " + message, {
      operationId: "paginate",
      problems: [{ path, message }],
    });
  };

  // paginate yields every item of op's results, fetching pages of
  // page_size (100 unless params sets it) until next is null. Each page is
  // one call. opts.max stops after that many items.
  api.paginate = function paginate(op, params, opts) {
    if (typeof op !== "string" || !(op in fns)) {
      fail("operationId", "must be a paginated operation (" + paginated.join(", ") + "), got " + JSON.stringify(op));
    }
    if (params != null && (typeof params !== "object" || Array.isArray(params))) fail("params", "must be an object");
    const max = opts == null ? undefined : opts.max;
    if (max !== undefined && !(Number.isInteger(max) && max >= 0)) fail("opts.max", "must be an integer, 0 or more");
    const base = Object.assign({ page_size: 100 }, params);
    const fn = fns[op];
    let page = base.page ?? 1, items = [], i = 0, more = true, yielded = 0;
    return {
      [Symbol.asyncIterator]() { return this; },
      async next() {
        if (max !== undefined && yielded >= max) return { done: true, value: undefined };
        while (i >= items.length) {
          if (!more) return { done: true, value: undefined };
          const res = await fn(Object.assign({}, base, { page }));
          items = (res && res.results) || [];
          i = 0;
          page++;
          more = res != null && res.next != null && items.length > 0;
        }
        yielded++;
        return { done: false, value: items[i++] };
      },
      async return(value) {
        more = false;
        items = [];
        return { done: true, value };
      },
    };
  };
})();
