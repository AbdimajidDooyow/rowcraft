---
name: testing
description: "Plan and run Rowcraft regression, contract, integration, accessibility, fault injection or scale checks and evaluate their evidence."
---

# Test observable outcomes

Read [Testing](../../../docs/TESTING.md) and select the [roadmap gate](../../../docs/ROADMAP.md) and [requirements](../../../docs/REQUIREMENTS.md) affected by the change.

1. Inventory existing scripts, packages, fixtures and services. Distinguish build checks from tests. Choose the lowest layer that can observe each invariant, then add a boundary test where serialization, persistence or scheduling matters.
2. Give each scenario an input, expected outcome and independent oracle. For data operations compare typed results, counts, null handling and source identities. For UI work include keyboard and response ordering. For concurrency use barriers or controlled time.
3. Reproduce regressions before fixing them when possible. Use isolated synthetic fixtures. Reserve actual database and broker tests for guarantees mocks cannot demonstrate. Document missing prerequisites.
4. Run focused checks, then the affected application suites and relevant failure matrix rows. Repeat timing-sensitive cases and investigate intermittent failures. Capture seed, versions and resource budgets for scale work.
5. Inspect durable state, artifacts and diagnostics after failure. Verify cleanup of test-owned resources. Report commands, pass and failure counts where available, skipped coverage and the smallest reproduction for failures.

Finish when each claimed outcome maps to an executed check or a clearly identified gap. Avoid crediting a passing build as behavioral coverage.
