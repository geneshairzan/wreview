#!/usr/bin/env bash
# Local dev: Postgres (docker), Go backend, Vite frontend. Ctrl-C stops all.
# Open http://localhost:5173 and use "Local dev sign-in" (DEV_LOGIN, localhost only).
# Go missing locally? The backend runs in a golang container instead.
set -euo pipefail
cd "$(dirname "$0")/.."

export DATABASE_URL="${DATABASE_URL:-postgres://postgres:postgres@localhost:5432/app?sslmode=disable}"
export APP_URL="${APP_URL:-http://localhost:5173}"
export DEV_LOGIN="${DEV_LOGIN:-1}"

docker inspect app-pg >/dev/null 2>&1 || docker run -d --rm --name app-pg \
  -e POSTGRES_PASSWORD=postgres -e POSTGRES_DB=app -p 5432:5432 postgres:16 >/dev/null

trap 'kill 0 2>/dev/null; docker stop app-pg app-be >/dev/null 2>&1 || true' EXIT

if command -v go >/dev/null; then
  (cd app/backend && go run ./cmd/server) &
else
  docker rm -f app-be >/dev/null 2>&1 || true
  docker run --rm --name app-be -p 8080:8080 -v "$PWD/app:/app" -v wr-gocache:/go -w /app/backend \
    -e DATABASE_URL="${DATABASE_URL//localhost/host.docker.internal}" -e APP_URL -e DEV_LOGIN \
    golang:1.25-alpine go run ./cmd/server &
fi
(cd app/frontend && npm install --no-audit --no-fund >/dev/null && npm run dev) &
wait
