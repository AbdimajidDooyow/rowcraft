# Deployment plan

## Local Compose operations

[Compose](../compose.yaml) owns PostgreSQL, RabbitMQ and Redis. Keep Go and Vite on the host for local iteration. [Setup](../scripts/dev.mjs) uses the existing admin command and [runtime grants](../scripts/dev-grants.sql). Run the [README commands](../README.md) from the root against a local Docker context. Use one development checkout per Compose project. The default project is rowcraft.

| Resource | Purpose |
| --- | --- |
| rowcraft_postgres_data | Persistent PostgreSQL 17 data at /var/lib/postgresql/data |
| rowcraft_development | Dedicated bridge network for local dependencies |
| postgres | Database rowcraft_dev with loopback publishing and SCRAM authentication |
| rabbit | Persistent rowcraft_rabbit_data volume, stable node name, one CPU and 512 MiB container limit |
| redis | Ephemeral progress, no AOF or snapshots, 32 MB LRU eviction, half a CPU and 96 MiB container limit |
| rabbit-test, redis-test | Test-only random loopback ports and credentials on the separate test network with memory-backed data |
| postgres-test | Opt-in test profile, random project and loopback port, separate network and memory-backed data directory |

The image is pinned to the PostgreSQL 17.12 Bookworm digest in Compose. Review upstream patches and test an upgrade on a restored copy before changing the pin. Never attach the volume to a different PostgreSQL major version without a migration plan.

### Start, verify and stop

1. Run `node scripts/dev.mjs setup` before starting the API. Docker starts PostgreSQL on the configured loopback port, waits for TCP readiness and restarts it unless manually stopped. The migration and grant steps require authenticated access. The TCP probe alone cannot confirm schema state.
2. Run `node scripts/dev.mjs api`, `node scripts/dev.mjs worker` and, in frontend, `npm run dev` in separate terminals. Confirm the health probe and sign in. After a port change rerun setup and restart all host processes.
3. For a persistence check, create a temporary project, run `docker compose restart postgres` and then `docker compose up -d --wait postgres`. Refresh workspaces, verify the same revision and delete the probe. For a stronger check, recreate the container using `docker compose up -d --force-recreate --wait postgres`. Expect brief downtime.
4. Stop the host processes with Ctrl+C. Use `docker compose stop` or `docker compose down` without volume removal. Treat volume deletion and Docker volume pruning as destructive.

### Backup and recovery

The volume is not a backup. Before maintenance stop writes. Create a PostgreSQL custom-format backup with `pg_dump -Fc` as the operator, using a protected password file. Store the dump and credentials separately outside Git. Rehearse `pg_restore --exit-on-error --no-owner --no-acl` into an empty, isolated PostgreSQL 17 database. Compare migration, account and project counts and verify access before switching. Apply the runtime grants again on recovery.

Keep the original ignored `.local` directory paired with the volume. Initial passwords only configure an empty cluster. Replacing files does not rotate PostgreSQL credentials. Restore missing files from secure storage before starting. For a lost developer sign-in key, use `node scripts/dev.mjs admin rotate developer` and store the new output privately as `.local/developer.key` in UTF-8. Rotation revokes existing sessions. Setup never rotates an existing key automatically.

### Phase 03 upgrade

Back up the existing database. Rerun `node scripts/dev.mjs setup` to apply 003 and the new SELECT and INSERT grants, then restart the Go API. Existing projects and workspaces are untouched. The original CSV bytes reside in the same database and named volume. Allow for database and backup growth with every retained version. Keep the additive tables intact if reverting application code.

In an isolated restore, confirm every version's byte count and compare `encode(sha256(source),'hex')` with checksum and the original file's independently recorded digest. Verify that earlier versions can be previewed and that a reader still cannot write. Do not connect integration tests to the development catalog. A restore includes session state, so revoke restored sessions before returning a recovered service to users.

### Phase 04 upgrade

