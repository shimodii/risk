# Territory Conquest
### A Real-Time Multiplayer Strategy Board Game

Build a complete, browser-based, multiplayer strategy board game inspired by the classic Risk territory-conquest gameplay.

The application must be fully functional, visually polished, responsive, and deployable using Docker Compose.

The primary deployment requirement is:

```bash
docker compose up --build
```

After the containers start, users must be able to open the application in their browsers, create multiplayer rooms, invite friends, and play complete games without requiring any external services.

---

# 1. Product Vision

Create a web-based territory-conquest strategy game where 2–6 players compete to control territories, conquer continents, manage armies, and eliminate opponents.

The application should provide:

- Real-time multiplayer gameplay.
- Private game rooms with shareable invitation codes.
- Interactive world map.
- Turn-based gameplay.
- Territory ownership and army management.
- Dice-based combat.
- Reinforcement and fortification mechanics.
- Player elimination and victory detection.
- Persistent game state.
- Reconnection support.
- Spectator-friendly game information.
- Responsive user interface.

The application should feel like a polished digital board game, not an administration dashboard.

## 1.1 Product Identity

Working title: Territory Conquest.

Use an original visual identity, original world map, original territory names, and original interface assets.

Do not use copyrighted Risk board artwork, logos, or proprietary assets.

The game mechanics can follow familiar Risk-style territory-conquest rules.

---

# 2. Technology Stack

Use the following technologies unless there is a compelling technical reason to change something. Document any proposed deviation before implementing it.

## Frontend

- React
- TypeScript
- Vite
- Tailwind CSS
- Zustand for client-side state management
- SVG for the interactive game board
- WebSocket client for real-time communication

## Backend

- Go
- REST API for authentication, room management, and other non-real-time operations.
- WebSockets for real-time game communication.
- PostgreSQL for persistent storage.
- Structured logging.
- Database migrations.

## Infrastructure

- Docker
- Docker Compose
- Multi-stage Docker builds
- Nginx as the frontend web server and reverse proxy.
- PostgreSQL container with persistent volume.

Avoid introducing Redis or additional infrastructure unless the implementation genuinely requires it.

The initial deployment must work with only Docker Compose.

---

# 3. Application Architecture

Use a modular architecture with clear separation of responsibilities.

```text
                    Browser
                       |
                       |
                 Nginx :8080
                       |
              +--------+--------+
              |                 |
           Frontend          Go API
           React/Vite       REST + WS
                                |
                         +------+------+
                         |             |
                      Game Engine   PostgreSQL
                         |
                    Game State
```

Recommended repository structure:

```text
territory-conquest/
│
├── README.md
├── CLAUDE.md
├── docker-compose.yml
├── .env.example
├── .gitignore
│
├── frontend/
│   ├── Dockerfile
│   ├── nginx.conf
│   ├── package.json
│   ├── vite.config.ts
│   ├── index.html
│   │
│   └── src/
│       ├── app/
│       ├── components/
│       │   ├── board/
│       │   ├── lobby/
│       │   ├── game/
│       │   ├── player/
│       │   └── common/
│       │
│       ├── pages/
│       ├── hooks/
│       ├── services/
│       ├── stores/
│       ├── types/
│       ├── styles/
│       └── main.tsx
│
├── backend/
│   ├── Dockerfile
│   ├── go.mod
│   │
│   ├── cmd/
│   │   └── server/
│   │       └── main.go
│   │
│   ├── internal/
│   │   ├── api/
│   │   ├── auth/
│   │   ├── config/
│   │   ├── database/
│   │   ├── game/
│   │   ├── lobby/
│   │   ├── realtime/
│   │   ├── repository/
│   │   └── services/
│   │
│   └── migrations/
│
└── docs/
    ├── architecture.md
    ├── game-rules.md
    ├── api.md
    └── development.md
```

You can adjust the directory structure if necessary, but maintain separation between the frontend, backend, game engine, persistence, and real-time communication.

---

# 4. Game Board

The game board is the central component of the application.

Create an original fictional world containing:

- 42 territories.
- 6 continents.
- Multiple territories per continent.
- Defined adjacency relationships between territories.
- Continent bonuses.

