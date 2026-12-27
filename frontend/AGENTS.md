# Frontend

Apply the [repository workflow](../AGENTS.md). Read [Design](../docs/DESIGN.md) and [API](../docs/API.md) for the affected flow. Use npm from this directory. Keep package-lock.json aligned with package.json.

- Use strict TypeScript, named domain types and functional React components. Use PascalCase for components and their files, camelCase for functions and variables, and use-prefixed hook names. Match existing formatting.
- Keep main.tsx focused on mounting. Group new UI by feature under src as it grows. Share primitives only when reused. Add design, graph or chart libraries when the assigned interaction needs them.
- Separate remote records, draft edits and transient view state. Key requests by scope and version. Bound previews, handle stale responses and surface recoverable errors. Keep credentials out of client configuration and render untrusted values as text.
- Provide keyboard paths, labeled controls and visible focus. Add interaction tests with new behavior. Check loading, empty, denied and error states where relevant.
- Run `npm ci` on clean setup or lock changes and `npm run build` after code changes. Run applicable tests when present and manually exercise changed views. Record checks actually run.
