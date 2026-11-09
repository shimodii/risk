# API and real-time protocol

All endpoints are served under the same origin through Nginx (`http://localhost:8086`).
Errors use one shape:

```json
{ "error": { "code": "room_full", "message": "this room is full" } }
```

## Authentication

`POST /api/guest/session` issues a guest identity and sets the `tc_session` cookie (HTTP-only, `SameSite=Lax`,
`Secure` when `COOKIE_SECURE=true`). The response also contains the token for non-browser clients, which may send
`Authorization: Bearer <token>` instead of the cookie. Tokens are 256-bit random values stored only as SHA-256
hashes; sessions slide (refreshed on use) and expire after `SESSION_TTL_HOURS` of inactivity.

## REST

| Method & path | Auth | Description |
|---|---|---|
| `GET /api/health` | – | `{"status":"ok","database":"ok"}`; 503 when the DB is unreachable. |
| `GET /api/map` | – | Full map document (territories, adjacency, SVG paths, label anchors, sea lanes, continents). |
| `POST /api/guest/session` | – | Body `{"name"}` (1–20 chars). Creates a guest (201) or renames the current one (200). Rate limited. |
| `GET /api/guest/session` | ✓ | `{"player":{id,name}, "active_rooms":[{code,status}]}` |
| `PATCH /api/guest/session` | ✓ | Body `{"name"}`. Renames; lobbies are re-broadcast. |
| `POST /api/rooms` | ✓ | Body (all optional) `{"visibility":"private"|"public","max_players":2-6,"setup_armies_per_turn":1-10,"wild_cards":bool}`. Creator joins as host. Rate limited. |
| `GET /api/rooms` | – | `{"rooms":[{code,host_name,player_count,max_players,created_at}]}` — open public lobbies. |
| `GET /api/rooms/{code}` | – | Room with players. |
| `POST /api/rooms/{code}/join` | ✓ | Join a lobby (idempotent). `409 game_in_progress`, `409 room_full`. Rate limited. |
| `POST /api/rooms/{code}/leave` | ✓ | Leave a lobby/finished room (host passes to the next seat; empty rooms are deleted). Leaving a running game keeps the seat. |
| `GET /api/games/{id}` | – | `{"game": View, "version"}` — participants (by session) see their own cards; others get the spectator view. |
| `GET /api/games/{id}/history?after=&limit=` | – | Public game log, oldest first (`limit` ≤ 500). |

Room codes are 6 characters from `ABCDEFGHJKLMNPQRSTUVWXYZ23456789`.

## WebSocket

`GET /ws?room={code}` — requires a session; the `Origin` must match the host (or `ALLOWED_ORIGINS`).
Messages larger than `WS_MAX_MESSAGE_BYTES` (default 8 KiB) close the connection. Each connection is rate
limited (15 msg/s, burst 30). The server pings every 25 s.

### Envelopes

Client → server:

```json
{ "v": 1, "type": "attack", "request_id": "3f1c…", "payload": { "from_territory": "frost_07", "to_territory": "iron_01", "attacker_dice": 3, "blitz": false } }
```

Server → client:

```json
{ "v": 1, "type": "combat_result", "payload": { … } }
{ "v": 1, "type": "ack", "request_id": "3f1c…", "payload": { "duplicate": false } }
{ "v": 1, "type": "error", "request_id": "3f1c…", "payload": { "code": "not_adjacent", "message": "…" } }
```

`v` is the protocol version (currently 1); other versions are rejected with `unsupported_version`.
Every request gets exactly one `ack` or `error` with its `request_id`. Game actions **require** a
`request_id` (≤ 64 chars); re-sending the same id never applies the action twice (`ack` with
`duplicate: true` plus a fresh `game_state`).

### Client messages

| Type | Payload | When |
|---|---|---|
| `ping` | – | any (`pong` reply) |
| `sync` | – | any; server re-sends `welcome` |
| `set_ready` | `{ready: bool}` | lobby, member |
| `set_color` | `{color: "crimson"|"cobalt"|"jade"|"amber"|"violet"|"rose"}` | lobby |
| `set_name` | `{name}` | any; affects lobbies (game names are snapshots) |
| `update_settings` | `{visibility?, max_players?, setup_armies_per_turn?, wild_cards?}` | lobby, host |
| `start_game` | – | lobby, host, ≥2 players, all others ready |
| `rematch` | – | finished room, host → back to lobby |
| `deploy_armies` | `{territory, count}` | setup / reinforce / attack after a forced trade |
| `attack` | `{from_territory, to_territory, attacker_dice: 1-3, blitz}` | attack |
| `move_armies` | `{count}` (final armies in the conquered territory) | after a conquest |
| `end_attack` | – | attack → fortify |
| `fortify` | `{from_territory, to_territory, count}` | attack/fortify; ends the turn |
| `end_turn` | – | attack/fortify |
| `trade_cards` | `{card_ids: [a, b, c]}` | reinforce, or attack with ≥5 cards |

### Server messages

| Type | Payload |
|---|---|
| `welcome` | `{you, spectator, room: RoomState, game: {game: View, version} | null, log: LogEntry[]}` — on connect and `sync` |
| `room_state` | `RoomState` = room + `players[]` + `presence{playerId: {connected, disconnected_for}}` + `reconnect_grace_seconds` |
| `game_state` | `{game: View, version}` personalised per connection, or `null` after a rematch |
| `log` | `{entries: LogEntry[]}` — `{seq, type, actor, message, data, created_at}` |
| `combat_result` | `{id, from, to, attacker, defender, attacker_dice[], defender_dice[], attacker_losses, defender_losses, rounds, conquered, eliminated?}` |
| `presence` | `{player_id, name, connected}` |
| `ack` / `error` / `pong` | see above |

`View` contains `phase`, `turn`, `current_player_id`, `players[]` (public stats incl. `card_count`),
`territories{id: {owner, armies}}`, `reinforcements`, `setup_placed`, `setup_quota`, `pending_move`,
`deck_count`, `next_set_value`, `last_combat`, `winner_id`, timestamps, `settings` and `my_cards`
(only the viewer's own cards).

Log event types: `game_started`, `setup_turn`, `setup_complete`, `turn_started`, `armies_deployed`,
`phase_changed`, `combat`, `territory_conquered`, `continent_captured`, `armies_moved`, `fortified`,
`cards_traded`, `card_bonus`, `card_earned`, `player_eliminated`, `turn_ended`, `auto_turn`, `game_finished`.

### Error codes

Rules: `not_your_turn`, `wrong_phase`, `unknown_territory`, `not_owner`, `invalid_count`, `not_adjacent`,
`invalid_target`, `not_enough_armies`, `invalid_dice`, `pending_move`, `no_pending_move`, `must_deploy`,
`must_trade`, `invalid_cards`, `not_connected`, `game_over`, `not_in_game`, `eliminated`.

Lobby: `room_not_found`, `room_full`, `game_in_progress`, `not_member`, `not_host`, `color_taken`,
`invalid_color`, `invalid_settings`, `not_enough_players`, `players_not_ready`, `not_finished`.

Protocol: `invalid_message`, `invalid_payload`, `unknown_type`, `unsupported_version`, `invalid_request_id`,
`spectator`, `no_game`, `rate_limited`, `invalid_name`, `conflict`, `internal`; fatal (connection closed):
`room_closed`, `left_room`.
