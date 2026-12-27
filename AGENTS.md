# Working in Rowcraft

1. Read [progress](docs/PROGRESS.md), inspect Git status and verify the relevant code. Match the assignment to a [phase](docs/ROADMAP.md) and [requirements](docs/REQUIREMENTS.md). Work only on the requested slice. A plan or checked-in guide is not proof of delivery.
2. Read [architecture](docs/ARCHITECTURE.md), applicable [decisions](docs/DECISIONS.md) and the relevant [topic guides](README.md). Apply [frontend](frontend/AGENTS.md) or [backend](backend/AGENTS.md) instructions for each touched application.
3. Choose the matching local skills below. Establish the acceptance example, failure case and verification commands before editing.
4. Keep changes in the owning module. Follow local naming and avoid speculative folders, tools and dependencies. Preserve other work. Keep setup reproducible with manifests, locks and documented commands. Core workflows must remain free of paid requirements.
5. Enforce scope at trust boundaries. Protect secrets and dataset contents. Preserve immutable inputs, transactional integrity and retry safety. Test failures as well as success using [testing guidance](docs/TESTING.md).
6. Verify the diff including new files. Update affected specifications, record material choices in decisions and log delivered scope, checks, gaps and next work in progress. Never mark an unverified gate complete.

## Skill selection

- [feature-development](.agents/skills/feature-development/SKILL.md) for a product slice across boundaries
- [frontend-development](.agents/skills/frontend-development/SKILL.md) for studio interactions and browser state
- [backend-development](.agents/skills/backend-development/SKILL.md) for Go logic, contracts and process composition
- [database-management](.agents/skills/database-management/SKILL.md) for persistence, migrations and integrity
- [distributed-processing](.agents/skills/distributed-processing/SKILL.md) for scheduling, worker execution and recovery
- [security-review](.agents/skills/security-review/SKILL.md) for trust boundaries and sensitive changes
- [testing](.agents/skills/testing/SKILL.md) for test design, regressions and failure simulation
- [deployment](.agents/skills/deployment/SKILL.md) for packaging, CI and operations
- [phase-completion](.agents/skills/phase-completion/SKILL.md) for gate review and handoff
