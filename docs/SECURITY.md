# Security model

## Current local boundary

For [Compose development](DEPLOYMENT.md), setup creates independent random 32-byte passwords for PostgreSQL administration, API, worker, broker and cache. It saves the developer key separately in the ignored .local directory. On creation the helper restricts the directory to the current Windows user and SYSTEM or uses mode 0700 on Unix. Check permissions yourself if supplying an existing directory. Compose mounts the database secrets into PostgreSQL. The operator connection is for migrations and account administration. Host processes and Docker administrators remain trusted. Do not expose the listener, share the files or publish resolved environment dumps.

[D006](DECISIONS.md) defines the initial trust and retention model. Only run the API and Vite on trusted loopback. The operator controls database access and is responsible for distributing keys outside logs and shell history. Operators should capture the one-time key output privately. Rotate a suspected exposed key immediately and verify previous sessions fail. The public process probe exposes no workspace information.

Sign-in uses an independently generated 32-byte random key. The server creates a fresh 32-byte random session token on each successful exchange. SHA-256 digests stored in PostgreSQL are for high-entropy random values only. Never reuse this mechanism for user-chosen passwords. The server checks expiration and revocation on protected data operations. Logout removes only the submitted session. Credential rotation serializes against key exchange, updates the key and removes all sessions together.

The client sends explicit bearer authorization with cookies omitted and redirects disabled. It does not persist the token in Web Storage. The API offers no cross-origin access. Ordinary JSON bodies are capped at 4 KiB, cleaning plans at 64 KiB and CSV uploads at 4 MiB, application responses use no-store, and application failures expose a fixed code and request ID. Do not log request bodies, authorization headers or database connection strings.

### Threat review

| Risk | Current control and limits |
| --- | --- |
| A user substitutes a workspace or project ID | Server joins memberships for discovery and scopes every project query to the authorized workspace. Foreign IDs return 404. |
| An editor keeps a stale tab after losing access | The next operation checks the live grant, without trusting the selected role in React. An authorized in-flight write can finish before revocation commits. Previously displayed data cannot be recalled. |
| An edit silently overwrites another | The server compares the revision while holding the row lock. A 412 preserves the browser draft for explicit review. |
| A session token is copied | A stolen bearer can be replayed until expiry or revocation. Sign out before closing. Refresh only clears the in-memory copy. The studio renders names as React text. |

### Local CSV boundary

Treat all uploads as untrusted. Only an owner or editor may inspect or submit. Reject missing, inactive or out-of-scope credentials, validate the display filename and never open it as a path. The API accepts bounded, uncompressed UTF-8 CSV. It does not evaluate formulas, execute code or fetch URLs. React uses text rendering. Validation failures identify a rule and physical line where possible without reflecting fields. Keep source names, bodies, filters, samples and authorization headers out of diagnostics.

Reader access is resolved on every list and version request. The project and workspace must match even for a known dataset UUID. Confirmed bytes are checked on write and on preview. If verification fails, stop relying on the affected version and restore an independently verified backup into isolation. Checksums detect corruption and do not establish trust against a privileged operator. Protect the volume and backups as private data.

This release does not provide public hosting, login throttling, centralized auditing or hardened tenant isolation from the database operator. Resolve those requirements and transport security before expanding the trust boundary.

### Cleaning data

Treat plan literals, column names, recommendation examples, checksums and previews as dataset contents. Keep them out of URLs, logs, broker payloads, Redis and client storage. Authorized readers can see submitted plans. Never use literals for secrets. The server validates operation kinds, parameters, typed literals, column bindings and expansion limits. It passes values through typed operators and fixed DuckDB queries only. Denials and validation errors omit cell values. A step number may be returned for correction.

The trusted worker now has insert access to the immutable version table and may advance project revisions. Compromise of its database login could fabricate new records. Restrict it to the local operator environment. Version and job scope constraints, immutable existing bytes, live authorization and the lease check protect normal publication. See the [negative tests](TESTING.md#cleaning-walkthrough).

### Pipeline boundary

Treat graph names, example schemas, operation literals and bindings as private project data. Authorize list, revision fetch, save, nested example and execution input in the same workspace and project. Readers cannot save, start or cancel. Validate graph bodies within 64 KiB and reject invalid kinds, missing nodes, duplicate IDs, cycles, extra edges, incompatible table ports, unsupported operations and schema drift before admission. Neither client geometry nor a client-supplied plan determines the execution order. The server recompiles the saved graph under the project lock. The only new broker work uses the existing job identifier and trust boundary. The API cannot overwrite revisions. A worker updates only the current attempt position while executing a pipeline.

### Worker trust boundary

The API and worker have separate PostgreSQL logins. Both are trusted services. PostgreSQL locking reads require column update permission on membership role. Protect those credentials accordingly. The worker receives no sign-in key or session grants. The local bootstrap RabbitMQ user controls this dedicated broker. Bind broker and Redis only to loopback. Exclude local credentials, generated archives, database backups, AMQP bodies and Redis URLs from diagnostics. Use a separate broker identity and restricted vhost before shared hosting.

Messages contain one opaque UUID with a versioned type. No source, credentials or SQL travel through the queue. The worker checks ownership or editor membership before loading data and again under lock at publication. A removed grant fences results. Signing out revokes the session while previously submitted authorized work can continue. The API scopes reads, cancellation and progress to the selected version. Redis retains no data values. Its keys combine globally unique job ID and attempt.

The CLI receives fixed statements on stdin with allowlisted memory settings and base64-encoded lists. It skips init scripts, disables external access, automatic extension installation and loading, locks configuration and disables spill. Neither SQL nor stderr enters logs. A job can occupy one process slot until its deadline. DuckDB budgets constrain engine allocations, not total native memory. Isolate the host from untrusted tenants. Apply external CPU and memory controls before expanding this profile.

The additional controls and review scenarios below are proposals for future capabilities.

Both multi-input example and run bindings resolve in the authorized project before admission. Foreign IDs produce 404 and no dispatch intent. Workers load the sources using the scoped pins and active attempt. Missing keys, repeated keys under the reject policy and oversized combinations expose only safe outcome codes. A client can follow both lineage parents after catalog authorization.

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
