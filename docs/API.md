# API conventions

## Implemented process probe

The [OpenAPI document](../backend/openapi.json) owns the exact contract. `GET /healthz` returns HTTP 200 with `Content-Type: application/json` and the single object `{"status":"ok"}`. The response is marked `no-store`. It shows that this process can serve requests. It makes no claim about dependency readiness. The Go router handles HEAD for GET, rejects POST with 405 and returns 404 for unknown routes.

The probe is public on the local listener. It exposes no configuration, version or host details. See [D005](DECISIONS.md) for compatibility and [README](../README.md) for startup.

## Implemented workspace API

These paths require a migrated database. Use JSON bodies of up to 4096 bytes. Responses are marked no-store. Send the bearer token only to the trusted API in the Authorization header. Application errors use problem JSON with a stable code and request ID. [OpenAPI](../backend/openapi.json) defines response schemas.

| Method and path | Behavior |
| --- | --- |
| POST /api/v1/sessions | Exchange a JSON key field for a session token. Invalid keys return 401. |
| DELETE /api/v1/sessions/current | Revoke the bearer token. Repeated deletion returns 204 for a well-formed token. |
| GET /api/v1/workspaces | List accessible workspace IDs, owners and roles, owned workspace first. |
| GET or POST /api/v1/workspaces/{workspace}/projects | List projects or create with a name. Creation returns 201 with Location and ETag. |
| GET, PATCH or DELETE /api/v1/workspaces/{workspace}/projects/{id} | Inspect, rename with a name, or permanently delete the scoped record. |

Project names are trimmed and limited to 100 characters without controls. Invalid names return 422 and duplicate names return 409. Lists currently return all scoped metadata for small local deployments. Inaccessible workspaces and absent projects return 404. Reader mutations return 403. Invalid or expired sessions return 401.

Send the current revision as a quoted decimal If-Match value for PATCH and DELETE. Missing, malformed and stale conditions return 428, 400 and 412 respectively. On conflict retrieve the latest project and review the local draft. Never retry automatically with a new revision.

## CSV import and exploration

The [contract](../backend/openapi.json) uses the base path `/api/v1/workspaces/{workspace}/projects/{id}/datasets`. All calls require a session. Keep bearer tokens, filenames, filters, upload headers and responses out of logs.

| Request relative to the base | Behavior |
| --- | --- |
| GET base | Authorized version metadata, ordered by dataset name then newest version first. Includes source filename, timestamp, dimensions, parsing settings and SHA-256. |
| POST /inspect | Send raw `text/csv` bytes with X-Import-Options set to percent-encoded JSON. Returns dimensions, detected dialect, typed columns, SHA-256 and up to five sample rows. Saves nothing. |
| POST base | Send the same bytes with an Idempotency-Key UUID and the completed options. A new dataset name creates v1. Supplying an existing dataset UUID and its name appends a version. A successful submission or identical replay returns 201. |
| POST /{dataset}/versions/{version}/preview | Send JSON with limit (1–50), zero-based offset, optional zero-based sort column, desc boolean and search text. Returns columns, rows with one-based source record numbers and the total after filtering. |

An inspection options example before percent encoding is `{"dialect":"auto","literalNull":false}`. Allowed dialects are auto, comma, tab and semicolon. Detection chooses the widest parsed header on the first physical line, preferring comma on ties. Override ambiguous results before confirmation. To publish, use the detected dialect, add name, filename ending in .csv, checksum from inspection, optional dataset for replacement and optional text array of zero-based column indexes to force to text. The decoded options limit is 4096 bytes. A retry must keep the same key, bytes and options. An incompatible replay conflicts with 409.

### CSV limits and semantics

