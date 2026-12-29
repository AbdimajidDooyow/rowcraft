# Verification strategy

## Current baseline

For the complete Docker-backed suite, run `node scripts/dev.mjs check`. It starts postgres-test, rabbit-test and redis-test in a unique Compose project with disposable credentials, random loopback ports, tmpfs and a separate network. It installs the verified DuckDB CLI and passes test URLs to the shared script. The wrapper tears down the test project on completion or failure. If forcibly interrupted, identify only the matching rowcraft-check project with `docker compose ls` and remove it with `docker compose -p PROJECT --profile test down`.

Run `bash scripts/check.sh` from the repository root using the [documented toolchain](../README.md). The [verification script](../scripts/check.sh) checks formatting, `go mod tidy -diff`, module integrity, the API build, vet and uncached Go tests. It runs the race detector when cgo is enabled and fails in CI if cgo is disabled. Use a compatible C compiler for race checks, such as LLVM-MinGW with `CC=clang` and `CGO_ENABLED=1` on Windows. Ordinary API builds have no C dependency.

The same script runs `npm ci --no-audit --no-fund` and `npm run build`, which includes strict TypeScript checking. It writes ignored outputs under backend/bin and frontend/dist.

### Access and metadata gate

For direct Bash or Go checks, set `ROWCRAFT_TEST_DATABASE_URL` to a disposable PostgreSQL 17 database URL with schema creation privileges. The [test helper](../backend/internal/testdb/testdb.go) checks the actual database name and refuses rowcraft_dev before creating any schema. It creates a random schema per test and drops only that schema at cleanup. Always provide a separate test instance, including when using custom database names. CI requires a test database. Without the URL the direct Bash script reports skipped integration coverage.

- Run `bash scripts/check.sh` with Chrome installed. The built studio runs against a temporary Go HTTP test server. [Browser checks](../frontend/test/projects.mjs) cover keyboard sign-in, workspace selection, reader controls, two viewport widths, a stale edit with draft retention, deletion and sign-out.
- From backend run `go test -v -count=1 ./internal/...` for migrations, constraints, authorization and response schemas. Test empty installation, upgrade after provisioning users and memberships, repeated migration and rollback after an intentional table collision. The API tests cover guessed IDs, reader denials, stale writes, role changes, session expiry, sign-out and key rotation.
- Run `go test -race -count=10 -run TestAccess ./internal/httpapi` to repeat competing edits and check that exactly one returns 200, the other returns 412 and the revision advances once.
- For dependency changes run `npm audit` from frontend and `govulncheck ./...` from backend. Inspect the staged diff for credentials and test data. When changing operator commands, smoke-test the compiled binaries with disposable credentials and inspect log output for leaks.

### Multi-input verification

Use the shared [baseline](../backend/internal/studio/testdata/comparison/before.csv) and [current](../backend/internal/studio/testdata/comparison/after.csv) files. The expected categories in output order are unchanged for 01, changed for 02, removed for 03 and added for 04. The equivalent decimal spellings for 01 must compare equal. The baseline and current columns have different orders.

1. In a temporary project, import current and baseline. Open **Pipelines**, choose **New pipeline**, enter a name and choose **+ Combine inputs**. Bind the baseline to Source and the current file to Reference. Select **Compare by key** and add the pair `id → id`. Save and run. Check the four counts, each one, and the preview rows. Use keyboard controls for the operation, pair and binding controls.
2. Rebind Reference to the baseline and check the ordered-schema warning and disabled run button. Restore the original binding. Edit the combination to **Join**, recreate the id pair and save a new revision. Run the inner join and expect two rows. Open source details and follow both immutable parents. A left join adds the baseline-only row with null right fields.
3. Change the operation to **Union** and map the three columns by name. Expect six rows in source order with the baseline columns first in their original order. Reopen the original comparison revision and confirm a replay produces the same checksum.
4. Bind a file containing 300 copies of the same padded text ID to both slots of a new join. Allow repeated keys and run. Expect the cardinality warning at the join node, a recovery button and no published version. Under the reject policy expect a duplicate-key failure. Comparison rejects null, empty and repeated keys.

