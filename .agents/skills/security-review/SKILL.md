---
name: security-review
description: "Review Rowcraft trust boundaries, data access, imports, exports, graph execution, credentials or telemetry for exposure and abuse risks."
---

# Review a data path

Start with the [security model](../../../docs/SECURITY.md), affected [API operations](../../../docs/API.md) and [requirement IDs](../../../docs/REQUIREMENTS.md). Review the actual diff and configuration. Distinguish planned defenses from enforced ones.

1. Name the asset, actor, scope and entry point. Trace untrusted inputs through storage, worker messages, derived outputs, browser rendering, audience and logs. Include cache and download paths.
2. Check where authorization is resolved and repeated. Using isolated synthetic fixtures, compare allowed access with a second workspace, reduced role and revoked access. Include nested input IDs and indirect access via lineage.
3. Select abuse cases relevant to the change, such as an oversized field, unexpected operator, spreadsheet formula, unsafe filename or diagnostic leak. Bound test resources and avoid live data. Verify rejection leaves no visible partial output.
4. Seed synthetic canaries and inspect user-visible errors and telemetry. For new packages or images, check provenance, lock changes, license fit and whether the change adds a paid dependency.
5. Report findings by severity with location, precondition, observed impact, evidence and a focused fix. For remediation work, add a regression test and repeat the negative and positive checks.

Finish by stating what was examined, what remains unverified and whether any finding blocks the relevant gate. Do not include real secrets or dataset contents in review evidence.