- Accept up to 4 MiB of UTF-8, optional BOM, LF or CRLF, one non-empty unique header, 1–50,000 records, at most 128 columns and 400,000 data cells. Headers are limited to 256 bytes per name and reject controls or names duplicated after trimming. A field may contain up to 16 KiB. A malformed record rejects the entire import. Where available, X-CSV-Line identifies the physical line for a 422. Oversize requests return 413 and capacity exhaustion returns 429.
- Double quotes delimit fields. Use doubled quotes for embedded quotes. Quoted delimiters and multiline fields are allowed. Empty physical lines outside records are skipped. Preview normalizes CRLF to LF while the original byte sequence stays intact.
- Only the exact decoded value `\N` maps to JSON null by default, including when quoted. With literalNull enabled it stays text. Quoted and unquoted empty fields are empty strings. Literal NULL and spaces stay text.
- Inference considers all nonempty, non-null values. Lowercase true/false, valid YYYY-MM-DD dates, signed base-ten integers and decimals without plus signs, exponents or padded whole parts are recognized. Numeric recognition stops at 64 characters. Mixed integers and decimals widen to decimal. Incompatible or unobserved values default to text. Row values are always strings or null.
- Search is a case-insensitive substring across non-null fields. Sort uses exact numeric comparison or lexical order. Empty strings sort before nonempty values ascending. Nulls are always last. Equal values keep source order. Fixed versions and source ordinals make offset paging deterministic. Change the offset back to zero when changing sort or filter.

## Cleaning

Under the dataset base, append /{dataset}/versions/{version} and the paths below. Send application/json plans up to 64 KiB. The [OpenAPI contract](../backend/openapi.json) describes fields. A plan can trim a mixed amount column, reject invalid numbers and keep the first order per ID.

~~~json
{"engine":"clean-v1","steps":[
  {"op":"trim","column":"amount"},
  {"op":"cast","column":"amount","target":"decimal","mode":"reject"},
  {"op":"deduplicate","columns":["order_id"]}
]}
~~~

