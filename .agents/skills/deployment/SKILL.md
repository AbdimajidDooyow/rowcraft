---
name: deployment
description: "Prepare or review Rowcraft CI, packaging, Compose or Kubernetes configuration, release checks, upgrades and restore drills."
---

# Verify an operational change

Read [Deployment](../../../docs/DEPLOYMENT.md), [Security](../../../docs/SECURITY.md) and the applicable [open decisions](../../../docs/DECISIONS.md). Identify the requested profile and inspect existing files. Do not introduce an entire planned platform for a single CI or packaging task.

1. Name the revision, target, stateful dependencies, secret source and rollback boundary. Separate generating or validating configuration from applying it. Confirm scope and authorization before changing a shared or live environment.
2. Reproduce the application checks using locked inputs. For CI, review permissions, external action references and handling of untrusted changes. For images, record the digest and verify runtime identity, limits and absence of embedded secrets.
3. Validate the selected profile locally where possible. Check private networking, startup validation, readiness, drain behavior and failure diagnostics. Test old and new binary compatibility with schema and message versions before rollout.
4. For stateful releases verify backups, rehearse restore in isolation and check retained version checksums and interrupted work. Define stop criteria for unhealthy probes, rising queue age or integrity failures. Use the tested rollback or repair path only within authorized scope.
5. Record reproducible commands, artifact identity, observed results and any untested environment. Update the guide when the supported procedure changes.

Finish with evidence appropriate to the requested action. State whether configuration was inspected, built, exercised locally or actually deployed.
