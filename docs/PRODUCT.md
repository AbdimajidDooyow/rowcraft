# Product vision

Rowcraft is a free, open-source visual studio for processing datasets. Its central promise is that a user can show exactly how a result was obtained, change an input and repeat the work. The [progress record](PROGRESS.md) identifies which capabilities exist today. The journeys below describe intended behavior.

## Who it serves

- An analyst receives recurring files with shifting headers, mixed dates and duplicate identifiers. They need evidence about quality issues and a repeatable cleanup process.
- A data engineer needs explicit input versions, deterministic transformations, bounded execution and a way to diagnose and recover a failed run.
- An application developer needs a documented contract for submitting work and retrieving results without driving a browser.
- A self-hosting operator needs predictable resource limits, access controls, backups and a way to diagnose problems without reading customer data.

## Reference journey

1. Import a monthly orders file. Inspect inferred columns and sample rows, preserve leading zeros on identifiers and confirm parsing choices.
2. Profile missing values and duplicates. Inspect the evidence for a proposed correction, compare a preview with the source and accept or dismiss the recommendation.
3. Build a reusable graph that standardizes dates, quarantines invalid records, joins a product catalog and aggregates totals. Save a revision with named input slots.
4. Run it on pinned versions. Follow node progress, correct a bad mapping in a new revision and rerun without destroying earlier evidence.
5. Compare this month's results with last month's, chart a change, export the selected version and trace it back to its sources. Replace the orders input next month and reuse the graph through the UI or API.

This journey is a candidate release demonstration. A successful run should be explainable from its recorded inputs, revision, parameters and engine versions. A different input must be visible in the lineage.

## Product boundaries

Core work must be possible without a commercial subscription, hosted AI, external telemetry or paid API. Prefer transparent local profiling and rules with evidence. Users control when suggestions change their data. The visual editor and developer API should use the same processing semantics.

Prioritize structured files and reproducible batch workflows. Live stream ingestion, arbitrary user code, hosted billing, a general-purpose dashboard server and real-time collaborative editing are outside the initial release plan. Revisit these separately if scope changes.

## Proposed success signals

Use a synthetic monthly-orders exercise to measure time to first preview, time to reuse a graph with a second input and the fraction of failed runs a user can diagnose from the recorded node and error alone. Track memory, throughput and recovery separately from interaction time. Start with local test runs. No collection from installations is implied.

[Requirements](REQUIREMENTS.md) defines observable outcomes. [Roadmap](ROADMAP.md) sequences delivery and acceptance.