- POST /review with empty steps returns up to twelve suggestions by decreasing affected count, breaking ties by column then rule. Examine all rows for outer whitespace in text, exact empty strings, mixed text where a strict majority of non-null values pass a decimal, date or boolean cast, and repeated typed rows. Repeats rank last on ties and identify the first matching row. A cast proposal replaces invalid values with null. Return a proposed step, number changed and first affected input record with before and after. No automatic changes. With steps, evaluate the first 100 input records in order and return per-step counts, final columns and up to five output rows. Review and ordinary previews share two slots. Readers can review.
- POST /transforms requires 1–16 steps and an Idempotency-Key UUID. Same authorization, status, retry, polling, cancellation and shared quotas as [profiles](#quality-profiles), with GET /transforms, GET and DELETE /transforms/{job}. Jobs are isolated by operation kind. Reuse with another plan, input or job kind returns 409. Malformed requests return 400. Invalid plans return 422 with X-Step for a one-based failing step where applicable. No field values in errors.
- On success output gives version, checksum, full counts and the number of repeated rows by exact stored values. For each step input = kept + removed + rejected. Invalid counts overlap kept for null replacement or rejected for rejected casts. No rejected row payload is retained separately. Derived catalog entries have dialect typed-v1, parent version and producer job ID. Resolve the job under the parent's transforms path. The plan stays pinned, even after newer imports. To replay, post that plan on the same input with a fresh key.

| op | Parameters and clean-v1 behavior |
| --- | --- |
| select | Nonempty columns list in output order, no repeated names. |
| rename | column and name. New names follow CSV header limits and uniqueness after trimming. |
| trim | Strip leading and trailing Unicode whitespace on a text column. |
| filter | column and mode. Use is_null, present or empty without value. eq, ne, lt, gt take a typed string value. contains is a case-sensitive text substring. Only is_null matches null. Empty precedes nonempty in ordered comparisons. |
| cast | column and target text, integer, decimal, boolean or date. Apply CSV scalar syntax exactly, allowing integer spellings in decimals. Preserve valid spellings and nulls. Empty fails non-text casts. mode reject drops invalid rows or null sets the cells to null. |
| missing | column and mode. drop removes null rows, fill replaces nulls with typed value, empty_to_null changes only empty strings. |
| deduplicate | Nonempty unique columns list. Keep first, matching null with null and distinguishing empty. Compare numbers as exact rationals and other values by exact string. |
| derive | Text column, unique name and mode upper, lower or length. Append text or an integer Unicode code point count. Propagate null. |

Literals are at most 1,024 bytes, with no NUL. See [D011](DECISIONS.md) for versioning and order. Intermediate steps retain CSV shape and field limits with zero rows allowed and at most 4 MiB of decoded cell data. The final JSON snapshot including schema must also fit 4 MiB. A resource failure publishes nothing.

## Pipelines

Use `/api/v1/workspaces/{workspace}/projects/{id}/pipelines` as the base. GET lists revision summaries newest first. POST creates a pipeline. POST to `/{pipeline}/revisions` appends a revision with the quoted latest number in If-Match. Missing, malformed and stale headers yield 428, 400 and 412. On conflict keep the draft and review current history or save separately. Send the following shape as JSON up to 64 KiB. Replace the sample UUID with a scoped dataset that has a text column named id.

~~~json
{"name":"Normalize","example":{"dataset":"aaaaaaaa-aaaa-4aaa-aaaa-aaaaaaaaaaaa","version":1},
 "graph":{"engine":"clean-v1","slot":"Orders","nodes":[
   {"id":"a","kind":"input","x":0,"y":0},
   {"id":"b","kind":"transform","step":{"op":"trim","column":"id"},"x":250,"y":0},
   {"id":"c","kind":"output","x":500,"y":0}],
   "edges":[{"source":"a","target":"b","from":"out","to":"in"},
            {"source":"b","target":"c","from":"out","to":"in"}]}}
~~~

Pipeline and slot names are 1–100 characters without control characters or outer whitespace. Node IDs are unique ASCII letters, digits, underscores or hyphens up to 64 characters. Coordinates default to zero and stay within ±10000. Require one connected acyclic path through all nodes, table out to table in, and 1–16 [cleaning](#cleaning) steps. Invalid graphs, ports, engines, steps and bindings return 422 before dispatch. X-Step identifies the one-based operation where available.

Save returns 201 and Location. GET `/{pipeline}/revisions/{revision}` retrieves the graph, example, ordered schema and run summaries. POST to its `/runs` with up to 4096 bytes of JSON such as `{"slot":"Orders","dataset":"aaaaaaaa-aaaa-4aaa-aaaa-aaaaaaaaaaaa","version":2}`. Supply the exact name and a pinned version matching every ordered name and type. Expect 202 and the ordinary transform job Location for GET and DELETE. Each pipeline job includes its pipeline UUID and revision under pipeline. Attempt nodeIndex counts from zero at input through the operations to output. Earlier nodes completed, later nodes wait or are skipped on failure. A queued retry starts afresh. Only a succeeded job publishes.

All writes require editor access (403 for readers). Inaccessible objects return 404. All POSTs require an Idempotency-Key UUID. Repeat the identical request and key after a lost response to recover the same identity. Changed valid payloads conflict with 409. Revision keys are separate from shared job keys. Retain both until project deletion. Follow the output producer through its parent transform job to the revision, named input, exact dataset version and parameters. See [OpenAPI](../backend/openapi.json).

### Two-input pipelines

Use the same pipeline and revision routes. A save request with `graph.engine: "multi-v1"` includes the original `example` and a second `secondary: {dataset, version}` example. The graph adds `secondarySlot` and has exactly one node each of kind `input`, `secondary`, `combine` and `output`. A combination node accepts `in` (left) and `right` and publishes `out`. Unary transforms use their existing ports. A transformation may precede the combination on either input or follow it. Each port connects once, all nodes contribute to the one output, and there are at most 16 operation nodes including the combination.

Run with `{dataset, version, slot, secondary: {dataset, version, slot}}`. Both UUID/version pairs must be in the current project and match the ordered schema of their corresponding examples. Roles are named independently of wiring. The same immutable version may be used in both roles. Readers can inspect both pins but cannot submit or cancel. Missing or incorrect names and incompatible schemas fail with 422 and no job or outbox row. Hidden inputs fail with 404. Retry with the same UUID and both original pins. A changed pin on an existing request key fails with 409.

| Combination | Configuration and ordered output |
| --- | --- |
| `join` | Set `mode` to `inner` or `left` and `duplicates` to `reject` or `allow`. Supply one or more ordered key `pairs: [{left, right}]`. The result contains every left column followed by every right column prefixed with `right.`. Walk left rows in source order, then matching right rows in source order. An unmatched left row has null right fields in left mode. |
| `union` | Supply one pair for each column on both sides. Use each column once with identical paired types. The pair order sets the output schema using left names. Project both inputs and retain all rows and duplicates, left before right. |
| `compare` | Supply one or more ordered key pairs. Other columns must match by exact name and type, with independent column order. The output has `change`, the left key names, then `before.<column>` and `after.<column>` for each non-key field in left schema order. Walk the baseline in source order, then append added rows in right source order. An absent side is null. The job's `output.diff` reports added, removed, changed and unchanged counts at the comparison node. Downstream transforms may change the published rows. |

Paired columns must have identical types. No column can appear twice on one side. Output names must be unique. Keys use exact typed tuple equality. For example, decimal 1.00 equals 1.0, padded text IDs retain zeros and text comparisons are case-sensitive. Both null and empty key components cause `missing_key`. With repeated keys, compare and the reject join fail with `duplicate_key`. The allow join produces the Cartesian product within each matching key. For comparison payloads, null and empty differ and numeric values compare by exact value. Source representations are retained in the output.

Combination output ceilings are 50,000 rows, 400,000 cells, 128 columns and 4 MiB encoded. A join checks its exact row and cell expansion before materializing it. `cardinality_limit`, `missing_key` and `duplicate_key` are terminal outcomes on the attempt. Byte exhaustion reports `resource_limit`. Failed jobs expose no result or derived version.

A successful run appends to the primary binding's dataset, including a reproducible typed checksum. The existing `parent` and `producer` fields identify the primary version and run. A new `secondary: {dataset, version}` property identifies the second parent in catalog versions, revision examples and run projections. Poll or cancel a specific multi-input run using its returned `/transforms/{job}` location on the primary version. The latest direct cleaning result remains separate from multi-input runs.

## Quality profiles

Append `/{dataset}/versions/{version}/profiles` to the dataset base above. Use a positive version and lowercase UUIDs. All routes reauthorize the exact workspace, project and version. Readers can inspect. Owners and editors can submit and cancel. See [OpenAPI](../backend/openapi.json).

| Request | Response |
| --- | --- |
| POST with no body and a new Idempotency-Key UUID | 202 with the job and Location. Retry a lost response with the same key. |
| GET collection | 200 with the newest job for this version, or 204 if none. |
| GET /{job} | 200 with current state, attempt history and successful result. Poll this URL while queued or running. |
| DELETE /{job} | 200 with the observed terminal job. Repeats are safe. A completed job remains available. |

The request identity covers principal, workspace, project and the profile operation. Retain keys until project deletion. Reusing one for another dataset or version returns 409. Missing or malformed keys return 422. A POST body returns 400. Outstanding requests are capped at eight per principal per workspace and sixteen per workspace (429). Replays do not spend a slot. Authentication, reader and hidden resource failures return 401, 403 and 404 respectively.

Jobs progress from queued to running and then succeeded, failed or canceled. Expired leases and transient interruptions requeue with bounded backoff for at most three attempts. A deliberate rerun creates a fresh job. Each attempt has a number, timestamps and safe outcome. Integrity, revoked access, timeout and exhausted analytical budgets fail closed. A running progress value of zero means no recent measurement. Other percentages mark stages (read, engine, columns). Only a committed result reaches 100. Cancellation immediately fences publication. The worker checks every second.

### full-v1 statistics

Profiles cover all source rows, independent of the displayed page or search. Method is full. Rows and counts are exact. Distinct counts use decoded strings and exclude nulls. Empty strings participate. Repeated values count copies after the first non-null occurrence. Duplicate rows compare the entire tuple including null positions and count copies after the first. Whitespace counts values changed by trimming. Maximum length counts Unicode code points.

A strict majority of non-null, nonempty values matching the CSV number, date or boolean rules establishes a diagnostic expectation independent of the saved type. Other present values violate it. Without a majority the expectation is empty. For majority numbers, use only valid values for the range. Min, max, median and nearest-rank quartiles are exact decimal strings. Mean rounds to six places, halves away from zero. At four or more valid numbers flag values strictly outside Q1 − 1.5 × IQR through Q3 + 1.5 × IQR, where IQR is Q3 − Q1. Counts can overlap across rules.

## Proposed product API

All resource, error and client conventions below apply to future product endpoints. Extend OpenAPI with their types, errors and examples before generating clients.

## Resource semantics

- Use a major version prefix such as `/api/v1` for product resources. Keep process probes independent. Return JSON with lower camel case properties, opaque string IDs, UTC timestamps in RFC 3339 form and explicit units.
- Distinguish missing fields from explicit nulls. Serialize identifiers, precision-sensitive decimals and integers outside JavaScript's safe range losslessly. Define decimal scale and time zone semantics in schema metadata.
- Use collections for projects, datasets, versions, pipelines, revisions, runs and artifacts. Authorize every referenced object in the resolved scope, including cursors and input bindings. Avoid exposing internal paths and storage keys.
- Use cursor pagination with a documented cap, deterministic ordering and an ID tie-breaker. Bind opaque cursors to scope, version, sort and filter. Reject mismatches. Bound preview rows, columns, bytes and query duration independently.
- Use ETags and conditional writes for mutable definitions. A stale edit receives 412 and a refetch path. Immutable versions require a new revision or version to change content.

## Example lifecycle

| Candidate operation | Observable contract |
| --- | --- |
| POST /api/v1/projects/{projectId}/imports | Accept a bounded file stream and explicit parse options. Return a resource location for tracking validation. Reject excess bytes with 413. |
| GET /api/v1/versions/{versionId}/preview | Return typed column descriptors, bounded rows, sampling metadata and a next cursor when more data exists. |
| POST /api/v1/pipelines/{pipelineId}/revisions | Validate graph semantics, report node and field identifiers on failure, return 201 and the immutable revision location on success. |
| POST /api/v1/runs | Accept revision ID, input version bindings and parameters. Return 202 and a Location header for the committed run. |
| GET /api/v1/runs/{runId} | Return queued, running, canceling, canceled, succeeded or failed state, node outcomes and authorized output references. Include a polling hint for active work. |
| POST /api/v1/runs/{runId}/cancel | Request cooperative cancellation. Repeated calls are safe. Return the observed state if completion won the race. |
| GET /api/v1/artifacts/{artifactId}/content | Reauthorize on download, stream the selected object with safe disposition, type and integrity metadata. |

Require an `Idempotency-Key` for retryable submissions. Scope it to principal, workspace and operation. Hash normalized parameters and immutable input identities, including file digest for uploads. A replay returns the original resource identity after fresh authorization. Changed input with the same key returns 409. Document expiration before clients rely on retries. A deliberate rerun uses a fresh key.

## Errors and compatibility

Use `application/problem+json` with type, title, status, stable code and request ID. Validation errors can add field paths and node IDs. Exclude raw cell values, queries, traces and credentials. Clients should branch on codes. Use 400 for malformed syntax, 401 for missing identity, 403 for forbidden actions on visible resources, 404 for absent or concealed objects, 422 for semantic issues and 429 for throttling. Provide retry guidance for temporary failures.

Review additive changes against generated clients, including new enum values. For breaking changes, version the contract, document a migration path and test coexistence. Require contract examples for success, denial, invalid input and relevant replay cases. Follow [Security](SECURITY.md) and [Testing](TESTING.md).
