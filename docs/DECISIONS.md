# Decision record

Use this file for durable choices, their rationale and trade-offs. [Progress](PROGRESS.md) owns implementation status. A chosen design can still be unimplemented.

- **Approved** records project direction explicitly set by the owner.
- **Adopted** records a working repository convention established in code.
- **Proposed** identifies a candidate that still needs evaluation.
- **Open** identifies a choice without a settled answer.
- **Superseded** preserves history and links to the replacement.

## D001 · Approved · Product and licensing

Rowcraft is a free, open-source visual data studio under MIT. Reusable visual pipelines are the flagship workflow. All required workflows must work without paid APIs or commercial subscriptions. Evaluate the redistribution and operating terms of each component separately. Optional integrations cannot be the only path to a core capability.

## D002 · Approved · Application boundaries

Keep frontend and backend as the primary application roots. Use React, TypeScript and Vite in the browser. Favor a modular Go backend with distinct API and worker processes so long-running work can be scheduled and scaled independently. Node.js may support SDKs or integrations. Avoid a second primary backend. The [architecture](ARCHITECTURE.md) describes candidate components and trade-offs.

## D003 · Adopted · Phase 00 tooling

Use a single npm lockfile under frontend and a local Go module named rowcraft under backend. This avoids a root package manager and an invented hosting organization. Before publishing Go packages, decide on a canonical import path and change internal imports together. Use main as the initial branch and Rowcraft contributors as the collective copyright holder.

## D004 · Superseded by D010 for profiling · Publication and recovery

Store control metadata in PostgreSQL, keep immutable bulk artifacts outside its tables and dispatch work through a transactional outbox to RabbitMQ. This trades extra reconciliation and staging cleanup for recoverable submission and publication. Compare with a PostgreSQL-only queue on throughput, operational burden and crash recovery before adopting the broker. See [Database](DATABASE.md).

## D005 · Adopted · 2026-12-27 · Process contract and verification

Resolves O01. Use Go 1.27.5 from the module file, Node.js 22.14.0 and its npm 10.9.2 as the reproducible baseline. The frontend manifest permits newer compatible releases. Test upgrades with the clean build before moving the pins. Run one Bash script locally and in read-only GitHub Actions. Require race detection in CI.

Use Go's standard HTTP server and a loopback-only port to avoid a framework or external configuration loader for one probe. Keep the [OpenAPI 3.1 contract](../backend/openapi.json) in JSON so standard library tests can read it. The response schema uses a single constant object. Test its method, path, status, media type, exact schema, example and live payload. A renamed key, extra field or different value breaks the probe. Keep this stable across product API versions.

This narrow check avoids introducing a schema toolchain for a single static response. It cannot validate arbitrary OpenAPI documents. Before introducing variable payloads or client generation, choose a general validator and demonstrate an incompatible change against the prior supported contract. See [Testing](TESTING.md) for the negative control.

## D006 · Adopted · 2026-12-27 · Local access and ownership

Resolves O02 before Phase 02 implementation. Target a trusted self-hosting operator and a loopback-only studio. The operator provisions named principals and distributes a generated 256-bit sign-in key privately. No public registration, password recovery service or external identity provider. Store only SHA-256 digests of random credentials. Exchange a key for an independent eight-hour opaque bearer session. Keep it in browser memory only. Refresh requires sign-in. Sign-out revokes one session in PostgreSQL. Operator key rotation revokes all sessions. Do not send credentials over untrusted HTTP or use ambient cookies.

Each principal owns one permanent workspace. Only the operator assigns or revokes additional reader and editor memberships. The owner and editors can create, rename and delete projects. Readers can list and inspect. Every request resolves the session and live scope on the server. A guessed workspace, swapped project ID or stale client selection must never expose another scope. Hide inaccessible objects with 404 and reject reader writes with 403. Serialize permission changes against writes and require the current revision for updates and deletion. Render untrusted names as text.

Retain accounts and workspaces until operator decommissioning. Remove revoked memberships and sessions immediately, expire sessions by database time and prune expired rows on sign-in. Project deletion permanently removes its metadata after confirmation. Revisit deletion before storing dependent data. Backups remain under operator control. These choices trade persistent login and self-service invitations for a smaller trust boundary. Revisit before network deployment.

## D007 · Adopted · 2026-12-27 · PostgreSQL and integration checks

Use PostgreSQL 17 and pgx with a bounded pool. Prefer ordered embedded SQL and a transactional runner over an ORM for these two migrations. The operator applies migrations explicitly. Retain health-only startup without configuration so the process probe still works independently. A configured database must be reachable before binding.

Extend D005 with a test-only JSON Schema validator for live versioned responses, including error cases. Keep the original exact health compatibility test. Use playwright-core with installed Chrome for browser interaction checks against the real HTTP adapter and PostgreSQL. This avoids a second frontend test runner and a browser download in npm install.

