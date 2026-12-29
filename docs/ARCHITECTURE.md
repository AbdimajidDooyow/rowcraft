# Architecture

[Decisions](DECISIONS.md) records approved direction. [Progress](PROGRESS.md) describes the actual tree.

The current Go entry point in [cmd/api](../backend/cmd/api/main.go) owns port validation, the loopback listener, HTTP timeouts and signal handling. It allows four seconds for a configured PostgreSQL connection before the three-second listen context. Without a database URL only the process probe is registered. On interrupt or SIGTERM it drains for up to four seconds before closing remaining connections.

The [HTTP adapter](../backend/internal/httpapi/routes.go) owns credentials in transit, JSON decoding, conditional headers, request budgets and error translation. The internal studio package owns [access](../backend/internal/studio/access.go) and [project operations](../backend/internal/studio/projects.go). It keeps the pgx pool private and puts authorization and project writes inside a single transaction. There is one persistence implementation. [cmd/admin](../backend/cmd/admin/main.go) provides the separate local operator boundary. No operator actions are registered over HTTP.

The [React client](../frontend/src/App.tsx) holds its token in memory. The Vite proxy forwards same-origin API requests to the local Go process. Changing workspaces remounts the project view to isolate drafts and pending responses.

The [dataset adapter](../backend/internal/httpapi/datasets.go) authorizes project access before consuming a bounded CSV body. It shares two slots across inspection, import and preview. [CSV inspection](../backend/internal/studio/csv.go) and [preview](../backend/internal/studio/preview.go) run synchronously. The [catalog](../backend/internal/studio/datasets.go) rechecks authorization for the transactional append. PostgreSQL owns the entire source in this phase. The browser displays the server's sample, schema and page, retaining the selected file for explicit retry. Import and paging require no worker or separate object service.

## Implemented execution path

An editor selects a pinned version and submits a profile. The [HTTP adapter](../backend/internal/httpapi/profiles.go) returns a polling location after [admission](../backend/internal/studio/jobs.go) commits a job and dispatch intent. The API has no broker dependency. Readers can retrieve job state, attempts and aggregate results after authorization. Switching versions discards pending UI responses.

[cmd/worker](../backend/cmd/worker/main.go) runs independently. Its [delivery loops](../backend/internal/worker/worker.go) reconnect separately. A dispatcher reaps expired attempts, reserves due work and sends persistent UUID references with mandatory routing and publisher confirms. Two consumers each prefetch one message. They acknowledge after a committed disposition or observation of an existing durable owner or outcome. Uncertain storage errors close the channel for redelivery. Rejected envelopes and processing failures go to a bounded dead queue. PostgreSQL retains terminal failures even when no broker message remains.

The [execution store](../backend/internal/studio/execution.go) fences ownership and rechecks access. Each attempt has a 45-second deadline, one 12-second renewable lease and one heartbeat every second. Lost ownership interrupts the read or CLI. Each process uses a ten-connection pool, two execution slots and a 256 MiB Go soft memory limit. The [profiler](../backend/internal/studio/profile.go) verifies the bounded source, feeds encoded batches of up to 512 rows to an in-memory child over stdin and aggregates all rows. Each child has one query thread, a 128 MB engine budget by default and zero spill. Engine and Go limits do not cap total host RSS. Account separately for native allocations and multiply capacity by replica count. A result is staged only in memory until transactional publication. See [D010](DECISIONS.md).

[Redis](../backend/internal/progress/progress.go) stores only an attempt-scoped percentage for 60 seconds. The API retrieves it after reading the scoped running job. Cache loss gives indeterminate progress. PostgreSQL supplies all outcomes and the final 100 percent.

### Single-version cleaning

The [draft editor](../frontend/src/datasets/Transform.tsx) shares polling with profiling. A bounded review request verifies the version, then scans for suggestions on an empty draft or simulates a plan on the first 100 records. The [compiler and evaluator](../backend/internal/studio/transform.go) share step semantics between preview and execution. They bind names against successive schemas and copy row slices before editing. Input bounds, the two API slots and the request deadline apply.

Full runs share D010's admission, envelope, dispatcher, consumers and Redis namespace. The UUID identifies the authoritative job kind and plan. The worker executes in order, checks cancellation between steps and in blocks of 256 records, stages one bounded typed snapshot and runs the existing DuckDB verification for nonempty results. [Publication](DATABASE.md#cleaning-plans-and-derived-versions) appends under a project lock. No graph scheduler is involved.

### Reusable pipelines

The [editor](../frontend/src/pipelines/Editor.tsx) keeps typed edits separate from React Flow viewport state. The [pipeline API](../backend/internal/httpapi/pipelines.go) submits an immutable [revision](../backend/internal/studio/pipelines.go) and named version binding. The [graph compiler](../backend/internal/studio/graph.go) derives a clean-v1 plan by following edges and validating successive schemas. One bounded worker attempt verifies the source, records entry to each operation and stages the final result. This preserves the same authorization, interruption and publication boundaries as cleaning. The worker needs neither graph editing privileges nor a separate queue.

### Two-input pipelines

The `multi-v1` compiler traverses both input branches and validates schemas through a single join, union or comparison, with optional transforms. The worker verifies both immutable inputs under the same lease and evaluates operations in dependency order. The bounded Go evaluator computes expansion limits before a join builds output rows. Publication uses the same fence as a single-input run. Both parents come from the scoped run input references. See [D013](DECISIONS.md).

## Responsibilities

| Boundary | Owns | Must avoid |
| --- | --- | --- |
| Browser studio | Draft edits, accessible graph and table interactions, bounded previews, local selection, operation feedback | Processing whole datasets, deciding permissions or treating a local draft as a published revision |
| Go API process | Authentication boundary, request validation, authorization, use-case invocation, submission and read models | Executing expensive data plans on request threads or exposing storage credentials |
| Go worker process | Claiming work, planning bounded execution, cancellation, staging outputs, finalizing attempts | Trusting broker payloads as authorization or changing user definitions in place |
| Go application modules | Domain invariants, orchestration, transaction boundaries and narrow interfaces to adapters | HTTP, SQL driver or broker types in business rules |
| Node.js tools | Future SDK generation, integration tooling and client examples from the API contract | A separate interpretation of graph execution or direct metadata writes |

The API and worker compose the same internal studio module. Split a deployable service only with evidence of independent scaling, isolation or ownership needs.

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

Extend the execution choices in D010 only with evidence. Future query caches must include access scope, version and query semantics. A cold cache must preserve correctness.

Keep telemetry separate from business state. Correlate requests, runs, nodes and attempts without copying dataset contents. [Security](SECURITY.md) owns trust boundaries and [Deployment](DEPLOYMENT.md) owns process topology.
