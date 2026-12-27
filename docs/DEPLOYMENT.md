# Deployment plan

## Current verification workflow

The [GitHub Actions workflow](../.github/workflows/ci.yml) defines one Ubuntu job for pushes and pull requests. It uses commit-pinned actions, read-only contents access, no persisted checkout credential and a ten-minute timeout. It installs the toolchains and runs the [shared script](../scripts/check.sh) with race detection required. There is no publishing or deployment step. See [README](../README.md) for local commands.

The job starts an ephemeral PostgreSQL 17 service on runner loopback. Trust authentication is confined to this isolated CI database with synthetic records. Never copy that setting to a persistent database. The browser suite uses the runner's Chrome. Migrations run in private test schemas. For local setup follow [Database](DATABASE.md). There are no production deployments or publishing steps.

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
