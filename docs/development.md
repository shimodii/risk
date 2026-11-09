# Development

## Run everything with Docker

```bash
cp .env.example .env          # optional — every value has a default
docker compose up --build     # http://localhost:8086
docker compose up -d --build  # detached
docker compose logs -f
docker compose down           # keeps the database volume
docker compose down -v        # also deletes all games
```

If port 8086 is busy, set another one, e.g. `HTTP_PORT=8090` (in `.env` or the shell).

To play with friends on your network, share `http://<your-LAN-IP>:8086/room/CODE`. Each browser profile is one
guest — use a private window or a second browser to play two seats on one computer.

## Configuration

| Variable | Default | Purpose |
|---|---|---|
| `HTTP_PORT` | 8086 | Host port of the Nginx container |
| `POSTGRES_DB` / `POSTGRES_USER` / `POSTGRES_PASSWORD` | territory_conquest / game_user / change_me | Database bootstrap |
| `DATABASE_URL` | built from the above | Backend connection string (keep in sync with the `POSTGRES_*` values) |
| `RECONNECT_GRACE_SECONDS` | 120 | Away time before an absent player's turns are auto-played |
| `SESSION_TTL_HOURS` | 720 | Idle lifetime of guest sessions |
| `COOKIE_SECURE` | false | Set `true` behind HTTPS |
| `ALLOWED_ORIGINS` | – | Extra WebSocket origins (same host is always allowed) |
| `LOG_LEVEL` | info | `debug`, `info`, `warn`, `error` |
| `APP_ENV` | development | Informational |

Backend-only: `LISTEN_ADDR` (`:8000`), `DB_WAIT_TIMEOUT_SECONDS` (60), `WS_MAX_MESSAGE_BYTES` (8192),
`TRUST_PROXY` (true — honour `X-Real-IP` from Nginx).

## Running services locally without Docker

```bash
# database
docker run -d --name tc-pg -e POSTGRES_PASSWORD=dev -p 127.0.0.1:5433:5432 postgres:18-alpine

# backend (applies migrations on start)
cd backend
DATABASE_URL='postgres://postgres:dev@localhost:5433/postgres?sslmode=disable' go run ./cmd/server

# frontend dev server with proxy to :8000
cd frontend && npm install && npm run dev   # http://localhost:5173
```

## Tests

```bash
# Backend unit tests (rules engine)
cd backend && go test ./internal/game

# Backend integration tests (real PostgreSQL, WebSockets, restart, concurrency, full game to victory)
docker run -d --name tc-test-pg -e POSTGRES_PASSWORD=test -e POSTGRES_USER=test -e POSTGRES_DB=tc_test \
  -p 127.0.0.1:55432:5432 postgres:18-alpine
TEST_DATABASE_URL='postgres://test:test@localhost:55432/tc_test?sslmode=disable' go test -race ./...

# Frontend unit/component tests and type checking
cd frontend && npm test && npm run typecheck

# End-to-end (two browser contexts) against a running stack
cd frontend
npx playwright install chromium        # or set PW_CHROMIUM_PATH=/usr/bin/chromium
E2E_BASE_URL=http://localhost:8086 npm run e2e
# E2E_SCREENSHOTS=/some/dir saves screenshots of each step
```

Integration tests are skipped (not failed) when `TEST_DATABASE_URL` is unset; `go test -short` skips the
long full-game simulation.

## Regenerating the map

```bash
cd tools/mapgen && npm install
node generate.mjs --preview /tmp/map.svg   # writes backend/internal/game/maps/world.json
```

The generator is deterministic (seeded) and validates territory count, connectivity, symmetric adjacency and
single-piece territories before writing. Changing it changes territory IDs/shapes — never do this under
running games.
