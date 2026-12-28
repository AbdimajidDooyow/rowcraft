# Architecture

[Decisions](DECISIONS.md) records approved direction. [Progress](PROGRESS.md) describes the actual tree.

The current Go entry point in [cmd/api](../backend/cmd/api/main.go) owns port validation, the loopback listener, HTTP timeouts and signal handling. It allows four seconds for a configured PostgreSQL connection before the three-second listen context. Without a database URL only the process probe is registered. On interrupt or SIGTERM it drains for up to four seconds before closing remaining connections.

The [HTTP adapter](../backend/internal/httpapi/routes.go) owns credentials in transit, JSON decoding, conditional headers, request budgets and error translation. The internal studio package owns [access](../backend/internal/studio/access.go) and [project operations](../backend/internal/studio/projects.go). It keeps the pgx pool private and puts authorization and project writes inside a single transaction. There is one persistence implementation. [cmd/admin](../backend/cmd/admin/main.go) provides the separate local operator boundary. No operator actions are registered over HTTP.

The [React client](../frontend/src/App.tsx) holds its token in memory. The Vite proxy forwards same-origin API requests to the local Go process. Changing workspaces remounts the project view to isolate drafts and pending responses.

The [dataset adapter](../backend/internal/httpapi/datasets.go) authorizes project access before consuming a bounded CSV body. It shares two slots across inspection, import and preview. [CSV inspection](../backend/internal/studio/csv.go) and [preview](../backend/internal/studio/preview.go) run synchronously. The [catalog](../backend/internal/studio/datasets.go) rechecks authorization for the transactional append. PostgreSQL owns the entire source in this phase. The browser displays the server's sample, schema and page, retaining the selected file for explicit retry. No worker or separate object service is involved.

The rest of this document describes the proposed target. Introduce packages and processes only when their first use case arrives.

## Responsibilities

| Boundary | Owns | Must avoid |
| --- | --- | --- |
| Browser studio | Draft edits, accessible graph and table interactions, bounded previews, local selection, operation feedback | Processing whole datasets, deciding permissions or treating a local draft as a published revision |
| Go API process | Authentication boundary, request validation, authorization, use-case invocation, submission and read models | Executing expensive data plans on request threads or exposing storage credentials |
| Go worker process | Claiming work, planning bounded execution, cancellation, staging outputs, finalizing attempts | Trusting broker payloads as authorization or changing user definitions in place |
| Go application modules | Domain invariants, orchestration, transaction boundaries and narrow interfaces to adapters | HTTP, SQL driver or broker types in business rules |
| Node.js tools | Future SDK generation, integration tooling and client examples from the API contract | A separate interpretation of graph execution or direct metadata writes |

Start with a modular codebase. The API and future cmd/worker entry point should compose the same internal modules. Split a deployable service only with evidence of independent scaling, isolation or ownership needs. Neither a new module nor an entry point implies its own database.

## Module ownership

- **Access** resolves principals and scope. **Catalog** owns dataset identities, immutable versions and schema metadata. Imports supply candidate versions through catalog operations.
- **Pipelines** owns operation definitions, port types, revision validation and compilation to a logical plan. A revision binds stable node IDs to versioned operations. A run binds named inputs to immutable versions.
- **Execution** owns submission, state transitions, attempts, cancellation and recovery. It coordinates publication with catalog in one transaction. Catalog must not call back into execution. Read projections can combine records without taking ownership of writes.
- **Processing** implements allowlisted operators, profiling and comparison on batches. **Artifacts** encapsulates object naming, staged writes, integrity checks and authorized reads. Pass references and checksums between modules.
- **Adapters** implement interfaces at the consuming boundary. HTTP handlers translate the [API contract](API.md). Persistence follows [database invariants](DATABASE.md). Keep shared utilities small and free of business decisions.

## Proposed data path

1. Validate a bounded upload stream into isolated staging. Confirm parser settings. A completed import publishes version metadata pointing at an immutable artifact. Preview operations read a capped projection.
2. Validate graph structure and parameter types server-side. Reject cycles and unresolved inputs. Resolve input versions and record a normalized plan, operation versions and request identity before dispatch.
3. Publish a durable work reference after commit. A worker conditionally claims an attempt and reloads authoritative state. Schedule ready nodes in dependency order with bounded parallelism and per-workspace quotas.
4. Evaluate filters and projections early. Consider DuckDB for vectorized queries and spill, Arrow for typed batch interchange and Parquet for bulk storage. Avoid whole-file copies in JavaScript, Go slices or messages. Bound memory, threads, temporary disk, output size and elapsed time per attempt.
5. Stage and verify immutable outputs. Atomically make successful outputs discoverable with lineage. Acknowledge delivery only after a durable disposition. Surface status through the API. Retry with a fresh attempt identity.

For example, if a worker crashes after writing an object but before committing, no version should reference it. Reconciliation can reclaim the lease and later collect the abandoned object. A crash after commit must be safe to redeliver. See [Testing](TESTING.md) for fault cases.

## Component selection

PostgreSQL is proposed for authoritative metadata, RabbitMQ for delivery and Redis only for expendable caches or rate counters. Cache keys must include access scope, version and query semantics. A cold cache must preserve correctness. Evaluate broker and cache need separately. Avoid dual systems of record.

Keep telemetry separate from business state. Correlate requests, runs, nodes and attempts without copying dataset contents. [Security](SECURITY.md) owns trust boundaries and [Deployment](DEPLOYMENT.md) owns process topology.