The map must be implemented as an interactive SVG.

## 4.1 Map Requirements

Each territory must have:

- A unique identifier.
- A display name.
- A continent identifier.
- SVG geometry or a polygon representation.
- Adjacent territory identifiers.
- Current owner.
- Current army count.

Example territory representation:

```json
{
  "id": "north_01",
  "name": "Frostfall",
  "continent": "northern_reaches",
  "adjacent": ["north_02", "central_01"],
  "owner_id": null,
  "armies": 0
}
```

This is an illustrative representation, not a hardcoded game state.

## 4.2 Map Interaction

Users must be able to:

- Click territories.
- Select their own territories.
- Select enemy territories.
- See territory ownership through player colors.
- See army counts directly on the map.
- Highlight adjacent territories.
- Highlight valid attack targets.
- Highlight valid fortification destinations.
- View territory information on selection.

Provide clear visual feedback for:

- Selected territory.
- Hovered territory.
- Current player's territories.
- Enemy territories.
- Valid attack targets.
- Last combat result.

The map must remain usable on desktop and tablet screens.

Avoid making the entire board a collection of tiny buttons.

## 4.3 Map Quality

The board should be visually attractive and geographically coherent.

Do not use a collection of random rectangles as territories.

Create an actual connected fictional world map with recognizable continent shapes and territory boundaries.

All territories must be reachable through the graph, and the graph must contain valid adjacency relationships.

Validate that adjacency is symmetric unless a specific gameplay rule explicitly requires otherwise.

---

# 5. Game Rules

Implement a complete playable Risk-inspired game.

## 5.1 Game Configuration

Support:

- Minimum players: 2.
- Maximum players: 6.
- Private rooms.
- Public rooms.
- Shareable room codes.
- Player colors.
- Host-controlled game settings.

Players can join a room using an invitation code.

The host can start the game once the minimum number of players is ready.

## 5.2 Game Phases

The game must support the following phases:

1. Lobby.
2. Initial territory distribution.
3. Initial army placement.
4. Reinforcement.
5. Attack.
6. Fortification.
7. Victory.

Maintain an explicit server-side game phase.

The frontend must never independently determine whether an action is legal.

## 5.3 Initial Setup

When the game starts:

1. Randomize the territory distribution.
2. Assign territories to all players as evenly as possible.
3. Assign initial armies based on the number of players.
4. Allow players to deploy their remaining starting armies.
5. Determine the first player randomly.

Use the following starting army counts:

| Players | Starting armies |
|---|---:|
| 2 | 40 |
| 3 | 35 |
| 4 | 30 |
| 5 | 25 |
| 6 | 20 |

Initial placement must be sequential.

## 5.4 Reinforcement Phase

At the beginning of each player's turn, calculate reinforcement armies:

```text
Territory bonus = max(3, floor(territories_owned / 3))
```

Add continent bonuses for fully controlled continents.

The exact continent bonuses should be defined in the map configuration.

Players must deploy all available reinforcement armies before proceeding to attack.

The backend must validate every placement.

## 5.5 Attack Phase

Players can attack an adjacent territory owned by another player.

Attack requirements:

- The attacking territory must belong to the current player.
- The defending territory must belong to another active player.
- The territories must be adjacent.
- The attacking territory must contain at least two armies.
- The attacker must leave at least one army behind.

Dice rules:

- Attacker can roll up to 3 dice.
- Defender can roll up to 2 dice.
- Attacker cannot roll more dice than the number of armies available to attack.
- Defender cannot roll more dice than the number of armies defending.

Compare the highest dice values first.

For each comparison:

- Higher attacker value: defender loses one army.
- Higher defender value: attacker loses one army.
- Ties favor the defender.

The backend must generate the dice results.

Do not trust dice results supplied by the frontend.

## 5.6 Conquering Territories

When the defending territory has zero armies:

- The attacker conquers the territory.
- Ownership changes to the attacking player.
- The attacker must move at least the number of armies used in the final attack into the conquered territory.
- The attacker may move additional available armies.
- The attacking territory must retain at least one army.

The frontend should provide a clear army movement interface.

