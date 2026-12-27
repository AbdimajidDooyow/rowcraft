---
name: distributed-processing
description: "Design, implement or debug Rowcraft pipeline scheduling, worker leases, duplicate delivery, cancellation, bounded batch processing and crash recovery."
---

# Verify execution under interruption

Read [Architecture](../../../docs/ARCHITECTURE.md), [transaction boundaries](../../../docs/DATABASE.md) and [fault cases](../../../docs/TESTING.md). Check whether a queue and worker are implemented and which delivery guarantees are actually configured.

1. Trace one input version through revision, run, node, attempt and output slot. Separate logical identity from delivery and attempt identity. Mark each durable transition and the actor allowed to make it.
2. Validate graph order, input compatibility and operation limits before scheduling. Set per-job and aggregate budgets for threads, memory, scratch disk, fan-out and inflight messages. Pass references rather than bulk bytes through the queue.
3. Identify the atomic claim, renewal and stale-owner rejection paths. Recheck cancellation before publication. Ensure redelivery can observe a committed outcome. Define acknowledgement after durable disposition and bounded retries for transient errors.
4. Force interruption before and after dispatch, after staging and after commit. Resume an expired attempt after its replacement wins. Race cancellation against completion. Inspect actual output bindings, lineage, orphan cleanup and attempt history.
5. For scale changes, measure peak memory and temporary storage against the documented fixture. Inspect queue age and retry diagnostics without exposing payloads.

Finish when every injected failure has a bounded recovery or a diagnosable terminal state, and each logical output is visible at most once.
