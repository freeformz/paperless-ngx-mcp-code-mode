package server

// Instructions are the server instructions every session loads. Keep them
// short (PRD 5.6); a gotcha of one operation belongs in its describe notes.
const Instructions = `Paperless-ngx's whole REST API, through code.

Workflow: search for operations, describe one to get its TypeScript signature, then execute JavaScript or TypeScript that calls api.<operationId>(params, body). params holds path and query parameters by their exact names; body is the request body.

In execute code:
- Return the value you want. Filter, join and aggregate in code rather than returning raw pages.
- Results are cut at a size limit: return the fields you need and excerpts of long text (a document's content), not whole records.
- Paginated lists return {count, next, previous, results}; iterate all with for await (const d of api.paginate("documents_list", params, {max})).
- Uploads and bulk document edits queue a task and return its task_id; check it with api.tasks_list({task_id}).

custom_field_query (documents_list) is a JSON string: [field id or name, op, value], ["AND" or "OR", [query, ...]] or ["NOT", query]. ops: exact, in, isnull, exists, icontains, istartswith, iendswith, gt, gte, lt, lte, range, contains. Date values may be relative, such as "today" or "1 month ago".`
