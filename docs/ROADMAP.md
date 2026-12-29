# Delivery roadmap

Use [Progress](PROGRESS.md) for actual status and [Decisions](DECISIONS.md) for unresolved prerequisites. Future phases and gates are proposals for incremental delivery. Start a phase only when assigned.

## 00 · Repository foundation

- Initialize Git, a minimal React and TypeScript build and a dependency-free Go module. Verify clean install, production build, package compilation, vet and module integrity.
- Check 12 knowledge documents, three instruction scopes and nine local skills. Validate internal links, skill metadata and ignore coverage. Keep feature code, infrastructure and services absent.

## 01 · API foundation and automated checks

Resolve O01 (see [D005](DECISIONS.md)). Introduce a small Go API entry point with bounded startup and graceful shutdown, an OpenAPI contract for process health and repeatable local and CI checks. Keep this slice independent of persistence and workers.

- A clean checkout builds both applications. A test starts the API on an ephemeral port, validates the health response and content type against the contract and observes shutdown within five seconds.
- Malformed configuration fails before listening and does not expose values. An unknown route returns 404. CI runs the same checks and rejects a deliberately incompatible contract example.

## 02 · Access and metadata foundation

Resolve O02 (see [D006](DECISIONS.md)). Add the first PostgreSQL migrations, workspace and project access, identity boundary and corresponding minimal project UI. Covers F01, Q03 and Q04 in this slice.

- Apply migrations from empty storage and upgrade a populated fixture. Two principals in different scopes cannot access each other's resources by list or ID. A reader cannot write.
- Race two edits against one revision. Exactly one succeeds and the other receives a visible conflict. Verify sign-out or revocation behavior for the chosen identity mechanism.

## 03 · Import and exploration

Resolve O03 (see [D009](DECISIONS.md)). Deliver CSV import, immutable source versions, schema inspection and paged preview (F02, F03, F09, Q05). Begin with an explicit synchronous size limit until execution is available.

- Preserve multiline fields, leading zeros and null policy in the [test fixtures](TESTING.md). Page across tied values without duplicate or missing rows. Confirm one interrupted import exposes zero partial versions.
- Import a replacement and retrieve both original and new versions. Demonstrate keyboard-only import and preview. Reject unauthorized reads and over-limit inputs.

## 04 · Durable execution and profiling

Resolve O04 (see [D010](DECISIONS.md)). Introduce worker execution with profiling as its first workload. Move expensive imports onto the durable path as limits expand (F04, F08, Q02–Q04).

- Match known counts and label sampling. Complete the [failure injection matrix](TESTING.md) with durable assertions. Observe bounded retries, cancellation and recovery with one published profile per logical request.
- Restart both processes during a queued workload. Every accepted request reaches an explainable terminal state after recovery. Demonstrate that an oversized job cannot consume the entire queue's capacity.

## 05 · Transformations and recommendations

Define operation semantics under O05. Implement typed cleaning operations and evidence-based suggestions (F05, F06, F09, Q07).

- Cover each F06 operation with typed input and expected output. Demonstrate a null policy, invalid cast and duplicate-key case. Reconcile row counts and verify original checksums are unchanged.
- Dismiss and accept the same proposed fix on separate drafts. Only acceptance adds a step. Replay with pinned inputs and compare typed results.

## 06 · Reusable visual pipelines

Complete O05. Add graph editing, named inputs, revision history, validation, run monitoring and lineage (F07–F09, Q05, Q07).

- Save, reopen and execute a three-node or larger pipeline on two input versions. Trace each output to its exact inputs and revision. Rerun an older revision after editing a newer one.
- Reject cycles, incompatible ports and missing bindings before dispatch. Complete graph creation and recovery from a failed node with keyboard controls alone.

## 07 · Multi-input processing and comparison

Add joins, unions, keyed comparisons and multi-parent lineage (F10, F09).

- Verify all four diff categories against the [shared fixture](TESTING.md#multi-input-verification). Test missing and duplicate keys, incompatible schemas and a join exceeding its cardinality budget. No partial output survives a rejected plan.
- Traverse both parents of a published join. A foreign input binding is denied before execution.

## 08 · Analysis, visualization and export

Complete the studio journey with filters, grouped summaries, charts and safe downloads (F11, F12, Q04, Q05).

- Match chart, table and exported totals. Round-trip CSV and Parquet under documented type rules. Test spreadsheet safety and access revocation at download time.
- Exercise the [reference journey](PRODUCT.md) on two months of data. Include keyboard navigation, a failed run and a successful recovery.

## 09 · Scale and developer integration

Validate large-file processing and developer workflows (F13, Q02, Q03, Q07). Resolve performance targets in O06.

- Pass the three-run [scale gate](TESTING.md) and controlled exhaustion case. Record hardware, memory, spill and throughput.
- Use a contract-based Node.js client to submit, retry, poll, follow lineage and download a result. Verify one run for repeated keys and a conflict for changed inputs. Check compatibility with the prior supported contract.

## 10 · Self-hosting and release readiness

Resolve remaining O06 choices. Validate [deployment profiles](DEPLOYMENT.md), operations, security and recovery (Q01–Q07).

- Reproduce install and upgrade for each supported profile. Complete a disconnected core journey after installation. Review release dependencies and demonstrate secret rotation with no canary leaks.
- For Q06, complete a timed restore and interrupted-run replay within agreed recovery objectives. Verify all retained object checksums, scope restrictions and release rollback or repair. Publish evidence for each requirement or explicitly defer the release.