## 5.7 Fortification Phase

At the end of a turn, the player may move armies between their territories.

For the initial implementation, allow fortification between territories connected through a continuous path of territories owned by that player.

Requirements:

- Source and destination must belong to the current player.
- At least one army must remain in the source territory.
- The destination must be reachable through friendly territories.
- Fortification can happen only once per turn.

After fortification, the turn passes to the next active player.

## 5.8 Player Elimination

A player is eliminated when they lose all territories.

When eliminated:

- Remove them from the active turn order.
- Update their player status.
- Transfer any applicable cards according to the card rules.
- Notify all connected players.

If only one active player remains, declare that player the winner.

## 5.9 Cards

Implement a basic territory-card system.

Cards are earned when a player conquers at least one territory during their turn.

Use three card symbols:

- Infantry.
- Cavalry.
- Artillery.

Implement card trading sets:

- Three cards with the same symbol.
- One of each symbol.
- Any three cards, if the rules permit wild cards.

Use a progressively increasing reinforcement value for successive sets.

The card deck should be shuffled on the server.

Cards must not be visible to other players unless explicitly revealed.

If card trading is not fully implemented in the initial milestone, document the limitation rather than pretending the feature works.

## 5.10 Victory Condition

The default game mode is domination.

A player wins when they control all territories belonging to the map.

Victory must be determined by the backend.

Provide a victory screen showing:

- Winner.
- Final territory count.
- Final army count.
- Game duration.
- Final player standings.

---

# 6. Multiplayer System

Multiplayer is a core requirement, not an optional future feature.

Use WebSockets for real-time communication.

## 6.1 Player Identity

For the initial version, support guest players.

A guest can:

- Enter a username.
- Join a room.
- Participate in a game.
- Reconnect after a temporary disconnection.

Generate a unique guest identifier and a secure session token.

Do not require registration or external authentication.

Never use a client-supplied player ID as proof of identity.

## 6.2 Room Management

Users must be able to:

- Create a room.
- Join a room using a code.
- Leave a room.
- See connected players.
- See player readiness.
- Change their display name before joining a game.
- Start a game if they are the host.
- Copy and share an invitation link.

Example:

```text
http://localhost:8080/room/ABCD12
```

The invitation link should open the appropriate room.

## 6.3 Real-Time Updates

Broadcast relevant game updates to all players in the room.

Examples:

- Player joined.
- Player disconnected.
- Player reconnected.
- Player ready.
- Game started.
- Territory ownership changed.
- Armies deployed.
- Attack initiated.
- Dice rolled.
- Territory conquered.
- Player eliminated.
- Turn changed.
- Game finished.

The frontend should update without requiring page refreshes.

## 6.4 Reconnection

Support temporary network disconnections.

When a player reconnects:

1. Validate their session token.
2. Restore their identity.
3. Associate them with their existing room.
4. Retrieve the latest authoritative game state.
5. Resume normal gameplay.

A disconnected player must not automatically lose the game.

Implement a reasonable reconnection grace period configurable through environment variables.

## 6.5 Server Authority

The backend must be authoritative.

The client can request actions, but the backend decides whether they are valid.

Examples:

```text
deploy_armies
attack
move_armies
end_turn
trade_cards
```

For every action:

1. Authenticate the player.
2. Identify their room.
3. Verify that they are allowed to act.
4. Validate the current game phase.
5. Validate all gameplay constraints.
6. Apply the state transition.
7. Persist the updated state.
8. Broadcast the result.

Never trust frontend calculations for combat, turn order, dice, ownership, or victory.

---

# 7. User Interface

The UI must feel like a polished strategy board game.

Avoid generic admin dashboard designs.

Use a dark strategy-game aesthetic with:

- Dark charcoal backgrounds.
- Subtle textures.
- Distinct player colors.
- Clear typography.
- Subtle transitions.
- Carefully designed panels.
- High-contrast territory ownership.
- Clear action feedback.

## 7.1 Main Menu

Create a landing page with:

- Game logo.
- Create Game button.
- Join Game button.
- Game instructions.
- Optional public rooms section.

## 7.2 Lobby

Display:

