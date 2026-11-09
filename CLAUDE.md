# CLAUDE.md — Territory Conquest

Persistent instructions for AI agents working in this repository. `docs/SPECIFICATION.md` is
the product specification; `docs/` describes what is actually implemented.

## Layout

- `backend/` — Go 1.25+ module `territory-conquest`
  - `cmd/server` — entry point (also `server healthcheck` for the container)
  - `internal/game` — **pure rules engine** (no I/O). Map loading/validation, state, actions, cards, dice, auto-play.
  - `internal/game/maps/world.json` — generated board (embedded). Do not hand-edit; regenerate with `tools/mapgen`.
  - `internal/lobby` — rooms, membership, settings, starting games (transactions + row locks).
  - `internal/realtime` — WebSocket hub; one in-memory actor per room; applies, persists, broadcasts.
  - `internal/repository` — all SQL (pgx). Bind parameters only.
  - `internal/api` — REST handlers, middleware, rate limiting.
  - `internal/integration` — full-stack tests against real PostgreSQL.
  - `migrations/` — versioned SQL, embedded and applied at startup by `internal/database`.
- `frontend/` — React 19 + TypeScript (strict) + Vite + Tailwind v4 + Zustand. Served by Nginx in Docker.
- `tools/mapgen/` — Node script that generates the world map.
- `docs/` — architecture, rules, API/protocol, development, roadmap.

## Commands

```bash
docker compose up --build                       # whole stack on :8086 (HTTP_PORT to change)
cd backend && go test ./...                     # engine unit tests (integration tests skip without DB)
TEST_DATABASE_URL=postgres://... go test -race ./...   # + integration tests
cd frontend && npm test && npm run typecheck    # vitest + tsc
cd frontend && E2E_BASE_URL=http://localhost:8086 npm run e2e   # Playwright against a running stack
node tools/mapgen/generate.mjs --preview /tmp/map.svg            # regenerate the map
```

## Rules that must not be broken

1. **Server authority.** The frontend never decides legality, dice, ownership, turn order or victory.
   Client-side helpers (`frontend/src/lib/board.ts`) only drive highlighting.
2. **Engine purity.** `internal/game` must not import HTTP, WebSocket or database packages.
   Every rule change needs a unit test in `internal/game/engine_test.go`.
3. **Atomic state changes.** Game actions go through `realtime.Room.apply`: clone → engine → one transaction
   (idempotency key + optimistic version check + events + projections) → swap in memory → broadcast.
   Never broadcast before commit; never mutate `room.game.State` directly.
4. **Privacy.** Card contents are only sent to their owner (`State.ViewFor`). Log messages must not leak cards.
5. **Migrations.** Schema changes are new files `migrations/NNNN_name.sql`; never edit an applied migration.
6. **No new infrastructure** (Redis, queues, external services) without documenting why in `docs/architecture.md`.

## Conventions

- Go: idiomatic, `log/slog` structured logs, errors wrapped with context, rule violations as `*game.RuleError`
  with stable codes (documented in `docs/api.md`).
- TypeScript: strict, no `any`. Wire types live in `frontend/src/types`. Keep components presentational where
  practical (Board takes props); store logic in `frontend/src/stores`.
- UI: dark board-game aesthetic, tokens in `frontend/src/styles/index.css` (`ink`, `gold`, `sea`). Player
  colours in `frontend/src/lib/colors.ts` must match `lobby.Colors`.
- Update `docs/ROADMAP.md` and the relevant doc when behaviour changes. Do not claim tests pass without running them.
