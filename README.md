<div align="center">

# Territory Conquest

**A real-time multiplayer strategy board game for 2–6 players, in the browser.**

Raise armies, seize continents and outwit your friends across the shattered world of *Aetheria*.

![Go](https://img.shields.io/badge/Go-1.25+-00ADD8?logo=go&logoColor=white)
![React](https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=black)
![TypeScript](https://img.shields.io/badge/TypeScript-strict-3178C6?logo=typescript&logoColor=white)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-18-4169E1?logo=postgresql&logoColor=white)
![Docker Compose](https://img.shields.io/badge/Docker-Compose-2496ED?logo=docker&logoColor=white)

![The game board](docs/images/board.png)

</div>

## Quick start

All you need is Docker with the Compose plugin.

```bash
git clone https://github.com/shimodii/risk.git
cd risk
docker compose up --build
```

Open **http://localhost:8086**, pick a name, create a game and share the invitation link. That's it — no
database setup, no `npm install`, no accounts.

> Port 8086 taken? Run `HTTP_PORT=9000 docker compose up --build`, or copy `.env.example` to `.env` and edit it.

To play with friends on your network, send them `http://<your-LAN-IP>:8086/room/<CODE>`.
Each browser profile is one player — to try two seats on one computer, use a private window or a second browser.

| ![Main menu](docs/images/home.png) | ![Lobby](docs/images/lobby.png) | ![Battle](docs/images/battle.png) |
|---|---|---|
| **Main menu** — create or join a game, browse public rooms | **Lobby** — invite link, colours, readiness, host settings | **Battle** — server-rolled dice, casualties, blitz |

## Features

- **Original world map** — 42 territories on 6 continents with land borders and sea lanes, generated
  procedurally and rendered as an interactive SVG with zoom and pan.
- **Complete rules** — random territory deal, turn-by-turn initial placement, reinforcements with continent
  bonuses, attacks with up to 3 vs 2 dice, conquest moves, fortification, territory cards with escalating
  trade values, elimination and world domination.
- **Real-time multiplayer** — private or public rooms, invitation links, colour picking, ready checks,
  spectators and rematches. Every move appears instantly for everyone.
- **Fair by design** — the server is the only authority: it rolls the dice, validates every action and
  decides who wins. The browser only sends requests.
- **Resilient** — close the tab, lose Wi-Fi or restart the server: the game is stored in PostgreSQL and you
  reconnect right where you left off. A player who stays away doesn't block the table — after a grace period
  their turns are played passively for them (they are never eliminated for being offline).
- **Polished board-game feel** — dark, textured interface, animated dice, live combat banners, a game
  chronicle and a results screen with final standings. Works on desktop, tablet and phone.

## How to play

1. **Gather your rivals.** Create a room and share the link. Everyone picks a colour and readies up; the host starts.
2. **Divide the world.** Territories are dealt at random. Players take turns placing their starting armies.
3. **Reinforce.** Each turn you receive `max(3, territories ÷ 3)` armies plus bonuses for every continent you fully control.
4. **Attack.** From a territory with at least two armies, attack a neighbour. Highest dice are compared in pairs; ties go to the defender.
5. **Fortify.** End your turn by moving armies once between connected territories you own.
6. **Conquer.** Capture land during your turn to earn a card; trade sets for ever larger reinforcements. Hold all 42 territories to win.

The full rulebook, including every edge case, is in [docs/game-rules.md](docs/game-rules.md).

## Architecture

```text
Browser ──▶ :8086 ──▶ Nginx (frontend container)
                        ├── /        React single-page app
                        ├── /api  ─▶ Go backend — REST: sessions, rooms, history
                        └── /ws   ─▶ Go backend — WebSocket: game actions & live updates
                                        ├── rules engine (pure Go, no I/O)
                                        └── PostgreSQL (persistent volume)
```

| Layer | Technology |
|---|---|
| Frontend | React 19, TypeScript (strict), Vite, Tailwind CSS v4, Zustand, SVG |
| Backend | Go, standard-library HTTP router, gorilla/websocket, pgx, `log/slog` |
| Storage | PostgreSQL 18 with versioned SQL migrations |
| Delivery | Docker multi-stage builds, Nginx reverse proxy, Docker Compose with health checks |

Every game action follows the same path: authenticate the player, validate it against the current phase and
rules, apply it to a copy of the state, save it in a single database transaction (with optimistic locking and
duplicate-request protection), and only then broadcast the result. See [docs/architecture.md](docs/architecture.md)
for the details.

## Project layout

```text
backend/            Go service
  cmd/server/         entry point
  internal/game/      rules engine and the embedded world map
  internal/realtime/  WebSocket hub, one actor per room
  internal/lobby/     rooms and game start
  internal/api/       REST endpoints
  internal/…          auth, config, database, repository, integration tests
  migrations/         SQL schema migrations
frontend/           React app, Nginx config, Playwright end-to-end tests
tools/mapgen/       world map generator
docs/               architecture, rules, API, development guide, roadmap, original specification
```

## Configuration

Every setting has a working default; copy `.env.example` to `.env` to change them.

| Variable | Default | Description |
|---|---|---|
| `HTTP_PORT` | `8086` | Port the app is published on |
| `POSTGRES_DB` / `POSTGRES_USER` / `POSTGRES_PASSWORD` | `territory_conquest` / `game_user` / `change_me` | Database credentials |
| `DATABASE_URL` | built from the above | Backend connection string — keep it in sync with the credentials |
| `RECONNECT_GRACE_SECONDS` | `120` | How long a disconnected player may be away before their turns are auto-played |
| `SESSION_TTL_HOURS` | `720` | How long an idle guest session stays valid |
| `COOKIE_SECURE` | `false` | Set to `true` when serving over HTTPS |
| `ALLOWED_ORIGINS` | – | Extra allowed WebSocket origins (the app's own host is always allowed) |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |

The database is only reachable inside the Compose network; only the web port is exposed.

## Everyday commands

```bash
docker compose up -d --build   # start in the background
docker compose logs -f         # follow logs
docker compose down            # stop (games are kept)
docker compose down -v         # stop and delete all game data
```

## Development and tests

```bash
# Backend: rules engine unit tests
cd backend && go test ./internal/game

# Backend: integration tests against a real PostgreSQL (rooms, concurrency,
# reconnection, restart recovery and a complete game played to victory)
TEST_DATABASE_URL='postgres://user:pass@localhost:5432/db?sslmode=disable' go test -race ./...

# Frontend: unit/component tests and type checking
cd frontend && npm install && npm test && npm run typecheck

# End-to-end: two independent browsers play a turn against the running stack
cd frontend && npx playwright install chromium && npm run e2e
```

Running services outside Docker, regenerating the map and more are covered in
[docs/development.md](docs/development.md).

## Documentation

| Document | Contents |
|---|---|
| [docs/game-rules.md](docs/game-rules.md) | The rules exactly as implemented, plus assumptions |
| [docs/architecture.md](docs/architecture.md) | Components, action pipeline, persistence, concurrency and reconnection design |
| [docs/api.md](docs/api.md) | REST endpoints, WebSocket protocol, message types and error codes |
| [docs/development.md](docs/development.md) | Local setup, configuration, testing and map generation |
| [docs/ROADMAP.md](docs/ROADMAP.md) | Implementation status, known limitations, ideas |
| [docs/SPECIFICATION.md](docs/SPECIFICATION.md) | The original product specification |

## Known limitations

- Two-player games have no neutral third army, and the defender always rolls the maximum dice allowed.
- There is no chat, turn timer or account system — players join as guests.
- Live games are handled by a single backend instance.

## Credits

Territory Conquest is inspired by classic territory-conquest board games. The world of Aetheria, its map,
names, artwork and interface are original to this project.