- Room code.
- Share invitation link.
- Player list.
- Player colors.
- Connection status.
- Ready status.
- Host indicator.
- Game settings.
- Start Game button.

## 7.3 Main Game Screen

Suggested layout:

```text
+-------------------------------------------------------+
| LOGO                 ROOM CODE       TURN INFORMATION |
+-------------------------------------------------------+
|                                                       |
| PLAYER PANEL                  GAME BOARD              |
|                                                       |
| Player 1                     Interactive SVG          |
| Player 2                                               |
| Player 3                                               |
| Player 4                                               |
|                                                       |
|                                                       |
+-------------------------------------------------------+
| GAME LOG             ACTION PANEL                     |
|                     Reinforce / Attack / Fortify      |
+-------------------------------------------------------+
```

Adapt the layout to screen size.

The board should receive the majority of available screen space.

## 7.4 Player Panel

Display:

- Player name.
- Player color.
- Number of territories.
- Total armies.
- Connection status.
- Current turn indicator.
- Elimination status.

## 7.5 Game Log

Show a chronological history of important events.

Examples:

- Amir conquered Frostfall.
- Player 2 deployed 3 armies.
- Player 3 lost 2 armies in combat.
- Player 1 conquered the Eastern Territories.

Do not expose private player information in the public game log.

## 7.6 Combat Interface

When a player selects an attack target, display:

- Attacking territory.
- Defending territory.
- Available attacking armies.
- Defending armies.
- Dice selection.
- Combat animation.
- Dice results.
- Casualties.
- Conquest result.

Dice animations are presentation only. Actual results must come from the server.

---

# 8. API Design

Use REST for room management and HTTP operations.

Use WebSockets for game actions and real-time communication.

Suggested REST endpoints:

```text
GET    /api/health

POST   /api/guest/session

POST   /api/rooms
GET    /api/rooms
GET    /api/rooms/{roomID}
POST   /api/rooms/{roomID}/join
POST   /api/rooms/{roomID}/leave

GET    /api/games/{gameID}
GET    /api/games/{gameID}/history
```

WebSocket endpoint:

```text
GET /ws
```

Use a documented message envelope.

Example client action:

```json
{
  "type": "attack",
  "request_id": "unique-request-id",
  "payload": {
    "from_territory": "north_01",
    "to_territory": "central_01",
    "attacker_dice": 3
  }
}
```

Example server event:

```json
{
  "type": "combat_result",
  "payload": {
    "attacker_dice": [6, 4, 2],
    "defender_dice": [5, 3],
    "attacker_losses": 0,
    "defender_losses": 2
  }
}
```

Implement:

- Message validation.
- Error responses.
- Request IDs.
- Event versioning.
- Connection authentication.
- Message size limits.

Document all message types in `docs/api.md`.

---

# 9. Database

Use PostgreSQL.

Implement migrations instead of relying on automatic schema creation at application startup.

Suggested entities:

- players
- rooms
- room_players
- games
- territories
- game_players
- game_events
- territory_cards

Persist:

- Game state.
- Room configuration.
- Player membership.
- Territory ownership.
- Army counts.
- Current turn.
- Current phase.
- Card ownership.
- Game history.
- Game status.

Game state changes must be atomic.

Use database transactions to prevent concurrent actions from corrupting game state.

Use optimistic concurrency or row locking where appropriate.

Do not rely exclusively on in-memory game state.

The server must be able to restore an unfinished game after restarting.

---

# 10. Security and Reliability

Implement basic production-quality security.

Requirements:

- Secure random session tokens.
- HTTP-only cookies where appropriate.
- Origin validation for WebSockets.
- Input validation.
- SQL injection prevention.
- Rate limiting for sensitive endpoints.
- Room access validation.
- No secret values in frontend code.
- No trust in client-side game state.
- No trust in client-generated dice.
- Proper error handling.
- Graceful shutdown.
- Structured logs.

Use environment variables for configuration.

Never commit secrets.

---

# 11. Docker Deployment

This is one of the most important requirements.

The entire application must run using Docker Compose.

Required services:

```text
frontend
backend
postgres
```

The frontend container should run Nginx.

Nginx must:

