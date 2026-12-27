# Product requirements

These are target behaviors. IDs are stable references for changes and tests. Scope comes from [Product](PRODUCT.md). Specific formats, thresholds and policies below are proposed acceptance baselines until decided in [Decisions](DECISIONS.md). See [Progress](PROGRESS.md) for delivery status.

## Functional outcomes

| ID | Capability | Acceptance example |
| --- | --- | --- |
| F01 | Isolate projects, datasets, revisions and results by access scope | A reader can preview an authorized version but cannot change it. A second workspace cannot read it by supplying its ID, via search or via a derived result. |
| F02 | Import structured files with explicit parse settings and validation | Start with UTF-8 CSV. Quoted commas and multiline fields survive. A declared string such as 0012 stays intact. A malformed record gives a safe location and reason. No partial dataset appears on abort. |
| F03 | Explore schemas and bounded, sortable, filterable previews | Paging a pinned version under a stable sort returns each matching row once, including ties. Users can distinguish nulls, empty strings and samples. |
| F04 | Profile columns and detect data quality problems | A known fixture produces exact row, null, distinct and duplicate counts plus type violations. Label approximate metrics, sample size and method. Identify anomalous ranges with the rule that fired. |
| F05 | Recommend explainable fixes | Show the affected column, evidence, expected impact and a bounded before/after preview for a suggested fix. Dismissing preserves the input. Acceptance creates an editable step. |
| F06 | Clean and transform data without overwriting sources | Select, rename, filter, trim, cast, handle missing values, deduplicate and derive columns. Specify null and invalid-value policy. Counts of kept, removed and rejected rows reconcile for each filter or cast. |
| F07 | Build reusable visual pipelines | Connect typed input, transform and output nodes. Detect incompatible ports, incomplete bindings and cycles before enqueue. Reopen a saved revision and bind another compatible version without editing the original. |
| F08 | Execute, monitor and recover long-running work | Show per-node status, progress when measurable, safe failure details and cancellation. Redelivery after a crash produces at most one published result per output slot. Retry preserves attempt history. |
| F09 | Version datasets and trace lineage | From an output, traverse to all contributing versions and the producing run, revision and parameters. Running a newer revision leaves an earlier result addressable while retained. |
| F10 | Combine and compare datasets | Join by declared keys, union by mapped columns and diff by stable key. Report added, removed, changed and unchanged counts. Handle null and duplicate keys explicitly before expanding rows. |
| F11 | Analyze and visualize | Group, aggregate and chart a selected version with filters. Chart, accessible table and exported aggregate agree on totals. Show when display points are limited. |
| F12 | Export selected results | Export CSV and later Parquet with explicit schema, encoding where applicable and null policy. Confirm row counts by reimport. Protect spreadsheet-targeted exports from formula interpretation. |
| F13 | Integrate programmatically | A client using the published OpenAPI contract can submit a pinned pipeline, poll terminal status, follow lineage and download an authorized artifact. Retrying the same submission key creates one logical run. |

## Cross-cutting requirements

| ID | Constraint | How to demonstrate it |
| --- | --- | --- |
| Q01 | Free and self-hostable | Complete the reference journey with external service access blocked after installation. Inventory runtime dependencies and licenses. |
| Q02 | Bounded resource use | Process input larger than the worker memory budget in batches, enforce disk and concurrency budgets and fail safely on exhaustion. Use the [test benchmark](TESTING.md). |
| Q03 | Consistency and concurrency | Competing writes cannot silently lose updates. Inject duplicate deliveries and stale attempts, then check durable state, lineage and artifact visibility. |
| Q04 | Security and privacy | Exercise the [security controls](SECURITY.md) across all resource paths. Scan captured logs, traces and errors for seeded secrets and cell values. Require zero leaks. |
| Q05 | Accessibility and usability | Complete the main workflow with a keyboard, visible focus and meaningful announcements. No essential operation depends on dragging or color alone. |
| Q06 | Operations and recovery | Restore metadata and artifacts into an isolated environment, reconcile unfinished work and verify retained version checksums and access policies. |
| Q07 | Repeatability | Record input identities, parsing options, operation versions and seeds. Repeated runs agree according to declared ordering, numeric precision and timestamp semantics. |

A requirement may span phases. Record the subset demonstrated and any exclusions instead of closing an entire ID after a single passing example.