## D008 · Adopted · 2026-12-27 · Local PostgreSQL lifecycle

Use [Compose](../compose.yaml) for the PostgreSQL 17 dependency and native Go and Vite processes for development. Pin the image digest, publish to loopback only and preserve development data in a named volume. Dedicated runtime credentials keep operator access out of the API. The Node helper uses existing tools without an additional package manager.

CI and local verification use a different Compose project, network, generated password and ephemeral data directory per run. The database guard provides a second check against accidental use of rowcraft_dev. This avoids sharing a cluster with persistent development data at the cost of a short container startup per suite. Redis and RabbitMQ remain deferred.

## D009 · Adopted · 2026-12-28 · Bounded CSV source versions

Resolves O03 before implementation. For this synchronous slice store the exact original bytes in PostgreSQL bytea with the version, scoped by workspace and project. The existing private named volume and database backup cover both. This deliberately defers D004's separate bulk storage until workloads justify it. No client paths, public file server or external bucket. Limit each upload to 4 MiB, 50,000 data rows, 128 columns, 400,000 cells, 16 KiB per field and two concurrent CSV operations per API process. Revisit storage and budgets before increasing limits.

Inspect a complete UTF-8 CSV in bounded memory, show inferred schema and sample before confirmation, and validate the original again on commit. Support a UTF-8 BOM, a required unique header, comma, semicolon or tab, standard doubled quotes and quoted multiline fields. Ignore blank physical lines outside records. Empty fields remain empty strings. By default only the exact decoded marker `\N` means null, including when quoted. Allow disabling that marker. Preserve identifier padding and raw strings. Inferred types guide comparison only. Permit forcing columns to text.

The client confirms the inspected digest and submits a unique retry key. Publication appends under a scoped project lock with a database checksum constraint. Retry the same request after a lost response. No partial uploads survive cancellation or process loss. Read only pinned, verified versions. Use offset pages on immutable content with source ordinal as the final tie breaker. Keep filters out of URLs. Deleting a project explicitly removes its datasets and versions together. No individual version overwrites or deletions. Test recovery by restoring a disposable database copy and checking bytes, roles and version access.

## D010 · Adopted · 2026-12-28 · Durable profiles

Resolves O04. Adopt D004's PostgreSQL outbox and RabbitMQ delivery for one versioned operation, full-v1. A PostgreSQL-only queue would have fewer moving parts and could claim directly with SKIP LOCKED. The broker adds a confirmed network round trip and another recovery boundary. It gives independent worker processes push delivery, prefetch backpressure and a bounded poison queue without each consumer polling the catalog. The dispatcher still polls at 200 ms with at most eight publishes per tick. This is a local capacity choice, with no throughput advantage claimed. PostgreSQL decides every transition and can redispatch after complete broker loss. Redis carries expiring progress percentages only.

Keep D009 unchanged. A 4 MiB bytea snapshot is atomic with the catalog, backed up with its parse settings and cheap to verify at this size. Raising the limit would amplify WAL and backup traffic, whole-value transfers, parsed copies, browser reuploads and synchronous preview cost. No conversion, backfill or change to existing versions. Before larger imports, require bounded stream staging, immutable external objects, checksums, orphan reconciliation, joint restore evidence and asynchronous import validation. The proposed 2 GiB benchmark belongs to Phase 09.

