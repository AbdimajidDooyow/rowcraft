# Data ownership and consistency

## Pipeline revisions

[006](../backend/internal/studio/migrations/006_pipelines.sql) stores immutable definitions under workspace, project, pipeline UUID and increasing revision. A composite reference pins the example schema through its version. The API role may read and insert revisions. A project lock serializes save keys, the latest revision check and the project revision increment. Same-key replays compare the actor, base revision, example, graph and name before returning the prior identity.

Optional scoped foreign keys on clean-v1 jobs identify the exact revision. A partial index supports its run history. The existing job input reference binds the sole named port. Job, plan and outbox commit together. The attempt row records node position, fenced by active job, lease, attempt number and prior position. Progress can survive Redis loss. The final version references the exact job and parent under 005. Project deletion cascades through the versions to revisions and jobs.

## Two-input revisions and lineage

[007](../backend/internal/studio/migrations/007_multi_input.sql) adds a nullable secondary dataset and version pair to revisions and jobs. Both pairs use composite workspace and project foreign keys and a partial index for secondary lookups. The engine discriminator requires a complete pair for a multi-input record. Older rows retain their original example, input, producer, result and checksum.

Submission checks both examples and both bound versions and commits the run and outbox together. The worker reads both sources using the fenced attempt and full scoped version identity. The version keeps its primary parent and the exact producing run. The catalog resolves the second parent from that immutable run. Consumers receive both parent identities only after scoped authorization. Cancellation, expiration and publication are serialized by the existing job and project locks.

## Implemented metadata

PostgreSQL 17 is the tested target. [001_access](../backend/internal/studio/migrations/001_access.sql) creates principals, sessions, workspaces and additional memberships. Every successful user creation inserts both principal and owned workspace in one transaction. The owner's authority comes from the unique workspace owner. Additional grants have one constrained role per workspace and user. Session digests and key digests are distinct. Raw credentials never enter the schema.

[002_projects](../backend/internal/studio/migrations/002_projects.sql) adds projects. The primary key pairs workspace and project UUIDs. Names are unique within each workspace. Revisions start at one. The API locks the session and any required membership for shared access during project operations. It locks the scoped project for update before comparing the submitted revision. After a competing commit, a waiting writer sees the new revision and fails with 412. Membership removal and sign-out wait for existing shared locks before taking effect.

### Dataset ownership and retention

[003_datasets](../backend/internal/studio/migrations/003_datasets.sql) adds datasets and dataset_versions. Composite foreign keys preserve the workspace and project through both relationships. The source identity is a dataset UUID and monotonically increasing version within this scope. Names are unique within a project. Source bytes, SHA-256, parsed column names and types, delimiter, null policy, dimensions, submitting principal, original display filename and creation time are recorded together. See [D009](DECISIONS.md) for the storage trade-off.

The API role receives SELECT and INSERT only on these tables. A PostgreSQL check validates SHA-256 on insertion. A preview recomputes the hash and checks the parsed count and columns against the snapshot before serving rows. Inspecting a file writes nothing. The publication transaction reauthorizes, locks the project, resolves the request UUID for this user and scope, then allocates the version and advances the project revision exactly once. This also prevents a stale project deletion from silently discarding a recent import.

The request digest includes the verified source hash, parse choices, name and replacement target. Replaying identical inputs returns the original version. Retry records live with their versions. A failed transaction rolls back both source and metadata. Confirmed deletion of the enclosing project cascades to both tables. Existing backup copies follow the operator's retention policy.

### Profile ownership

[004_profiles](../backend/internal/studio/migrations/004_profiles.sql) adds three empty tables and indexes. It takes a brief foreign key lock on dataset_versions and rewrites no source records. The composite input reference is also the lineage edge. The only output slot is a bounded JSONB object on profile_jobs, present exactly on success. Project deletion cascades through versions, jobs, attempts and intents. Scope, actor and key identify one submission until deletion. The only variable inputs are dataset and version, compared directly under the project lock. A workspace advisory lock orders concurrent quota checks across projects.

One profile_outbox row is inserted with the job. Workers use a due-time index and SKIP LOCKED, reserve for five seconds and publish outside locks. A matching generation confirm postpones redispatch for 30 seconds. Claim clears the due time, increments the generation and records an increasing attempt token. A duplicate cannot claim a running, premature or terminal job. The expiry index drives reclamation. Failure or expiry ends the attempt and either rearms the same intent or records terminal failure. The job row lock orders completion against cancellation. Finalization checks token, live editor rights and database time before committing state, attempt outcome and aggregate together. Stale and canceled attempts have no output to collect.

The history index serves newest-first scoped lookups. The partial capacity index counts outstanding work. Apply [runtime grants](../scripts/dev-grants.sql) after migration. The API inserts requests and cancels jobs. The worker can read immutable sources, maintain attempts and publish, with no session access. Phase 05 extends worker privileges for derived versions.

### Cleaning plans and derived versions

[005_transformations](../backend/internal/studio/migrations/005_transformations.sql) extends the existing job table with a nullable immutable plan. The profiler discriminator separates full-v1 and clean-v1. The existing request key constraint covers both kinds. A clean job's result contains counts, checksum and output version only on success. The historical index supports latest reads on the pinned input with a kind filter.