Stop writes and back up the database and original credentials first. Run setup to add 004, the worker role and new private passwords. PostgreSQL and RabbitMQ initialize credentials on first start. Restore missing files before startup. Preserve the RabbitMQ hostname and volume together. Redis can restart empty. Restart both Go processes with the same code. The Phase 03 API can still read sources, but cannot monitor new jobs. On rollback pause submissions, drain workers, retain all tables and prefer forward repair.

For direct operation set ROWCRAFT_DATABASE_URL separately for each role. Supply ROWCRAFT_REDIS_URL to both processes, ROWCRAFT_AMQP_URL and the absolute ROWCRAFT_DUCKDB executable path only to the worker. Start it from backend with `go run ./cmd/worker`. The default CLI budget is 128 MB per slot. To test exhaustion set ROWCRAFT_DUCKDB_MB between 8 and 128. Setup and check verify the 1.5.4 archive against its pinned digest in backend/bin. Provision once before disconnected use. Never share cache or broker credentials with browser processes.

Check `docker compose ps` and `docker compose exec rabbit rabbitmqctl list_queues name messages consumers`. Expect two consumers per worker on rowcraft.profile.v1. A healthy API alone says nothing about queue progress. Inspect the age of the oldest unfinished profile_jobs.created_at, due intents and attempt outcomes without selecting source or result values. On rising age or repeated expiry verify workers, disk alarms and broker connectivity. On integrity failure pause new processing and check the backup. The queue rejects publishes above 1024 messages. The .dead queue retains up to 256 rejected messages. Treat it as diagnostic. Inspect durable errors, correct the cause and submit a fresh request instead of blindly replaying dead letters.

After interruption the worker reconnects and reclaims overdue work. A restored catalog contains the authoritative job, input and dispatch history. Use a fresh isolated broker and cache on restore. Wait for lease and confirmation windows before diagnosing lost work. Compare checksums, successful job counts, attempts and authorized reads. Broker contents and Redis keys need no restore.

### Phase 05 upgrade

