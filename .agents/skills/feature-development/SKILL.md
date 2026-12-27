---
name: feature-development
description: "Plan or implement a Rowcraft user-facing capability spanning product requirements, API contracts or multiple application boundaries."
---

# Deliver a requirement slice

1. Match the requested behavior to [progress](../../../docs/PROGRESS.md), a [roadmap gate](../../../docs/ROADMAP.md) and [requirement IDs](../../../docs/REQUIREMENTS.md). Identify the observable starting state in code. For new scope, describe the gap instead of claiming an existing requirement covers it.
2. Write one success example and one denial or failure example with expected results. Decide which parts of the [reference journey](../../../docs/PRODUCT.md) are deferred.
3. Trace the change from user action through the [owning modules](../../../docs/ARCHITECTURE.md) to durable outcomes. Identify affected contracts, permissions, version identities and recovery behavior. Check [open decisions](../../../docs/DECISIONS.md) before making a lasting choice.
4. Implement the smallest end-to-end behavior in scope. Use the relevant domain skills for affected layers. If only one layer is requested, describe assumptions about the other side and test against an explicit boundary.
5. Exercise the examples using the [test strategy](../../../docs/TESTING.md). Verify older versions and unrelated work still behave as expected.

Finish when the requested outcome has evidence, changed contracts and decisions are recorded, and progress distinguishes delivered behavior from the remainder of the phase.