A typed-v1 version has a unique producer and strictly earlier parent. A composite foreign key ties both to the same job, dataset, project and workspace. Lookup by producer uses the unique index. Project deletion cascades through all versions and jobs. Old inputs retain their bytes and CSV checks. The worker can insert versions and increment project revisions. It has no UPDATE or DELETE privilege on versions. Its generated version request UUID is internal. Job keys govern client retries.

Publication takes the attempt lock, rechecks actor permissions, increments the project revision under the same serialization lock as imports, allocates the next version and inserts the checksummed snapshot. The final database lease check can roll back all of these writes. Attempt disposition and job result commit together. No row staging survives rollback. See [recovery](DEPLOYMENT.md#phase-05-upgrade).

### Operator procedure

See [README](../README.md) for commands. Use a dedicated database and trusted schema with no other writers. Keep ownership and DDL privileges with the operator. For a separate runtime role grant schema usage, SELECT on principals, sessions, workspaces, memberships and projects, INSERT and DELETE on sessions and projects, and UPDATE on project name and revision. For locking reads include column-level UPDATE on principals.username, memberships.role and sessions.digest. Never distribute database credentials to studio users.

The [migration runner](../backend/internal/studio/database.go) serializes upgrades using a transaction advisory lock and applies unapplied embedded SQL files by filename in one transaction. It records each filename in schema_migrations. Lock timeout is five seconds and admin commands have a thirty-second budget. Append a new ordered file for changes. Never edit an applied migration. Back up populated databases first. If a step fails the whole batch rolls back. Resolve the cause and rerun. Prefer forward repair after commit.

## Proposed extensions

The model below describes future storage, processing and lineage beyond the implemented tables above.

## Logical relationships

| Aggregate | Relationships and constraints to test |
| --- | --- |
| Workspace and membership | One workspace contains projects. Membership uniquely associates principal and workspace with a role. A project belongs to exactly one workspace. |
| Dataset and version | A project contains datasets. Each version has a unique number within its dataset, a schema snapshot, parse settings, content fingerprint, row count and artifact reference. Separate the mutable current pointer from immutable content. |
| Artifact | A scoped immutable object identifier maps to a server-assigned storage key, checksum, size and format. Mutable staging state is separate from published content. No cross-workspace deduplication by default. |
| Profile and finding | Bind measurements to a version, profiler version, parameters and sampling method. Findings identify rule, column and aggregate evidence. Store a recommendation separately from any user decision. |
| Pipeline and revision | A pipeline belongs to a project. Unique revision numbers pin graph schema, node IDs, operator versions, typed ports, edges and parameters. Keep presentation coordinates outside execution identity. |
| Run and input | Bind a revision and named input slots to exact versions. Uniqueness on run and slot prevents ambiguous bindings. Persist principal, submission time and reproducibility settings. |
| Node execution and attempt | One logical node execution per run and node. Attempts carry sequence, lease expiry, fencing token, timing and safe error code. Preserve prior outcomes. |
| Output and lineage | A run, node and output slot identify at most one published version. Record edges from each contributing version to that version with producing node and run. Imported roots have source metadata. |
| Submission, outbox and audit | A scoped idempotency key maps request digest to operation identity. Outbox events have unique IDs, due times and delivery metadata. Audit events record actor, action, resource and outcome. |

Use scoped foreign keys or equivalent constraints to disallow cross-workspace references even during concurrent writes. Validate graph and lineage acyclicity in application logic. Require nonnegative counts, valid transitions and consistent terminal timestamps. Index referencing keys, version history, both lineage directions, due outbox events and expiring leases. Check query plans against realistic cardinalities.

## Transaction boundaries

1. **Submission.** Check scope and pinned inputs. In one transaction reserve the idempotency key, insert the run and inputs, and persist dispatch intent. Enforce uniqueness in storage. A competing identical insert resolves to the same resource. A changed digest conflicts. Publish outside the transaction and tolerate repeats.
2. **Claim.** Transition queued work to running with a conditional update. Issue an increasing token per new attempt. Renew against the same token and a database clock. A duplicate active claim must not execute concurrently as the owner.
3. **Publication.** Write to a unique immutable key before the transaction. Verify checksum and size. Lock or compare the current attempt, token, expiry, cancellation and expected state. In one commit insert version, output bindings and lineage, advance the appropriate state and enqueue downstream work. A stale writer cannot publish or replace a winner.
4. **Cancellation and retry.** Serialize cancellation against publication. If cancellation wins, prevent further publication. If success already committed, return the terminal result. Retry transient faults with bounded backoff and jitter. Record exhausted attempts as failed. Never mutate a terminal run into a new user submission.
5. **Reconciliation.** Reclaim expired attempts, republish overdue outbox work and quarantine inaccessible objects. Collect unreferenced staging objects only after a grace period and a fresh reference and lease check. Do not delete retained inputs of surviving outputs silently.

Use optimistic revision checks for concurrent edits and transactional allocation for version numbers. Do not hold database locks during network or file I/O. Define idempotency retention relative to the client retry window before exposing submission endpoints.

## Evolution and recovery

Test both empty installation and upgrade with populated fixtures. Expand compatibly, backfill in resumable batches, verify counts and references, then contract after old binaries retire. Assess lock duration and rollback feasibility before destructive changes. Prefer forward repair when reversal would discard new writes.

Back up the metadata snapshot and referenced immutable objects together. Check restore consistency using [deployment recovery](DEPLOYMENT.md). Include cross-scope foreign keys, duplicate submissions, stale leases, canceled publication and orphan cleanup in [integration tests](TESTING.md).
