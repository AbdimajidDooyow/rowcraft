# Rowcraft

Rowcraft is a free, open-source visual data engineering studio in development. Its central workflow will let users turn data cleanup and analysis into reusable visual pipelines. Core functionality must be usable without paid APIs or commercial subscriptions.

**Phase 00** provides a React page with a Rowcraft heading and a dependency-free Go module. There is no running backend, database, worker, authentication or dataset processing yet. See [current progress](docs/PROGRESS.md) before planning work.

## Local development

Use Git, Node.js 22.12 or newer with npm, and Go 1.27.5 as declared in [go.mod](backend/go.mod). The initial build was checked with Node.js 22.14.0 and npm 10.9.2. No secrets, containers or external services are needed for development after dependency installation.

From the repository root, install the [frontend](frontend/package.json) using its lockfile and build it.

```sh
cd frontend
npm ci
npm run build
npm run dev
```

Open the local URL printed by Vite. Stop the server with Ctrl+C. Use `npm run typecheck` for a type-only check or `npm run preview` to inspect a production build. On Windows with PowerShell script restrictions use `npm.cmd` in place of `npm`.

In a separate terminal, start at the repository root and check the backend.

```sh
cd backend
gofmt -l .
go mod tidy -diff
go mod verify
go test ./...
go vet ./...
```

Expect no formatting or module changes. The root package currently reports no test files. No backend startup command exists.

## Repository guide

| Path | Source of truth |
| --- | --- |
| [Product](docs/PRODUCT.md) | Intended users, value, reference journey and scope limits |
| [Requirements](docs/REQUIREMENTS.md) | Functional and cross-cutting outcomes with stable IDs |
| [Architecture](docs/ARCHITECTURE.md) | Module boundaries, process responsibilities and data flow |
| [Database](docs/DATABASE.md) | Logical data relationships, transactions and consistency |
| [API](docs/API.md) | Interface conventions and proposed resource behavior |
| [Design](docs/DESIGN.md) | Interaction patterns, states and accessibility |
| [Security](docs/SECURITY.md) | Trust boundaries, privacy controls and abuse cases |
| [Testing](docs/TESTING.md) | Verification methods, fixtures and performance gates |
| [Deployment](docs/DEPLOYMENT.md) | Target environments, release strategy and recovery |
| [Roadmap](docs/ROADMAP.md) | Delivery order and measurable phase gates |
| [Decisions](docs/DECISIONS.md) | Approved direction, adopted conventions, proposals and open questions |
| [Progress](docs/PROGRESS.md) | Delivered scope, evidence, limitations and next work |

For Codex sessions, start with [AGENTS.md](AGENTS.md). It routes work to the [frontend](frontend/AGENTS.md) and [backend](backend/AGENTS.md) rules and the nine [repository skills](.agents/skills/). Read only the guides relevant to the assignment.

## License

[MIT](LICENSE) © 2026 Rowcraft contributors.
