# Roadmap

Status of the phases defined in the specification (`docs/SPECIFICATION.md`). ✅ = implemented **and** covered by tests or verified on the
running Docker stack.

## Phase 1 — Foundation ✅
- [x] Repository layout (backend / frontend / tools / docs)
- [x] PostgreSQL with persistent volume, health checks on all three services
- [x] Nginx serving the SPA and proxying `/api` and `/ws` (WebSocket upgrade, SPA fallback)
- [x] `docker compose up --build` from a clean state (verified after `docker compose down -v`)

## Phase 2 — Game engine ✅
- [x] Generated original world map: 42 territories, 6 continents, sea lanes; validated graph
- [x] Setup: random even distribution, starting armies by player count, sequential placement, random first player
- [x] Reinforcement incl. continent bonuses
- [x] Attack with server dice, tie → defender, blitz
- [x] Conquest with mandatory army movement
- [x] Fortification through friendly chains, once per turn
- [x] Cards: deck, earning, sets (incl. wilds), escalating values, territory bonus, forced trades, transfer on elimination
- [x] Elimination, domination victory, standings
- [x] Passive auto-play for absent players
- Tests: 28 unit tests in `internal/game`

## Phase 3 — Multiplayer ✅
- [x] Guest sessions (hashed tokens, HTTP-only cookie, bearer for tools)
- [x] Rooms: create / join / leave / host transfer / ready / colours / settings / public listing / rematch
- [x] WebSocket protocol with envelopes, versioning, request IDs, size limits, rate limits, origin checks
- [x] Authoritative actions: validate → clone → transactional persist (idempotency + optimistic version) → broadcast
- [x] Reconnection with full snapshot, presence, grace period
- [x] Restore of unfinished games after restart (tested in-process and by restarting the Docker container)
- Tests: 16 integration tests incl. a complete 3-player game to victory via the protocol

## Phase 4 — Frontend ✅
- [x] Landing page (logo, create/join, instructions, public rooms, resume)
- [x] Lobby (code, invite link, players, colours, readiness, connection, host, settings, start)
- [x] Interactive SVG board (ownership colours, army badges, hover/selection, target highlights, combat arrow, zoom/pan)
- [x] Player panel, game log, action panel per phase, card hand
- [x] Combat dialog with dice animation, conquest move dialog, fortify dialog, spectator combat banner
- [x] Victory screen (winner, territories, armies, duration, standings, back to lobby)
- [x] Responsive layout (desktop, tablet, phone)
- Tests: 28 Vitest unit/component tests

## Phase 5 — Polish ✅
- [x] Animations (dice, badge pops, pulsing targets, toasts), loading/error/empty states
- [x] Request resend on reconnect; toasts for presence and rejected actions
- [x] Concurrency and reconnection tests

## Phase 6 — Final validation ✅
- [x] `go vet`, `go test -race` (unit + integration) — passing
- [x] `tsc -b`, `vitest run` — passing
- [x] Docker build from scratch — passing
- [x] Playwright E2E with two browser contexts — passing
- [x] Backend restart during a live game — state preserved, clients reconnect, play continues
- [x] No errors/warnings in backend logs during the runs

## Known limitations
- Two-player games have no neutral army; defender dice are chosen automatically (always maximum).
- A single backend instance owns the room actors. Multiple instances would stay *correct* (optimistic
  versioning, row locks) but clients on different instances would not see each other's broadcasts.
- One guest identity per browser profile (cookie-based); use a private window for a second local seat.
- No chat, no turn timer for connected players, no accounts.

## Ideas for later
- Chat and emotes; turn timers; AI opponents (the auto-play hook is a starting point)
- Pinch-zoom on touch devices; colour-blind friendly patterns on territories
- Game replays from `game_events`