- Serve the React application.
- Proxy `/api` requests to the backend.
- Proxy `/ws` requests to the backend.
- Support WebSocket upgrades.
- Handle frontend SPA routing.

PostgreSQL must use a persistent Docker volume.

The backend must wait for PostgreSQL readiness before performing database-dependent operations.

Use health checks for all services.

## 11.1 Required Commands

The following commands must work.

Build and start:

```bash
docker compose up --build
```

Start in background:

```bash
docker compose up -d --build
```

View logs:

```bash
docker compose logs -f
```

Stop:

```bash
docker compose down
```

Stop and remove database data:

```bash
docker compose down -v
```

Do not make the last command necessary for normal shutdown.

## 11.2 Environment Configuration

Provide `.env.example`.

Include sensible defaults for local development.

Example:

```env
APP_ENV=development

HTTP_PORT=8080

POSTGRES_DB=territory_conquest
POSTGRES_USER=game_user
POSTGRES_PASSWORD=change_me

DATABASE_URL=postgres://game_user:change_me@postgres:5432/territory_conquest?sslmode=disable

RECONNECT_GRACE_SECONDS=120
```

The application should work with the default local configuration after copying `.env.example` to `.env`.

Do not expose database ports publicly by default.

Only expose the application through the frontend service.

## 11.3 Deployment Acceptance Criteria

A fresh machine with Docker and Docker Compose installed must be able to:

1. Clone the repository.
2. Copy `.env.example` to `.env`.
3. Run `docker compose up --build`.
4. Open `http://localhost:8080`.
5. Create a room.
6. Open another browser or device.
7. Join the same room.
8. Start a game.
9. Play and complete a game.

No additional manual database setup, frontend installation, or backend installation should be necessary.

---

# 12. Testing

Implement automated tests.

## Backend

Unit tests for:

- Reinforcement calculations.
- Continent bonuses.
- Valid and invalid attacks.
- Dice comparisons.
- Territory conquest.
- Army movement.
- Fortification paths.
- Player elimination.
- Victory detection.
- Card trading.
- Turn transitions.

Integration tests for:

- Database persistence.
- Room creation.
- Joining rooms.
- Multiple WebSocket connections.
- Reconnection.
- Concurrent game actions.
- Game restoration after server restart.

## Frontend

Test:

- Room creation and joining.
- Lobby interactions.
- Map selection.
- Player panels.
- Game phases.
- Combat interface.
- Real-time state updates.

## End-to-End

Create an automated scenario with at least two players.

The scenario must:

1. Create a room.
2. Join with a second player.
3. Start the game.
4. Deploy armies.
5. Perform an attack.
6. Complete a turn.
7. Verify that both clients see consistent state.

---

# 13. Development Methodology

Do not attempt to implement everything in one unstructured coding pass.

Work incrementally.

## Phase 1: Foundation

- Initialize repository.
- Create frontend and backend.
- Configure PostgreSQL.
- Configure Docker Compose.
- Configure Nginx.
- Implement health checks.
- Verify one-command deployment.

Deliverable: Application loads in the browser.

## Phase 2: Game Engine

- Implement map data.
- Implement territory graph.
- Implement game state.
- Implement initial setup.
- Implement reinforcement.
- Implement attack and dice.
- Implement conquest.
- Implement fortification.
- Implement victory conditions.

Deliverable: Fully tested game engine.

## Phase 3: Multiplayer

- Implement guest sessions.
- Implement rooms.
- Implement WebSockets.
- Implement authoritative game actions.
- Implement event broadcasting.
- Implement reconnection.
- Implement persistence and recovery.

Deliverable: Multiple browsers can play the same game.

## Phase 4: Frontend

- Implement landing page.
- Implement lobby.
- Implement SVG map.
- Implement player panels.
- Implement combat UI.
- Implement game log.
- Implement turn transitions.
- Implement responsive layouts.

Deliverable: Complete playable UI.

## Phase 5: Polish

- Add animations.
- Improve interaction feedback.
- Add card mechanics.
- Add game history.
- Improve error handling.
- Add loading states.
- Test reconnection and concurrent actions.

