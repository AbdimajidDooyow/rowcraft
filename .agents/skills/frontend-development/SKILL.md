---
name: frontend-development
description: "Build or change Rowcraft React views, dataset previews, pipeline editing interactions or browser integration in frontend/."
---

# Implement a studio interaction

Read [frontend instructions](../../../frontend/AGENTS.md) and the relevant [design view](../../../docs/DESIGN.md). Inspect the actual package scripts before assuming a component library or test runner exists.

1. Identify the selected workspace, dataset version, revision and run where relevant. Map server responses using [API conventions](../../../docs/API.md). Keep unsaved edits separate from immutable execution inputs.
2. Define empty, loading, loaded, denied, failed and stale behavior. For preview requests, key responses by version and query. Cancel or ignore outdated requests. Bound rendered rows and distinguish null, empty and truncated values.
3. For graph work, express edits as typed operations independent of canvas coordinates. Use shared validation feedback for pointer and keyboard paths. Preserve the draft across conflicts.
4. Test the affected interaction with a delayed response or conflict and a keyboard-only path. Run the frontend build and any relevant automated suites. Inspect changed views at a narrow and a wide width.

Finish when the intended state and recovery path are observable, controls are labeled, and no private data or unbounded payload has entered browser storage. Report build and interaction checks separately.
