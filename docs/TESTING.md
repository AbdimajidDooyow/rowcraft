# Verification strategy

## Current baseline

From the repository root, run the frontend and backend sequences in [README](../README.md). The production build includes strict TypeScript checking. Inspect the generated entry point and verify the visible Rowcraft heading when rendering changes. The empty Go package should compile and vet cleanly. A report of no test files is expected in Phase 00. There is no CI or application test suite yet.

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
