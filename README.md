# Rowcraft

Rowcraft is a free, open-source visual data engineering studio in development. Its central workflow will let users turn data cleanup and analysis into reusable visual pipelines. Core functionality must be usable without paid APIs or commercial subscriptions.

**Phase 02** supports sign-in, scoped workspaces and project management. Owners and editors can create, rename and delete projects. Readers can view them. Dataset processing and pipeline editing remain planned. See [current progress](docs/PROGRESS.md).

## Local development

Use Git, Node.js 22.14.0 with npm 10.9.2, Go 1.27.5 and PostgreSQL 17. This release targets local use on a trusted machine.

### Configure a workspace

Create an empty database named `rowcraft` owned by a dedicated local PostgreSQL role. Set `ROWCRAFT_DATABASE_URL` in the backend terminal to its connection URL. For example, use `postgres://rowcraft@127.0.0.1:5432/rowcraft?sslmode=disable` with a local password file. Keep secrets outside source control. Restrict unencrypted connections to loopback. See [Database](docs/DATABASE.md) for permissions.

From the repository root, run the following in that terminal.

```sh
cd backend
go run ./cmd/admin migrate
go run ./cmd/admin create alice
go run ./cmd/api
```

The create command prints the sign-in key once. Store it privately. Use a lowercase username starting with a letter and up to 32 letters, digits, underscores or hyphens. Each account owns a workspace. Without a database URL the API runs in health-only mode.

From backend, an operator can create another account with `go run ./cmd/admin create bob`. Grant access with `go run ./cmd/admin role alice bob reader`. Use `editor` to allow writes or `none` to remove access. Run `go run ./cmd/admin rotate alice` to replace Alice's key and revoke all her sessions.

### Start the studio

In another terminal start at the repository root.

```sh
cd frontend
npm ci
npm run build
npm run dev
```

Open the local URL printed by Vite. Stop the server with Ctrl+C. Use `npm run typecheck` for a type-only check or `npm run preview` to inspect a production build. On Windows with PowerShell script restrictions use `npm.cmd` in place of `npm`.

Sign in with the generated key. The studio keeps the session in memory. Select **Sign out** to revoke it before closing the tab. Refreshing the page loses the local session but leaves the server token valid until expiry or revocation.

Open [the health probe](http://127.0.0.1:8080/healthz) or run `curl http://127.0.0.1:8080/healthz`. Expect HTTP 200 and `{"status":"ok"}`. Stop with Ctrl+C.

The API binds only to IPv4 loopback. The optional `ROWCRAFT_API_PORT` accepts one to five decimal digits from 0 to 65535. Zero selects a free port. Empty or invalid values fail at startup. Leave it unset for the [Vite proxy](frontend/vite.config.ts), which expects port 8080.

### Verify

Run `bash scripts/check.sh` in Bash or Git Bash from the root. For the full suite set `ROWCRAFT_TEST_DATABASE_URL` to a **separate disposable PostgreSQL database** first. Install Chrome and a compatible C compiler for browser and race tests. See [Testing](docs/TESTING.md).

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
