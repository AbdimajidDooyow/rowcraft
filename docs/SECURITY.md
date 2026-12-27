# Security model

The current [health listener](API.md) binds to IPv4 loopback, accepts no dataset inputs and returns a constant payload. Port validation and bind failures produce fixed errors without supplied values. The process logs its successful local listening address. HTTP read, write and idle timeouts limit connection lifetimes. It has no identity or access enforcement and is unsuitable for user data.

The controls and review scenarios below are proposed. Resolve [O02](DECISIONS.md) before enabling protected operations.

## Trust boundaries

Treat browsers, clients, filenames, dataset contents, graph definitions, broker messages and restored artifacts as untrusted inputs. Protect dataset contents, derived summaries, credentials, execution capacity and lineage integrity. Model accidental disclosure between projects as well as deliberate abuse.

| Boundary | Required design outcome | Negative test |
| --- | --- | --- |
| Client to API | Resolve identity server-side, deny by default and check action plus resource scope for every read and write | Substitute another workspace's IDs in nested graph inputs, search, pagination, retry, cancellation and downloads |
| Upload to staging | Stream into private storage under generated keys. Bound bytes, rows, columns, field length and expansion. Validate actual format and encoding. | Submit path-like names, malformed quotes, giant fields, mismatched types and interrupted streams |
| Graph to engine | Compile only allowlisted typed operations. Bind values, validate identifiers, disable unneeded file, extension and network access | Try unexpected operation types, unauthorized paths, excessive fan-out and joins beyond budget |
| Queue to worker | Accept minimal references. Reload scope, eligibility, current attempt and cancellation state from durable records | Replay a completed message, revoke access during a run and deliver a stale lease |
| Storage to browser | Authorize the selected version and artifact. Escape displayed values. Deliver safe filenames and download headers | Render markup as text, attempt a guessed artifact ID and check a spreadsheet formula payload |
| Runtime to telemetry | Emit allowlisted operational metadata. Exclude credentials, raw cells, request bodies, file contents and sensitive parameters | Search errors, traces, logs and metric labels for synthetic canaries |

## Access and secrets

Propose reader, editor and administrator capabilities with explicit project membership rules. Separate ability to view, export, run, modify and manage access. Resolve overlapping roles, revocation semantics and service identities before implementing. Use isolated credentials for migration, API and worker duties. Restrict storage and broker permissions by operation.

If browser sessions use cookies, require secure transport, HttpOnly, appropriate SameSite behavior, expiration, rotation and CSRF protection for state changes. Limit cross-origin access to configured origins. If API credentials are introduced, scope, expire, rotate and revoke them. Keep secrets out of source, bundled browser configuration, command output and fixtures. Evaluate OpenBao or Vault for deployment-time delivery. Document recovery and rotation procedures before release.

## Data handling and abuse controls

- Apply per-principal and workspace quotas for submissions, preview size, retained storage and concurrent work. Bound parser memory, CPU, temporary disk, decompression and execution time. Isolate worker scratch space and restrict outbound connectivity.
- Separate lossless machine export from spreadsheet-safe export. In spreadsheet mode handle formula prefixes including leading whitespace and control characters. Test the target reader and describe any value changes before download.
- Define retention for uploads, staged outputs, published versions, backups, audit events and diagnostics. Propagate deletion decisions to derived data and caches according to the selected policy. Review links from retained lineage before collecting bytes.
- Audit access changes, publication, export and deletion with actor, scoped resource ID, time, outcome and request ID. Protect audit records from ordinary modification. On suspected disclosure, limit access, preserve sanitized evidence, rotate affected credentials and verify containment with denial tests.

For each sensitive change, identify new trust crossings, verify the negative case with synthetic data and record remaining risks. A written control alone does not demonstrate enforcement.
