# Rowcraft

Rowcraft is a free, open-source visual data engineering studio in development. Its central workflow will let users turn data cleanup and analysis into reusable visual pipelines. Core functionality must be usable without paid APIs or commercial subscriptions.

**Phase 01** provides a React page with a Rowcraft heading and a Go API with one process health probe. The two programs run independently. Database access, workers, authentication and dataset processing remain planned. See [current progress](docs/PROGRESS.md) before planning work.

## Local development

Use Git, Node.js 22.14.0 with npm 10.9.2 and Go 1.27.5 as declared in [go.mod](backend/go.mod). No secrets, containers or external services are needed at runtime.

Run the [shared checks](scripts/check.sh) from the root with Bash or Git Bash on Windows. This installs the locked frontend packages, builds both applications and runs the Go checks. See [Testing](docs/TESTING.md) for race detector prerequisites.

```sh
bash scripts/check.sh
```

From the repository root, install the [frontend](frontend/package.json) using its lockfile and build it.

```sh
cd frontend
npm ci
npm run build
npm run dev
```

Open the local URL printed by Vite. Stop the server with Ctrl+C. Use `npm run typecheck` for a type-only check or `npm run preview` to inspect a production build. On Windows with PowerShell script restrictions use `npm.cmd` in place of `npm`.

In a separate terminal, start the API from the repository root.

```sh
cd backend
go run ./cmd/api
```

Open [the health probe](http://127.0.0.1:8080/healthz) or run `curl http://127.0.0.1:8080/healthz`. Expect HTTP 200 and `{"status":"ok"}`. Stop with Ctrl+C.

The API binds only to IPv4 loopback. The optional `ROWCRAFT_API_PORT` environment variable accepts one to five decimal digits from 0 to 65535. Unset means 8080. Set it to 0 to choose a free port and use the printed address. Empty or invalid values fail at startup.

## Repository guide

| Path | Source of truth |
| --- | --- |
| [Product](docs/PRODUCT.md) | Intended users, value, reference journey and scope limits |
| [Requirements](docs/REQUIREMENTS.md) | Functional and cross-cutting outcomes with stable IDs |
| [Architecture](docs/ARCHITECTURE.md) | Module boundaries, process responsibilities and data flow |
| [Database](docs/DATABASE.md) | Logical data relationships, transactions and consistency |
| [API](docs/API.md) | Health contract, interface conventions and proposed resource behavior |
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