Drain work, stop both host binaries and follow [backup and recovery](#backup-and-recovery). Rehearse 005 on an isolated restore. Compare counts, version IDs and checksums. The migration adds nullable columns without backfill, validates existing rows and builds unique indexes under table locks. Schedule a maintenance window for the local catalog. The existing five-second lock timeout and thirty-second operator deadline apply. An interrupted migration rolls back. Resolve contention before retry.

Run setup to migrate and grant the worker INSERT on dataset_versions and SELECT and revision UPDATE on projects. Restart matching API and worker builds. Existing full-v1 jobs and broker envelopes remain valid. Old workers cannot claim clean-v1. Old APIs cannot decode typed-v1 or safely separate history, so keep them offline. Retain the expanded schema and prefer forward repair after new submissions. Monitor the same queues and leases as Phase 04.

Back up source and derived versions together. After restoring, recompute every stored checksum, verify producer IDs against parent versions and successful jobs, then preview both kinds and replay a known input. A mismatch, repeated attempt expiry or a growing backlog is reason to pause submissions and investigate.

### Phase 06 upgrade

Drain jobs and stop both host processes. Use [backup and recovery](#backup-and-recovery) and rehearse [006](../backend/internal/studio/migrations/006_pipelines.sql) on an isolated restore. Compare project and version counts, ordered identities and checksums, and recompute SHA-256 over every source. The migration adds an empty revision table, nullable job references, a partial history index and a constant default attempt column. It takes table locks while validating constraints and building indexes. Allow the same maintenance window and rollback procedure as 005.

Run setup, then restart matching API, worker and studio builds. The API gains revision reads and inserts. The worker can update only the additional attempt position field for tracking. The envelope and cleaning plans remain compatible. Earlier workers cannot track pipeline nodes. Keep older binaries offline, retain the schema and repair forward. Pause on hash mismatches, stalled claims, repeated expiry or missing lineage. Verify an authorized replay and compare output hashes.

### Phase 07 upgrade

Use a local backup before applying [007](../backend/internal/studio/migrations/007_multi_input.sql). Follow the [backup and recovery procedure](#backup-and-recovery) with a separate network-disabled PostgreSQL 17 container. Apply the migration in the restored catalog and compare project counts, ordered dataset/version identities and checksums. Run the disposable test suite before changing the retained catalog.

Stop the API and worker, then run `node scripts/dev.mjs setup` from the updated checkout. It applies the additive schema and reapplies the existing grants. Start the API and worker from the same checkout and verify a disposable join with two exact lineage parents. Keep the original version identities and contents intact. If startup fails, inspect the migration and service diagnostics before changing any persisted data. The pre-upgrade backup remains the recovery point. Once multi-input runs have been saved, use a compatible release or forward repair to retain those records.

## Current verification workflow

The [GitHub Actions workflow](../.github/workflows/ci.yml) defines one Ubuntu job for pushes and pull requests. It uses commit-pinned actions, read-only contents access, no persisted checkout credential and a ten-minute timeout. It installs the toolchains and runs the [shared script](../scripts/check.sh) with race detection required. There is no publishing or deployment step. See [README](../README.md) for local commands.

The job runs the same `node scripts/dev.mjs check` as local development. It starts only the password-protected test profile with synthetic records. The browser suite uses the runner's Chrome. Migrations run in private test schemas. There are no production deployments or publishing steps.

Everything below is proposed.

## Target profiles

| Profile | Intended use | Boundary |
| --- | --- | --- |
| Local development | Fast feedback on a single slice | Start only dependencies needed by the slice. Bind development endpoints locally. Use synthetic data and disposable storage. |
| Docker Compose | Reproducible single-host integration and self-hosting | Build pinned images, use private service networking and named persistent volumes. Document initialization, backup and upgrade. |
| Kubernetes | Larger operators needing independently scaled workers | Separate API and worker deployments, restricted service identities, network policies, resource requests and limits, isolated scratch space and controlled migration jobs. |

Serve static frontend assets and route API traffic through a TLS entry point. Keep metadata, broker, cache and artifact storage private. Treat PostgreSQL and published artifacts as durable together. Allow Redis cache loss. Reconcile queue contents from authoritative run and outbox state. Verify broker durability and acknowledgement settings under restart before adopting them.

## Build and rollout

1. Extend the verification workflow as new tests arrive. Preserve least-privilege permissions and action pins. Keep untrusted changes separate from jobs that receive release credentials.
2. Build API and worker from the same revision. Lock toolchains and base images, verify dependencies and licenses, scan artifacts and record image digests and a component inventory. Promote the same immutable artifacts between environments.
3. Validate configuration at startup. Inject runtime credentials through an operator-controlled source such as OpenBao or Vault. Keep client configuration public. Reject missing required secrets without echoing values.
4. Verify backup freshness. Apply compatible schema expansion once, then roll out consumers that understand both old and new messages before switching producers. Gate traffic on readiness. Drain old work before removing compatibility.
5. On failure, stop new submissions where necessary, preserve dispatch intent, revert compatible images and verify data and contract compatibility. Use a tested forward repair or isolated restore for incompatible changes. Never assume reverting code reverses data changes.

## Health and capacity

Liveness should indicate process viability. Readiness should reflect whether a process can safely accept its work. On shutdown stop accepting work, bound drain time and leave unfinished attempts recoverable. Scale workers using oldest queued age, memory headroom and downstream capacity. Limit broker prefetch and total database connections across replicas.

Propose OpenTelemetry for traces, Prometheus for bounded-cardinality metrics and Grafana for operational views. Monitor API latency and errors, oldest outbox event, queue age, lease expiry, retries, failed nodes, scratch pressure and restore freshness. Correlate with opaque identifiers in restricted traces. Avoid per-run metric labels. Establish alerts from measured objectives and give each alert a diagnostic action.

## Restore drill

Restore a consistent metadata snapshot and its object set into an isolated target with consumers paused. Verify checksums, access boundaries, foreign keys and lineage. Invalidate stale leases, rebuild expendable state and reconcile dispatch intent before resuming. Replay one interrupted run and verify exactly one published output. Measure recovery time and lost-write window against agreed objectives before serving traffic. Keep a dated record of versions, failures and remediation.
