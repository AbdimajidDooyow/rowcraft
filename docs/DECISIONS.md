# Decision record

Use this file for durable choices, their rationale and trade-offs. [Progress](PROGRESS.md) owns implementation status. A chosen design can still be unimplemented.

- **Approved** records project direction explicitly set by the owner.
- **Adopted** records a working repository convention established in code.
- **Proposed** identifies a candidate that still needs evaluation.
- **Open** identifies a choice without a settled answer.
- **Superseded** preserves history and links to the replacement.

## D001 · Approved · Product and licensing

Rowcraft is a free, open-source visual data studio under MIT. Reusable visual pipelines are the flagship workflow. All required workflows must work without paid APIs or commercial subscriptions. Evaluate the redistribution and operating terms of each component separately. Optional integrations cannot be the only path to a core capability.

## D002 · Approved · Application boundaries

Keep frontend and backend as the primary application roots. Use React, TypeScript and Vite in the browser. Favor a modular Go backend with distinct API and worker processes so long-running work can be scheduled and scaled independently. Node.js may support SDKs or integrations. Avoid a second primary backend. The [architecture](ARCHITECTURE.md) describes candidate components and trade-offs.

## D003 · Adopted · Phase 00 tooling

Use a single npm lockfile under frontend and a local Go module named rowcraft under backend. This avoids a root package manager and an invented hosting organization. Before publishing Go packages, decide on a canonical import path and change internal imports together. Use main as the initial branch and Rowcraft contributors as the collective copyright holder.

## D004 · Proposed · Publication and recovery

Store control metadata in PostgreSQL, keep immutable bulk artifacts outside its tables and dispatch work through a transactional outbox to RabbitMQ. This trades extra reconciliation and staging cleanup for recoverable submission and publication. Compare with a PostgreSQL-only queue on throughput, operational burden and crash recovery before adopting the broker. See [Database](DATABASE.md).

## Open decisions

| ID | Resolve by | Evidence needed |
| --- | --- | --- |
| O01 | 01 | Choose API contract tooling, supported toolchain versions and compatibility rules using a clean build and a breaking-change example. |
| O02 | 02 | Define the initial trust boundary, identity and session mechanism, roles, workspace ownership, retention and deletion requirements. Review a cross-workspace threat model. |
| O03 | 03 | Choose local or object storage adapters, import limits and dialect support. Demonstrate safe interrupted upload, restore and cleanup. |
| O04 | 04 | Evaluate D004, execution isolation, DuckDB integration, packaging and license terms for broker, cache and dependencies. Test cancellation and resource caps. |
| O05 | 05–06 | Decide operation versioning, ordering, timezone, rounding, schema evolution and graph compatibility using replay fixtures. |
| O06 | 09–10 | Set deployment profiles, secret provider, supported platforms, performance targets, recovery objectives and upgrade window from benchmark and restore evidence. |

For a material change, append a numbered entry with date, status, motivation, alternatives, choice, consequences and evidence. Name a superseded entry explicitly. Link affected specifications and distinguish owner approval from an engineering proposal. Keep transient work notes in the progress record.