`node scripts/dev.mjs check` includes the [operator and migration tests](../backend/internal/studio/multi_test.go) and [Chrome flow](../frontend/test/multi-input.mjs). The store checks foreign example and run bindings before admission, schema mismatches, matching request replay, changed pins, scoped lineage, replay fencing and upgrade from 006. Chrome runs the fixture through the broker, inspects both parents and confirms that the oversized join leaves the version list unchanged. Use the isolated [007 upgrade rehearsal](DEPLOYMENT.md#phase-07-upgrade) before updating a retained local catalog.

### Manual CSV walkthrough

1. Start the [local studio](../README.md), sign in with the developer key, and create a **new** project for this exercise. Open datasets. Save the block below as UTF-8 `orders.csv`.

```csv
order_id,region,amount,note
0012,North,10.50,"First line
Second line"
0013,West,2.00,\N
0014,North,2.00,""
0015,East,4.75,"Box, blue"
0016,West,3.00,Ready
0017,North,3.00,Ready
0018,East,3.00,Ready
0019,West,3.00,Ready
0020,East,3.00,Ready
0021,North,3.00,Ready
0022,East,3.00,Ready
0023,West,3.00,Ready
```

2. Tab to **Choose file**, press Enter and select the CSV. Activate **Inspect CSV**. Expect 12 rows, four columns, a five-row sample, text IDs and decimal amounts. Cancel once and confirm no dataset appeared. Repeat and confirm import.
3. Check that 0012 retains both zeros, the first note has a line break, the next two notes show Null and Empty, and Box, blue occupies one cell. Inspect the filename and checksum in Source details. Optionally compare with `Get-FileHash .\orders.csv -Algorithm SHA256`.
4. Sort amount ascending. The tied 2.00 entries retain their source order. Then sort region ascending. With ten rows per page, use Next and Previous and check that the West ties span pages without repeats. Filter by North and expect four records. Reset.
5. Save another copy with 10.50 changed to 12.50 and append `0024,East,9.99,Added`. Use **Replace CSV**, drop that copy, inspect and save. Switch between versions. Expect v1 with 12 rows and v2 with 13. Select v1 again to verify the original amount.
6. Try a copy missing the last field on line 2 of a simple two-line CSV. Expect a line-specific message and no extra version. Try a file over 4 MiB. To exercise retry, go offline in the browser after inspection, confirm, reconnect and confirm the unchanged form again. Check the version list before resubmitting after a reload.
7. A reader should see versions without import controls. Delete only the exercise project if cleanup is desired. The confirmation covers all its versions.

### Automated CSV gate

Run `node scripts/dev.mjs check`. The [browser flow](../frontend/test/datasets.mjs) simulates a dropped acknowledgement after the server committed and retries the same form. It checks keyboard operation, invalid rows, ties across three pages, filtering, drag-and-drop replacement, version switching and narrow layouts. Store and HTTP tests verify limits, cross-scope access, reader denial, transactional cleanup, schema checks and exact original bytes. Use a disposable database to repeat the [restore drill](DEPLOYMENT.md).

### Process health gate

- From backend, run `go test -v -count=1 ./cmd/api`. The tests bind a real ephemeral IPv4 loopback port, check the HTTP status, media type and exact JSON value against [OpenAPI](../backend/openapi.json), exercise 404 and 405 responses and require the listener to stop within five seconds of cancellation.
- The startup tests cover missing digits, signs, excess digits, whitespace, overflow, a synthetic canary and a port already in use. Invalid ports must produce no listener and a fixed diagnostic. When changing signal handling, also exercise the compiled program with Ctrl+C or SIGTERM on a supported host.
- For a negative control, use a disposable checkout. Change only the 200 JSON example for GET /healthz to `{"healthy":true}`. Run the same script. Expect a nonzero exit with `health example violates the schema`. Discard the modified copy. A passing unmodified run and a failing mutation together demonstrate the gate.

For repository changes, inspect untracked files as well as diffs. Check relative Markdown links with case-sensitive paths, skill folder and metadata agreement, line endings and Git ignore behavior. Test both ignored and retained examples, including a nested environment file, an example environment file, the lockfile and local skills.

## Test levels to introduce with behavior

| Level | Primary checks |
| --- | --- |
| Unit | Table-driven Go tests for parsing, graph validation, transitions, retry classification and authorization. TypeScript tests for editor commands, selection and state transitions. |
| Component | Render controls by accessible name. Exercise keyboard workflows, slow or reordered responses, denial, errors, cancellation and recovery. |
| Contract | Validate OpenAPI examples, response codes, precision, pagination and generated client compatibility against the actual API. |
| Integration | Use isolated instances of the selected database, storage and broker. Apply real migrations. Check concurrent writes, recovery and access isolation with separate principals. |
| End to end | Drive the [reference journey](PRODUCT.md) with a second input version. Assert exported totals, lineage, revision preservation and the ability to resume after a failed step. |
| Operational | Test cold install, supported upgrade, rollback or forward repair, backup restore, limits, graceful shutdown and telemetry redaction. |

Add a failing regression test before a defect fix when feasible. Run Go race checks for concurrent code on a supported toolchain. Fuzz parsers and plan validators with bounded inputs. Prefer controlled clocks, deterministic seeds and explicit synchronization to sleeps. Keep synthetic fixtures small. Generate large inputs on demand outside source control.

## Shared correctness examples

- Orders with IDs 001, 002, 003 and amounts 10.00, null, 12.50 should preserve the IDs as text. A sum ignoring nulls is 22.50. Counting all orders gives three and counting present amounts gives two.
- Compare keys 1, 2, 3 with 2, 3, 4. Change the value for key 2 only. Expect one addition, one removal, one change and one unchanged record. Repeat with duplicate keys and verify the stated ambiguity policy.
- Add a quoted newline, invalid date, Unicode header, empty field and formula-like cell. Assert explicit parsing policy and both machine and spreadsheet export behavior. Compare typed values rather than relying solely on rendered snapshots.

## Profile verification

Use `CI=true node scripts/dev.mjs check` with the [prerequisites](../README.md). The wrapper is required for full coverage. Standalone Go runs without the test database, broker, cache, DuckDB CLI and process flags skip environment-dependent tests. The process test kills only its own compiled binaries. Use disposable services exclusively.

- [TestProfile](../backend/internal/studio/profile_test.go) exercises null markers, empty and repeated values, padded IDs, Unicode, an invalid date, CLI-like strings, numeric outliers and real memory exhaustion. It compares a 1 MB budget with the default 128 MB and prohibits spill.
- [TestExecution](../backend/internal/studio/execution_test.go) upgrades a populated 003 database and checks the matrix below. It advances database deadlines explicitly, stages in memory, races cancellation and finalization, checks renewed and expired leases, inspects attempt history and verifies project cleanup.
- [TestDelivery](../backend/internal/worker/delivery_test.go) interrupts the confirm path against a real broker, closes the cache, blocks both worker reads and cancels one. Inspect PostgreSQL lock waits before releasing the other. Repeat under the race detector.
- [TestRestart](../backend/internal/worker/restart_test.go) queues four jobs through the compiled API, blocks two active consumers and checks Redis isolation. Kill both processes, publish duplicates and a malformed envelope, expire leases and restart. At an 8 MB budget require three small successes, one large controlled failure, six attempts, two expired owners, dead letters and no due intents.
- [Chrome](../frontend/test/datasets.mjs) exercises keyboard controls, a lost acknowledgement, full coverage, counts, column detail and a delayed response during version switching. For manual verification open Quality profile on the 12-row walkthrough. Expect one null, one empty string, no duplicate rows and a maximum amount of 10.5. To check cancellation, stop the worker, submit, cancel, run again and restart the worker. Only the second request should publish.

## Cleaning walkthrough

Run the full wrapper as for profiles. [Operator tests](../backend/internal/studio/transform_test.go) compare typed values for each operation, including decimals, null keys, invalid dates, duplicate keys and a canceled context. [Publication tests](../backend/internal/studio/cleaning_test.go) upgrade populated 004, fence expired and canceled writers, replay and compare schema, values, checksum and row counts, publish an empty version and verify cascade cleanup. The [HTTP tests](../backend/internal/httpapi/datasets_test.go) check scope, reader restrictions, invalid plans, changed-key conflicts and canary redaction. The [browser test](../frontend/test/datasets.mjs) delays a draft response, loses a submission response and exercises both decisions, execution, lineage and replay.

1. In a temporary project import the CSV below. Open Transform. Dismiss the whitespace fix. Expect zero steps and no new version. Choose New draft, then accept the same fix. Expect one editable trim step.
2. Add a cast of x to decimal with invalid rows rejected. Deduplicate on id alone. Add a filter keeping x greater than 1.5. Review and run. The cast keeps three rows and rejects two. Deduplication removes one. The filter removes one null. Only 001 and 2.00 remain.
3. Inspect the saved version's source details. Open input v1 and verify its original checksum. Load run steps from Transform and run unchanged. Check the replay message, matching SHA-256 and distinct versions. Cancel another submission with the worker stopped and confirm no output appears. Restart the worker.

~~~csv
id,x
001, 2.00
001,1
002,invalid
003,\N
004,
~~~

## Pipeline verification

Use the full wrapper above. [Graph and admission tests](../backend/internal/studio/graph_test.go) cover traversal independent of node order, cycles, port direction, fan-out, schema incompatibility, upgrade from populated 005, concurrent saves, missing slots, duplicate submissions, expiry, stale progress, cancellation and project cleanup. [Contract checks](../backend/internal/httpapi/datasets_test.go) cover save and retry, invalid payloads, stale revisions, nested identifiers, reader and revoked access. Verify the job and outbox stay empty on rejected bindings.

The [Chrome walkthrough](../frontend/test/pipelines.mjs) follows the cleaning test. To repeat manually in a new project, import two versions with identical text columns.

1. Use Tab and Enter to open Pipelines and name the pipeline and input. Add a trim step. In Table input choose Disconnected and verify saving is disabled. Reconnect the source. Add Remove duplicates. Try feeding that step back into trim and check the cycle warning.
2. Save, reopen and run on both versions. Inspect each output's input and producing revision. Add a step and save again. Choose revision 1 and its original binding, then run and compare output SHA-256. A different schema disables Run. Check narrow and desktop views, port dragging, focus and a competing save.
3. For recovery, replace the CSV with one column named word containing 6000 copies of U+0250. Start a new pipeline with Derive column, uppercase and a new column named result. Expect a resource failure at the transform because the UTF-8 value grows from 12000 to 18000 bytes. Review failed node, choose Character count, save and run. The output contains 6000. Reopen revision 1 to see the retained failure.

## Failure injection

| Interrupt or compete at | Durable assertions after recovery |
| --- | --- |
| Two submissions with one key | One logical run and one dispatch intent. A changed payload conflicts. |
| Commit before dispatch, publish before outbox update | Eventually dispatched. Duplicates cannot create another output. |
| Lease expiry during execution | New owner can finish. Old owner cannot publish, even if it resumes. |
| Staged write before commit, commit before acknowledgement | No dangling visible version. One published binding and lineage set after replay. Unreferenced bytes become collectible. |
| Cancellation racing finalization | One consistent terminal outcome. No post-cancellation publication or runaway work. |

## Proposed scale gate

Generate a deterministic 2 GiB CSV with variable-width strings, numeric keys and nulls. Run a scan, filter and grouped sum with a 512 MiB worker memory limit, two CPU cores and 4 GiB scratch space. Repeat three times. Require correct counts and sums against an independent streaming calculation, no out-of-memory termination and no retained scratch files. Repeat under a deliberately insufficient disk quota and require a controlled error with no partial output.

Record revision, seed, tool versions, hardware, peak process memory, spill bytes, wall time and throughput. Establish a measured baseline before setting latency regression thresholds. For all gates, report exact commands, results, skipped checks and residual risk in [Progress](PROGRESS.md).
