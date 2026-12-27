# Data ownership and consistency

This is a proposed logical model for PostgreSQL and immutable artifact storage. There is no schema, migration or running database in Phase 00. Confirm [open decisions](DECISIONS.md) on identity, storage and dispatch before writing migrations.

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

Introduce ordered, reviewed migrations with the first persistence slice. Test both empty installation and upgrade with populated fixtures. Expand compatibly, backfill in resumable batches, verify counts and references, then contract after old binaries retire. Assess lock duration and rollback feasibility before destructive changes. Prefer forward repair when reversal would discard new writes.

Back up the metadata snapshot and referenced immutable objects together. Check restore consistency using [deployment recovery](DEPLOYMENT.md). Include cross-scope foreign keys, duplicate submissions, stale leases, canceled publication and orphan cleanup in [integration tests](TESTING.md).
