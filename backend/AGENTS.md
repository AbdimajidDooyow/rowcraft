# Backend

Apply the [repository workflow](../AGENTS.md). Check [architecture](../docs/ARCHITECTURE.md) and the affected [API](../docs/API.md) or [persistence](../docs/DATABASE.md) contract. Run Go commands from this module.

- Use short lowercase Go package names, idiomatic exported names and gofmt. Keep the root package minimal. Introduce cmd entry points and internal domain packages only when needed. Wire dependencies at the process edge.
- Pass context explicitly across I/O boundaries. Bound goroutines, queues, memory and deadlines. Define ownership, cancellation and shutdown for any concurrent work.
- Validate inputs and scope server-side. Return classified errors without sensitive payloads. Use parameterized queries, explicit transactions and storage constraints. Protect publication against duplicates and stale attempts.
- Prefer standard library solutions. Justify new dependencies and commit module metadata together. Add table-driven tests for new behavior, including permission and failure paths. Use real adapters for persistence and delivery guarantees.
- Check `gofmt -l .`, `go mod tidy -diff`, `go mod verify`, `go test ./...` and `go vet ./...`. Run `go test -race ./...` for concurrent changes on supported systems. Report missing prerequisites and untested paths.
