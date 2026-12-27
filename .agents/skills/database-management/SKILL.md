---
name: database-management
description: "Design or review Rowcraft metadata changes, PostgreSQL migrations, transaction boundaries, version integrity and artifact lifecycle."
---

# Preserve metadata integrity

Read [Database](../../../docs/DATABASE.md) and [Decisions](../../../docs/DECISIONS.md). Inspect the actual migrations, driver and supported database versions. If the assignment is design-only, keep the deliverable at the logical model level.

1. Name the owning aggregate, allowed writers and invariants. Trace scope through every foreign key, unique key and deletion path. Determine how earlier versions and lineage survive the change.
2. Translate invariants into constraints or conditional writes. Describe the competing transaction and how a loser is detected. Include an index or query plan check for new high-volume access paths.
3. Separate external blob I/O from database locks. For publication, verify an immutable object first and commit its references, lineage, state and any dispatch intent together. Include cleanup for abandoned staging.
4. Plan migration order, lock budget, restartable backfill, compatibility with older binaries and recovery from interruption. Run on disposable fixtures from empty and populated states. Confirm the target and authorization before touching shared data.
5. Run [integration cases](../../../docs/TESTING.md) for concurrent writes, invalid references, foreign scope, rollback and retry. Compare counts and orphan queries before and after.

Finish with evidence for integrity, upgrade and recovery, an updated model and explicit limits on which environments were exercised.
