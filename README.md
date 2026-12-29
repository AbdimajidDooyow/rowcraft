# Rowcraft

Rowcraft is a free, open-source visual data engineering studio in development. Its central workflow will let users turn data cleanup and analysis into reusable visual pipelines. Core functionality must be usable without paid APIs or commercial subscriptions.

**Phase 06** adds reusable visual pipelines. Follow the [upgrade procedure](docs/DEPLOYMENT.md#phase-06-upgrade), open a project with a CSV and choose **Pipelines**. Name your pipeline and input. Choose **+ Add transform**, configure the operation and **Save revision**. Bind a compatible version and choose **Run pipeline**. Inspect the output or reopen a historical revision from its source details. See [pipeline verification](docs/TESTING.md#pipeline-verification).

For single-version cleaning, choose **Transform** on a dataset version. Inspect the evidence and example for a suggested fix, accept it into a draft or start with **+ Add step**. Review the sample, then choose **Run transformations**. Open the saved version to inspect its source and run. To repeat a run, return to its input and load the steps. See the [cleaning walkthrough](docs/TESTING.md#cleaning-walkthrough).

For a full scan, use the CSV explorer. Open a version, choose **Quality profile** and **Run profile**. Inspect missing values, duplicate rows, type violations, unusual numeric ranges and the attempt history. Choose a column for its distribution. Owners and editors can run and cancel. Readers can view results. See [current progress](docs/PROGRESS.md).

### Explore a CSV

After upgrading, rerun `node scripts/dev.mjs setup` and restart the API. Sign in, create a project and choose **Open datasets**. Drop a UTF-8 CSV with a header into the import area or use **Choose file**. Inspect the sample, confirm the delimiter and types, then confirm import. Use **Replace CSV** to append a version. The [manual walkthrough](docs/TESTING.md#manual-csv-walkthrough) includes a sample, expected results and recovery steps.

The synchronous ceiling is 4 MiB. Read [CSV limits and semantics](docs/API.md#csv-import-and-exploration) before importing. Deleting a project permanently deletes all its source and derived versions.

## Local development

Use Git, Node.js 22.14.0 with npm 10.9.2, Go 1.27.5 and Docker Compose v2 or later with a local Linux container engine. Setup needs curl and tar on Windows x64 or curl and unzip on glibc Linux x64. On Windows, start Docker Desktop and open a fresh terminal with Docker and Go on PATH. This release targets local use on a trusted machine.

### Persistent setup with Compose

Run from the repository root. The first command starts PostgreSQL 17, RabbitMQ and Redis, installs a verified DuckDB CLI, runs migrations and provisions the `developer` workspace. The second starts the Go API on the host.

```sh
node scripts/dev.mjs setup
node scripts/dev.mjs api
```

Run `node scripts/dev.mjs worker` in a second terminal and start the studio in a third as described below. Without the worker, accepted jobs stay queued. Sign in using the contents of `.local/developer.key`. In PowerShell use `Get-Content -Raw .local/developer.key | Set-Clipboard` and clear the clipboard after pasting. Treat all files under .local as private. Setup can be rerun without rotating credentials.

Setup copies [.env.example](.env.example) to `.env` if absent. Default loopback ports are 55432 for PostgreSQL, 55672 for RabbitMQ, 56379 for Redis and 18080 for the API. Run `docker compose ps` to check health. Stop with `docker compose stop` and resume with `node scripts/dev.mjs setup`. Named volumes persist across restarts. **Never use `down -v` on a catalog you want to keep.** See [local operations](docs/DEPLOYMENT.md) for backups and recovery.

Use `node scripts/dev.mjs admin` followed by an operator command such as `create bob` or `role developer bob reader`. This keeps the operator connection separate from the API's restricted role.

### Alternative API-only setup with existing PostgreSQL

Use [worker configuration](docs/DEPLOYMENT.md#phase-04-upgrade) for profiling with this setup.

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

For the direct Go setup open [the default health probe](http://127.0.0.1:8080/healthz). Expect HTTP 200 and `{"status":"ok"}`. Stop with Ctrl+C.

With Compose setup, check [the local health probe](http://127.0.0.1:18080/healthz). The Go process binds only to IPv4 loopback. Direct `go run` uses 8080 unless you export `ROWCRAFT_API_PORT`. The [Vite proxy](frontend/vite.config.ts) reads the same port from the environment or root `.env`, falling back to 8080. Use a fixed port for the studio and restart both processes after changing ports.

### Verify

Run `node scripts/dev.mjs check` from the root with Docker, Bash (Git for Windows on Windows), Chrome and a compatible C compiler. This runs the shared suite against separate temporary PostgreSQL, RabbitMQ and Redis instances. No development setup or keys are required. Stop Vite first on Windows to release npm file locks. See [Testing](docs/TESTING.md) for direct checks.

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
