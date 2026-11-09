# Architecture

```text
Browser ──HTTP/WS──▶ :8086 ──▶ Nginx :8080 (frontend container)
                      ├── /           static React build (SPA fallback to index.html)
                      ├── /api/*  ──▶ Go backend :8000  (REST)
                      └── /ws     ──▶ Go backend :8000  (WebSocket upgrade)
                                         │
                                         ├── realtime.Hub ── Room actors (in memory, one per active room)
                                         │        └── game.Engine (pure rules)
                                         └── repository ──▶ PostgreSQL (volume pgdata)
```

Only the frontend container publishes a port. PostgreSQL is reachable only on the Compose network.

## Backend packages

| Package | Responsibility |
|---|---|
| `game` | Map validation, game state, every rule, dice, cards, standings, passive auto-play. No I/O. |
| `lobby` | Room lifecycle (create/join/leave/ready/colour/settings/start/rematch). Every mutation runs in a transaction holding `SELECT … FOR UPDATE` on the room row. |
| `realtime` | WebSocket protocol, per-room actor, presence, reconnection grace, auto-play ticker, broadcasting. |
| `repository` | SQL. Snapshot + projections + events + idempotency keys. |
| `auth` | Guest identities: 256-bit random tokens, SHA-256 hashed at rest, HTTP-only `SameSite=Lax` cookie. |
| `api` | REST routes (Go 1.22 pattern mux), request logging, panic recovery, per-IP rate limits. |
| `database` | Connection with readiness retry, advisory-locked migration runner. |

## Game action pipeline

Each room has one `Room` actor; its mutex serialises every message for that room.
For a game action (`deploy_armies`, `attack`, …):

1. **Authenticate** — the WebSocket was opened with a session cookie (or bearer token); the player ID comes
   from the session, never from the payload.
2. **Identify room / membership** — non-members are spectators and cannot act.
3. **Validate** — `request_id` required; the engine validates turn, phase and all rule constraints.
4. **Apply** to a deep *clone* of the state.
5. **Persist in one transaction**:
   `INSERT action_requests` (idempotency, duplicate → no-op) →
   `UPDATE games … WHERE version = $expected` (optimistic concurrency) →
   append `game_events` → rewrite projections (`territories`, `game_players`, `territory_cards`) →
   mark the room finished on victory.
6. **Swap** the clone in as the authoritative in-memory state only after commit.
7. **Broadcast** `combat_result` (if any), a personalised `game_state` per connection, then `log`; finally `ack`.

If the version check fails (another backend instance wrote first) the room reloads from the database and
the client receives `conflict` plus the fresh state. If the engine rejects the action nothing is written.

## Persistence model

- `games.state` (JSONB) is the authoritative snapshot, including the shuffled deck; `games.version` provides
  optimistic locking.
- `territories`, `game_players`, `territory_cards` are relational projections written in the same
  transaction, so ownership/armies/cards are queryable and always consistent with the snapshot.
- `game_events` is the public, append-only game log (`GET /api/games/{id}/history`).
- `action_requests` stores `(game, player, request_id)` so retried requests are applied at most once.

**Restart recovery:** nothing needs to be in memory. When a client connects to a room the actor loads the
room and its current game snapshot from PostgreSQL and play continues (integration test
`TestGameSurvivesServerRestart`).

## Reconnection and absent players

- The client reconnects with exponential backoff; the server sends a full `welcome` snapshot (room, personalised
  game view, last 100 log entries). Requests in flight during the drop are re-sent with the same `request_id`,
  which the idempotency table makes safe.
- Presence is tracked per player (multiple tabs count as one player). Disconnects broadcast `presence`.
- A disconnected player is **never eliminated** for being away. If it is their turn and they have been gone for
  longer than `RECONNECT_GRACE_SECONDS`, the room's ticker plays a *passive* turn for them (place armies on the
  most threatened border, trade cards if forced, no attacks, end turn) so the game is not blocked.

## Concurrency hazards considered

| Hazard | Mitigation |
|---|---|
| Two actions on one game at once (tabs, double clicks) | Per-room mutex; verified by `TestConcurrentActionsKeepStateConsistent`. |
| Multiple backend instances | `games.version` optimistic check; rooms use row locks. |
| Client retries after timeouts / reconnects | `action_requests` idempotency keys (`TestDuplicateRequestIsAppliedOnce`). |
| Concurrent joins overfilling a room | Room row lock (`TestConcurrentJoinsNeverOverfill`); unique `(room, color)`. |
| Slow WebSocket consumer blocking a room | Non-blocking per-client send buffer; slow clients are dropped and reconnect. |
| Partial writes | Clone-then-commit; memory only updated after a successful commit. |

## Frontend

- `stores/room.ts` holds the server-authoritative snapshot (`room`, `game`, `log`, `combat`) and local UI state
  (`selected`, `target`). `applyMessage` is a pure reducer over server messages (unit tested).
- `services/socket.ts` — WebSocket client with backoff, request/ack correlation and resend-on-reconnect.
- `components/board/Board.tsx` — data-driven SVG: ocean, coast glow, continent shadows, sea lanes, territories
  filled with owner gradients, terrain texture, highlight layers, combat arrow, army badges; wheel/drag zoom
  and zoom buttons for tablets.
- `hooks/useGameInteraction.ts` — maps phase + selection to highlights and click behaviour (presentation only).

## Decisions and deviations

- **Map delivery:** the board is generated offline (`tools/mapgen`, d3-delaunay) into one JSON document embedded
  in the backend (rules use adjacency/continents) and served to the frontend via `GET /api/map`. One source of
  truth, no duplication across build contexts.
- **Routing:** Go standard library `http.ServeMux` method patterns instead of a router dependency.
- **Migrations:** a ~80-line embedded runner (versioned `.sql` files, `schema_migrations`, advisory lock)
  instead of an external migration tool. Migrations are explicit files, not ORM auto-schema.
- **Runtime image:** backend runs from `scratch` as a non-root UID; the binary embeds migrations and the map.
- **Fonts:** bundled via Fontsource so the app works fully offline.
- No Redis or other infrastructure: a single backend instance holds room actors; PostgreSQL is the source of truth.
