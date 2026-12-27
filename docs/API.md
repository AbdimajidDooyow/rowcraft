# API conventions

## Implemented process probe

The [OpenAPI document](../backend/openapi.json) owns the exact contract. `GET /healthz` returns HTTP 200 with `Content-Type: application/json` and the single object `{"status":"ok"}`. The response is marked `no-store`. It shows that this process can serve requests. It makes no claim about dependency readiness. The Go router handles HEAD for GET, rejects POST with 405 and returns 404 for unknown routes.

The probe is public on the local listener. It exposes no configuration, version or host details. See [D005](DECISIONS.md) for compatibility and [README](../README.md) for startup.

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
