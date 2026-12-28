#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
export GOTOOLCHAIN=local

if [[ "${CI:-}" == "true" && -z "${ROWCRAFT_TEST_DATABASE_URL:-}" ]]; then
  echo "CI requires a disposable PostgreSQL test database" >&2
  exit 1
fi

(
  cd frontend
  npm ci --no-audit --no-fund
  npm run build
)

(
  cd backend
  unformatted=$(gofmt -l .)
  if [[ -n "$unformatted" ]]; then
    printf 'Run gofmt on the following files\n%s\n' "$unformatted" >&2
    exit 1
  fi
  go mod tidy -diff
  go mod verify
  go build -o bin/ ./cmd/api ./cmd/admin ./cmd/worker
  go vet ./...
  if [[ -n "${ROWCRAFT_TEST_DATABASE_URL:-}" ]]; then
    ROWCRAFT_BROWSER_TEST=1 ROWCRAFT_PROCESS_TEST=1 go test -count=1 ./...
  else
    echo "Skipping PostgreSQL and browser checks without ROWCRAFT_TEST_DATABASE_URL" >&2
    go test -count=1 ./...
  fi
  if [[ "$(go env CGO_ENABLED)" == "1" ]]; then
    go test -race -count=1 ./...
  elif [[ "${CI:-}" == "true" ]]; then
    echo "CI requires cgo for the race detector" >&2
    exit 1
  else
    echo "Race detector skipped because cgo is disabled" >&2
  fi
)
