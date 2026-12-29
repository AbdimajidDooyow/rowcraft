# Project progress

## 2026-12-29 · Phase 07 complete · Multi-input processing and comparison

[D013](DECISIONS.md) delivers F10 and multi-parent F09. Revisions can bind two named immutable versions. The combination node supports inner and left joins, mapped unions and keyed comparison, with optional cleaning steps before or after it. Both examples and run bindings are validated for project scope and schema. The browser exposes comparison counts and links to both exact parents, the run and its revision.

The shared [verification suite](TESTING.md#multi-input-verification) passed on Windows x64 with Go 1.27.5, LLVM-MinGW, Node 22.14.0, Docker Desktop and Chrome. `CI=true node scripts/dev.mjs check` covered the locked build, formatting, module checks, vet, PostgreSQL, RabbitMQ and Redis integration, worker restart, Chrome and the race detector. The fixture verified one added, one removed, one changed and one unchanged row and a matching historical replay checksum. Tests covered missing and duplicate keys, incompatible schemas, foreign bindings, rollback and a join exceeding its cardinality budget. The Chrome editor was inspected at 360 and 1200 pixels. `npm audit`, `govulncheck ./...` and `actionlint` passed. Hosted results are tracked by the [Verify workflow](https://github.com/AbdimajidDooyow/rowcraft/actions/workflows/ci.yml).

Migration 007 was rehearsed on a network-disabled restore before upgrading the retained local catalog. A restricted-role run published three typed rows with both exact parents and a matching checksum. The exercise project was removed. The original project and 11 version identities and checksums matched before and after with zero checksum mismatches. The local API, worker and studio are running.

A graph has two slots, one binary operation, up to sixteen total operations and a single published output. The 4 MiB bounds apply to each encoded input and output. The combination budget is 50,000 rows, 400,000 cells and 128 columns. Phase 08 is unstarted.

## 2026-12-29 · Phase 06 complete · Reusable visual pipelines

[D012](DECISIONS.md) completes O05. Delivered F07 and the pipeline portions of F08, F09, Q05 and Q07. The editor supports pointer and keyboard connections, operation configuration, undo, revision history and named bindings. The server checks graph and schema compatibility before dispatch. Runs use the existing cleaning engine and durable workers. Each attempt records its node, and successful runs append one immutable version linked to the pinned input, revision and parameters.

**Verification.** On Windows x64 with Go 1.27.5, LLVM-MinGW, Node 22.14.0, Chrome and Docker Desktop, `CI=true node scripts/dev.mjs check` passed. This covered the locked install, TypeScript and production builds, formatting, Go modules, vet, PostgreSQL and broker integration, worker restart, Chrome and the race detector. The [pipeline checks](TESTING.md#pipeline-verification) exercised invalid ports, cycles, missing bindings, workspace isolation, concurrent saves, cancellation and stale attempts. Chrome exercised pointer wiring and layout, keyboard-only creation and recovery, input rebinding, lineage, lost submission responses and historical replay with a matching checksum. Inspected the editor at 360 and 1200 pixels. `npm audit`, `govulncheck ./...` and `actionlint` passed. Hosted results are tracked by the [Verify workflow](https://github.com/AbdimajidDooyow/rowcraft/actions/workflows/ci.yml).

Rehearsed migration 006 on a network-disabled restore before upgrading the local catalog. A restricted-role run in a temporary project published the expected typed rows and recorded the final node, input and revision. Removed only the temporary project. The original project, 11 dataset versions and their ordered identities and checksums matched before and after with zero checksum mismatches.

Hosted Chrome caught races while opening output lineage and returning to an input. Both paths now wait for the catalog refresh before exposing dataset actions. Browser checks wait for the selected version and for the conflicting save response before checking draft preservation. The canvas retains node measurements across run polling and editor updates.

**Limits.** A graph has one named input, 1–16 transforms and one output. Rebinding requires the same ordered column names and types. The input and encoded output retain their 4 MiB ceilings. Retries restart at input and retain prior attempts. Intermediate results are held in memory. Phase 07 is unstarted.

## 2026-12-28 · Phase 05 complete · Transformations and recommendations

[D011](DECISIONS.md) resolves the operation portion of O05. Delivered F05, F06 and the single-input portions of F09 and Q07. The [cleaning contract](API.md#cleaning) covers eight ordered operations, four local recommendation rules, evidence, sampled draft review and durable execution. A successful job appends one checksummed typed version linked to its exact parent, run and parameters. Editors can cancel, reload and replay. Existing profiles, imports and historical versions remain accessible.

**Verification.** On Windows x64 with Go 1.27.5, LLVM-MinGW, Node 22.14.0, Chrome and Docker Desktop, CI=true node scripts/dev.mjs check passed in an isolated copy. Confirmed the application and script files matched the workspace. Locked install, type check, both builds, formatting, module checks, vet, all Go packages, browser, worker interruption and race checks passed. Disposable test services were removed. [Cleaning checks](TESTING.md#cleaning-walkthrough) cover known typed outputs and exact counts, invalid casts under both policies, null and numeric duplicate keys, permission denial, canceled and expired publication, original bytes, empty output, scoped lineage and replay. The five-row fixture rejects two invalid casts, removes one repeated ID and one null, and replays to the same typed row and checksum.

Backed up the persistent database, restored it in an isolated network-disabled PostgreSQL container and rehearsed 005. Applied the migration and grants locally. The restricted-role Chrome walkthrough at 360 and 1200 pixels exercised dismissal and acceptance on separate drafts, step editing, delayed preview, lost response, execution and replay. Both published versions had two rows and matching checksums. Removed only the exercise projects. The original project and version counts and identity/checksum summary matched afterward with zero hash mismatches. The first hosted Chrome run timed out on a page-wide idle wait. Both response ordering checks now wait for the held response and rendering explicitly. The [Verify workflow](https://github.com/AbdimajidDooyow/rowcraft/actions/workflows/ci.yml) records hosted results per push.

**Limits.** Input and encoded output each have a 4 MiB ceiling. Plans are limited to 16 steps. Drafts are in memory on the selected version. Previews evaluate the first 100 inputs. Full counts come from the worker. No separate rejected-row artifact. Phase 06 is unstarted. Its portion of O05 remains open.

## 2026-12-28 · Phase 04 complete · Durable execution and profiling

[D010](DECISIONS.md) resolves O04. Delivered F04 and the single-workload portions of F08, Q02–Q05. The [profile API](API.md#quality-profiles) and keyboard studio bind a full scan to an immutable CSV version. PostgreSQL owns fenced attempts, cancellation, outbox and publication. Independent Go consumers use RabbitMQ for confirmed delivery, Redis for temporary progress and DuckDB for exact counts. The import ceiling remains 4 MiB.

**Verification.** On Windows x64 with Go 1.27.5, LLVM-MinGW, Chrome, Node 22.14.0 and Docker Desktop, `CI=true node scripts/dev.mjs check` passed from a clean Git index copy. Both builds, locked installs, module checks, formatting, vet, Go tests, browser checks and race tests passed. The [fault tests](TESTING.md#profile-verification) exercised the full interruption matrix, duplicate messages, real process kills, permission changes, cancellation of blocked reads, concurrent claims and engine exhaustion. All four restart requests terminated with three published results, one resource failure and two expired attempts. The disposable stacks were removed. `actionlint`, `npm audit` and `govulncheck ./...` passed. Hosted results are available in the [Verify workflow](https://github.com/AbdimajidDooyow/rowcraft/actions/workflows/ci.yml).

Backed up the persistent catalog before migration. The original project and version counts, version identity and checksum summary matched after setup and after restoring the backup into a network-disabled PostgreSQL 17 container and applying 004. No source hash mismatches. A restricted-role Chrome walkthrough at 360 and 1200 pixels confirmed statistics and keyboard selection. With RabbitMQ and Redis stopped, the API accepted a job, canceled it and accepted a fresh run. Restarting RabbitMQ let it finish while Redis remained offline. Restored all services and removed only the exercise projects.

**Limits.** Full scans of bounded sources only. The local worker has two slots, engine limits and a soft Go memory budget. No hard host RSS guarantee, large-file benchmark, external artifact storage or multi-node execution is claimed. No transformations or recommendations. Phase 05 remains unstarted. Resolve O05 when assigned.

## 2026-12-28 · Phase 03 complete · Import and exploration

[D009](DECISIONS.md) resolves O03. Implemented F02 and F03 for bounded UTF-8 CSV, F09 for immutable source history, and the keyboard import and preview path of Q05. The [studio walkthrough](TESTING.md#manual-csv-walkthrough) covers the import form, validation, sample, sorting, filters, paging, replacement and old-version retrieval. The [contract](API.md#csv-import-and-exploration) defines limits, null handling and retry behavior.

**Verification.** On Windows with Docker Desktop and PostgreSQL 17.12, `CI=true node scripts/dev.mjs check` passed in a clean copy with Chrome and the race detector enabled. This covered migration from a populated project, original bytes, malformed records, size and shape limits, interrupted uploads, concurrent retries, workspace and role denials, integrity checks and cascade cleanup. Chrome exercised keyboard selection, a lost response after commit, tied values across three pages, filtering, drag-and-drop replacement and both versions. Desktop and narrow layouts were inspected. actionlint, npm audit and govulncheck passed.

A separate PostgreSQL dump and restore preserved the exact source bytes, preview results and reader denial. The existing local catalog was backed up before applying 003. Existing project, workspace and principal records matched before and after migration. The running Vite and Go processes passed the walkthrough with the restricted database role in a temporary project. Only that exercise project was removed.

**Limits.** Files are inspected and sent again for confirmation. A retry restarts transfer and reuses the same submission key while the form remains open. A reload requires signing back in and checking version history. Each page verifies and parses the bounded source again. There is no chunk resume, profiling, background execution, bulk object storage or derived lineage. Next is [Phase 04](ROADMAP.md), beginning with O04 when assigned.

## 2026-12-27 · Phase 02 follow-up · Persistent local development

[D008](DECISIONS.md) adds Docker Compose for PostgreSQL 17 and separates the persistent catalog from verification databases. See [setup](../README.md) and [operations](DEPLOYMENT.md). No additional product capabilities or later-phase services were added.

On Docker Desktop for Windows, setup applied both migrations and provisioned the developer workspace. A project created through the restricted API retained its ID, name and revision across restart, forced container recreation and repeated setup. The probe was removed. A live Chrome check exercised sign-in, creation, rename, deletion and sign-out through Vite. The private file access check returned 403.

With race detection enabled, `node scripts/dev.mjs check` passed builds, migration and access tests, browser tests and Go race checks. The test container and network were removed. The helper refused the persistent database before creating a schema, and a clean setup without the original passwords refused to initialize over the existing volume. Workflow lint, npm audit and govulncheck passed. Hosted verification is linked from the [workflow history](https://github.com/AbdimajidDooyow/rowcraft/actions/workflows/ci.yml).

Phase 03 remains unstarted. Resolve O03 before file storage or imports.

## 2026-12-27 · Phase 02 complete · Access and metadata foundation

**Delivered scope.** [D006 and D007](DECISIONS.md) resolve O02 and select persistence and testing conventions. Added transactional PostgreSQL migrations, operator provisioning and rotation, revocable sessions, workspace discovery and scoped project management. The React studio handles reader permissions and explicit conflict recovery. This demonstrates F01, Q03 and Q04 for projects and sessions only.

**Local evidence.** Windows x64, PostgreSQL 17.12, Go 1.27.5, Chrome, Node.js 22.14.0 and npm 10.9.2. With a disposable database, `CI=true bash scripts/check.sh` passed both builds, type checking, formatting, module checks, vet, browser interactions, integration and race tests. Empty installation, populated upgrade, repeated migration and forced rollback passed. Ten additional race-detector runs of TestAccess each produced one successful edit and one 412. Two browser sessions demonstrated preservation and explicit resubmission of the losing draft.

The compiled operator and API binaries passed migration, user creation, grant, sign-in, list, logout, rotation, shutdown and credential log checks. actionlint, npm audit and govulncheck passed. Hosted verification is recorded by the [Verify workflow](https://github.com/AbdimajidDooyow/rowcraft/actions/workflows/ci.yml) for the pushed commit.

**Limits and next work.** Trusted loopback only. Provisioning and grants are local operator commands. Session tokens do not survive page reload in the client. No datasets, imports, processing workers or deployment infrastructure. [Phase 03](ROADMAP.md) is unstarted. Resolve O03 before implementing file storage or import.

## 2026-12-27 · Phase 01 complete · API foundation and automated checks

**Delivered scope.** The [API process](../backend/cmd/api/main.go) serves the [OpenAPI health contract](../backend/openapi.json) on loopback with bounded startup, HTTP timeouts and graceful shutdown. [D005](DECISIONS.md) resolves O01. The [workflow](../.github/workflows/ci.yml) calls the same [verification script](../scripts/check.sh) used locally. This covers the process-level configuration redaction case of Q04 only. There is no product API, persistence, authentication or worker.

### Verification record

- On Windows x64 with Go 1.27.5, Node.js 22.14.0 and npm 10.9.2, ran `CI=true bash scripts/check.sh` against a clean 42-file checkout made with a temporary Git index. Formatting, module tidiness and verification, Go build, vet, uncached tests, race tests, locked npm install, TypeScript and Vite build all passed.
- `go test -v -count=1 ./...` passed three top-level tests covering seven invalid ports, an occupied port and the HTTP lifecycle. The live ephemeral listener returned 200 with the exact JSON contract, 404 for an unknown path and 405 for POST. Cancellation stopped the listener within five seconds. `go test -race -count=20 ./cmd/api` passed using temporary LLVM-MinGW.
- The compiled executable returned 200 and exited with code 0 about 7 ms after a Windows Ctrl+Break signal. An invalid configuration exited 1 without logging the canary or starting the listener.
- Replacing the example with `{"healthy":true}` only in the disposable checkout made the shared script exit 1 with the expected schema diagnostic. The source contract remains intact. The check is specific to this constant response.
- Local actionlint 1.7.12 passed. Action inputs were checked against the pinned revisions. GitHub-hosted execution and Linux signal behavior were not exercised. Nothing was published.

### Next work

[Phase 02](ROADMAP.md) is unstarted. Resolve O02 with the access model and a cross-workspace threat review before introducing metadata storage or protected operations.

## 2026-12-27 · Phase 00 follow-up

Verified the permanent Windows Go 1.27.5 installation on the machine PATH against the matching executable from the checksum-verified distribution. Removed the redundant user copy. Reviewed all 36 baseline files for sensitive material and generated outputs, checked npm registry and integrity fields and ran `git diff --cached --check`. Created the local root commit `32b6d4a` on main.

## 2026-12-27 · Phase 00 complete · Repository initialization

**Delivered scope.** Local Git repository on main, shared editor and ignore rules, MIT license and [development commands](../README.md). The frontend mounts a Rowcraft heading using React, TypeScript and Vite. The backend contains a local Go module and a package declaration with no runtime behavior. Twelve topic documents, [project instructions](../AGENTS.md), two scoped instruction files and nine local skills provide the session handoff.

**Outside this phase.** There are no product features, API endpoints, database schemas, authentication, workers, infrastructure, CI jobs, application test suites or active integrations. The target designs and future acceptance checks are plans. No F or Q requirement is claimed complete.

### Verification record

- Windows x64, Node.js 22.14.0 and npm 10.9.2. In frontend, `npm ci` and `npm run build` passed, including TypeScript checking and production bundling.
- Go 1.27.5 from a checksum-verified temporary toolchain. In backend, `go list -m all` returned only rowcraft. Formatting, `go mod tidy -diff`, `go mod verify`, `go test ./...` and `go vet ./...` passed. The package contains no test files.
- The repository inventory matched 36 intended files. All 119 local Markdown links resolved with exact case. The bundled Codex skill validator passed for all nine skills and their names matched their folders.
- `git check-ignore --no-index` matched 15 ignored and 16 retained examples. The built HTML referenced a generated JavaScript bundle containing the Rowcraft heading. No interactive browser test was run. See [Testing](TESTING.md) for what to repeat after changes.

### Next work

[Phase 01](ROADMAP.md) is recommended and has not started. Resolve [O01](DECISIONS.md) and agree on the minimal process health contract and verification toolchain. The local Go import path should be revisited before publishing packages. Go must be available on the developer's path to use the README commands.

For subsequent entries, prepend the date, phase and status. Identify affected requirements and delivered behavior, link material decisions, record exact verification and gaps, and name the next unresolved item. Retain earlier evidence as history.
