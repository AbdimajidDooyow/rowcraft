---
name: phase-completion
description: "Audit a Rowcraft roadmap phase against its exit criteria and prepare an evidence-based progress record and handoff."
---

# Close a phase

Compare [Progress](../../../docs/PROGRESS.md), the assigned [roadmap phase](../../../docs/ROADMAP.md), [requirements](../../../docs/REQUIREMENTS.md) and the actual working tree. Include untracked files and distinguish unrelated changes.

1. List each exit criterion and map it to code, a contract, a test or an observable artifact. Check for unrequested scope and speculative scaffolding. Treat partially covered requirement IDs as partial.
2. Reproduce applicable [verification](../../../docs/TESTING.md) from documented prerequisites. Check manifests, locks, ignored secrets and outputs, local links and changed skill metadata. Inspect diffs for stale claims, conflicting instructions and generated files.
3. Resolve in-scope failures where possible. Record blocked checks and unmet gates explicitly. If a required gate is unmet, leave the phase open and identify the smallest remaining action.
4. Reconcile [Decisions](../../../docs/DECISIONS.md) with actual choices. Update progress with date, scope, commands, outcomes, unresolved risks and next recommendation. Keep future work labeled proposed.
5. Summarize completion or remaining blockers for the user. Stop at the requested boundary. A handoff does not authorize starting the next phase, publishing or deploying.

Finish when a fresh session can identify delivered behavior, reproduce checks and locate the next open decision without the prior conversation.
