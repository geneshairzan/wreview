#!/usr/bin/env bash
# Local dev: Postgres (docker), Go backend, Vite frontend. Ctrl-C stops all.
set -euo pipefail
cd "$(dirname "$0")/.."

export DATABASE_URL="${DATABASE_URL:-postgres://postgres:postgres@localhost:5432/app?sslmode=disable}"

docker inspect app-pg >/dev/null 2>&1 || docker run -d --rm --name app-pg \
  -e POSTGRES_PASSWORD=postgres -e POSTGRES_DB=app -p 5432:5432 postgres:16 >/dev/null

trap 'kill 0 2>/dev/null; docker stop app-pg >/dev/null 2>&1 || true' EXIT

(cd app/backend && go run ./cmd/server) &
(cd app/frontend && npm run dev) &
wait