Deliverable: Complete polished game.

## Phase 6: Final Validation

Run:

- Backend tests.
- Frontend tests.
- Integration tests.
- Docker build.
- End-to-end multiplayer tests.

Fix all critical issues.

Verify that a complete game can be played by at least two independent browser sessions.

---

# 14. Engineering Guidelines

Follow these principles throughout development.

### Architecture

- Keep game logic independent of HTTP and WebSocket handlers.
- Keep frontend state separate from authoritative server state.
- Use explicit game state transitions.
- Keep database operations behind repository interfaces.
- Avoid unnecessary abstractions.

### Code Quality

- Use idiomatic Go.
- Use strict TypeScript.
- Avoid `any` unless justified.
- Use clear naming.
- Handle errors explicitly.
- Keep functions focused.
- Write tests for game rules.
- Avoid duplicated business logic.

### Multiplayer

- Server is always authoritative.
- Every action must be validated.
- Every important state change must be persisted.
- Broadcast updates only after successful state transitions.
- Prevent duplicate processing of retried actions.
- Handle disconnected clients gracefully.

### Frontend

- Use reusable React components.
- Avoid putting all game logic into one component.
- Use SVG for map rendering.
- Keep the map data-driven.
- Make the UI responsive.
- Provide clear loading, error, and empty states.

### Dependencies

- Avoid unnecessary dependencies.
- Prefer mature libraries.
- Do not introduce external APIs or services.
- Do not require paid services.
- The application must work offline after Docker images and dependencies have been downloaded.

---

# 15. Definition of Done

The project is not complete simply because the frontend loads.

It is complete only when all of the following are true:

- [ ] Docker Compose builds and starts all services.
- [ ] The application is accessible at `http://localhost:8080`.
- [ ] Users can join as guests.
- [ ] Users can create and join rooms.
- [ ] At least two players can play together.
- [ ] The world map contains 42 connected territories.
- [ ] Territory ownership is synchronized.
- [ ] Reinforcement calculations are correct.
- [ ] Attack and dice mechanics work correctly.
- [ ] Players can conquer territories.
- [ ] Fortification works correctly.
- [ ] Turn transitions work correctly.
- [ ] Player elimination works.
- [ ] Victory is detected correctly.
- [ ] Game state survives backend restarts.
- [ ] Disconnected players can reconnect.
- [ ] Invalid actions are rejected by the backend.
- [ ] Automated tests pass.
- [ ] No critical errors appear in application logs.

Do not mark features as complete unless they have actually been implemented and tested.

---

# 16. Instructions to the AI Coding Agent

You are responsible for designing, implementing, testing, and delivering this application.

Operate as a senior full-stack engineer.

Before writing application code:

1. Read this entire README.
2. Create a detailed implementation plan.
3. Define the game-state model.
4. Define the WebSocket protocol.
5. Design the database schema.
6. Identify potential concurrency and reconnection problems.
7. Create `CLAUDE.md` with persistent project instructions.
8. Create the architecture and game-rules documentation.

Then implement the application incrementally.

Important instructions:

- Do not stop after generating boilerplate.
- Do not leave core gameplay features as placeholders.
- Do not fake multiplayer using local frontend state.
- Do not use mock dice results in production gameplay.
- Do not hardcode player ownership in the UI.
- Do not silently ignore errors.
- Do not claim that tests passed without running them.
- Do not require manual setup outside Docker Compose.
- Do not ask for confirmation for ordinary implementation decisions; use sensible defaults and document them.
- If a requirement is ambiguous, choose a reasonable implementation, document the assumption, and continue.

Maintain a `docs/ROADMAP.md` and update completed tasks as implementation progresses.

After every major phase:

1. Run relevant tests.
2. Fix regressions.
3. Verify integration with existing components.
4. Update documentation.

At the end, provide:

- Implemented features.
- Repository structure.
- Architecture summary.
- Docker deployment instructions.
- Test results.
- Known limitations.
- Remaining work, if any.

**Final objective:**

I should be able to clone the repository, run:

```bash
docker compose up --build
```

Open `http://localhost:8080`, invite my friends, and play a complete multiplayer territory-conquest game.
