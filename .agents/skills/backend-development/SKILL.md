---
name: backend-development
description: "Change Rowcraft Go application logic, HTTP endpoints, module interfaces or API and worker composition under backend/."
---

# Change a Go boundary

Use [backend instructions](../../../backend/AGENTS.md) and [module ownership](../../../docs/ARCHITECTURE.md) to locate the use case. Verify which entry points exist.

1. Specify inputs, authorized actor, resource scope, cancellation and expected output. For HTTP work, match [API conventions](../../../docs/API.md) and update the actual OpenAPI document when present.
2. Keep transport parsing and response mapping at the edge. Enforce invariants in the owning module. Add a narrow interface at the caller only where an adapter is needed. Return classified errors with safe public fields.
3. Identify the commit point before adding side effects. If an operation crosses durable storage or queue boundaries, apply the corresponding database or distributed processing workflow. Do not start untracked background work from handlers.
4. Exercise the use case with table-driven cases. For handlers test malformed input, denied scope, timeouts and status mapping as applicable. Verify context cancellation releases resources.
5. Run formatting, module, test and vet checks from the scoped instructions. Exercise changed concurrent paths under the race detector where supported.

Finish when interfaces have an owner, response contracts match tests and every new error or cancellation path leaves a defined state.