Use the [DuckDB](https://duckdb.org/faq) 1.5.4 MIT CLI in a disposable child per attempt. Go retains CSV parsing and exact decimal arithmetic. DuckDB aggregates typed lists of nullable strings, so a second CSV reader cannot reinterpret quoted nulls or padded IDs. The CLI costs process startup and base64 expansion but isolates cancellation and avoids linking native analytical and Arrow libraries into the Go toolchain. Pin verified Windows and glibc Linux x64 wheel archives, extract the native executable only and reject incompatible versions. No Python runtime or extensions. Cap query memory, disable temporary spill and allow only fixed SQL. Limits and process boundaries are in [Architecture](ARCHITECTURE.md).

Use the official [RabbitMQ server](https://github.com/rabbitmq/rabbitmq-server/blob/main/LICENSE) 4.4.2 (MPL 2.0 core) and [Redis](https://redis.io/legal/licenses/) 7.2.17 (BSD-3-Clause). Pin image digests. The maintained Go clients amqp091-go and go-redis carry BSD-style licenses and handle protocol framing, confirms, authentication and connection management. Review component notices when redistributing. No hosted account or paid license is required.

## D011 · Adopted · 2026-12-28 · Ordered single-input cleaning

Resolves the operation portion of O05. Pin an ordered list of at most 16 typed steps and their scalar rules together as clean-v1. Changing any observable semantics requires a new engine identifier and preserving the old implementation for replay. A run binds exactly one immutable input, including its parser settings, stored schema and checksum. Resolve exact, case-sensitive names against the previous step. Never auto-map new headers. Validate every step before dispatch and compile again from the verified input. See the [operation contract](API.md#cleaning).

Use Go's pinned standard library to preserve exact numbers, source spelling and nulls. No floating-point round trips, rounding, timestamp coercion, implicit timezone, locale, random sampling or seeds. Dates are calendar values. Text order is UTF-8 byte order and case mapping uses the pinned Go Unicode tables. Keep source order, including the first occurrence of each duplicate key. Compare repeated runs by typed schema, ordered strings and nulls, counts and SHA-256. The [replay fixture](../backend/internal/studio/cleaning_test.go) exercises parser settings through publication.

Extend D009 with typed-v1 for derived versions. Store canonical Go JSON of ordered columns and nullable rows in the same bounded bytea. CSV serialization would confound literal markers with nulls and lose types on empty outputs. Encoding overhead counts toward the ceiling. This trades capacity for atomic backup, integrity and replay. Reuse D010's queue, quotas and recovery protocol. DuckDB verifies nonempty output counts and supplies exact full-row repeat metrics. No graph, reusable revision, code expression or schema rebinding in this slice.

## D012 · Adopted · 2026-12-28 · Reusable single-input pipelines

Completes O05. Use one named table input, one to sixteen unary operations and one table output. The server checks stable IDs and port direction and requires a single complete path. Connection order alone determines execution. Compile each step against its predecessor using [D011](#d011--adopted--2026-12-28--ordered-single-input-cleaning). A revision references an immutable example version for its ordered column names and types. Each run supplies an exact slot name and a concrete version in the same project. Require identical ordered schema, even for unused columns. This catches reordered projections and inference drift early at the cost of a fresh revision for intentional changes. Never resolve “latest” at execution time.

Retain every definition, including layout, until project deletion. Compare the current head under the project lock before appending. Historical revisions stay runnable and editable as the basis for another append. Keep the engine identifier and compiled plan with the run. Future incompatible port or scalar semantics require a new identifier and support for replay of the old one.

Use one D010 job per path. Each attempt records its node index before the operation and starts again at input on retry. The bounded pipeline has no parallel branches or reusable intermediate publications. Separate messages per node would add leases and failure boundaries without independent work. Only the final output is durable. See [pipeline verification](TESTING.md#pipeline-verification).

Use [React Flow](https://github.com/xyflow/xyflow) 13.1.0 for pan, zoom, drag and handles. The installed @xyflow/react package carries the MIT license, requires Node 20+ and accepts React and React DOM 18+, including the pinned 19.3.1 pair. Keep its attribution and license notices. No Pro component or hosted service. A custom SVG editor would require independent pointer, viewport and hit testing implementations. Use native controls for the synchronized list and inspector to retain the studio's focus styles and keyboard paths.

## D013 · Adopted · 2026-12-29 · Two-input pipelines

Add the `multi-v1` engine for two distinct named input slots and one binary operation. The graph supports unary clean-v1 steps on either branch and after the merge. It has at most sixteen operations in total, one output and no fan-out. Execution verifies both sources, then walks dependencies depth-first, left before right. Node positions and edge insertion order do not affect execution. Keep D012 and the existing request format for historical revisions.

Each slot has its own immutable example and requires the same ordered names and types on rebinding. The reserved primary slot anchors the output dataset. The graph ports determine left and right evaluation, even when the inputs are wired in reverse. The secondary example and run input use scoped foreign keys. A derived version exposes the secondary parent through its unique producing run. This records both named roles even when both refer to the same version.

Join supports inner and left joins with explicit reject or allow policies for repeated keys. Compare requires one row per key and returns exact four-way counts plus typed before and after values. Both reject missing key components. Union maps all columns one-to-one, preserves duplicates and appends right rows after left rows. Use D011 typed equality and order rules. See [the operator contract](API.md#two-input-pipelines).

Bound both inputs to the existing 4 MiB per-version limit. Before expansion, cap each combined result at 50,000 rows, 400,000 cells and 128 columns. Bound encoded intermediate combination and final output to 4 MiB. Use the existing execution lease and attempt limits. Migration 007 adds input references without rewriting earlier snapshots. Old workers claim the existing job kinds only. Upgrade the API and workers together to enable the new graph format.

## Open decisions

| ID | Resolve by | Evidence needed |
| --- | --- | --- |
| O06 | 09–10 | Set deployment profiles, secret provider, supported platforms, performance targets, recovery objectives and upgrade window from benchmark and restore evidence. |

For a material change, append a numbered entry with date, status, motivation, alternatives, choice, consequences and evidence. Name a superseded entry explicitly. Link affected specifications and distinguish owner approval from an engineering proposal. Keep transient work notes in the progress record.
