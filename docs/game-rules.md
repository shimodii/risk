# Game rules (as implemented)

All rules live in `backend/internal/game` and are enforced by the server.

## The world of Aetheria

42 territories on 6 continents. Adjacency is symmetric and the whole graph is connected (validated when the
map loads and in tests). Dashed lines on the board are sea lanes and count as borders.

| Continent | Territories | Bonus |
|---|---:|---:|
| Frostmarch | 7 | 5 |
| The Verdance | 8 | 5 |
| Ironspine | 8 | 5 |
| Emberreach | 7 | 4 |
| Duskwild | 7 | 4 |
| Azure Isles | 5 | 2 |

## Setup

1. 2–6 players. The host starts once at least two players are present and every non-host player is ready.
2. Territories are shuffled and dealt round-robin from a random seat, so counts differ by at most one.
3. Each territory receives 1 army. Starting armies per player: 2→40, 3→35, 4→30, 5→25, 6→20.
4. A random first player is chosen. **Initial placement is sequential:** on each placement round a player
   places up to *N* armies (host setting, default 3, range 1–10), then play passes to the next player who still
   has armies. When everyone is done, the first player begins turn 1.

## Turn structure

**Reinforce → Attack → Fortify.**

### Reinforce
- Armies = `max(3, floor(territories / 3))` + bonuses of fully controlled continents.
- All reinforcements must be deployed before attacking; deploying the last one enters the attack phase.
- Cards may be traded during reinforcement. A player holding **5 or more cards must trade** before deploying.

### Attack
- From an owned territory with ≥2 armies to an adjacent territory of another active player.
- Attacker rolls 1–3 dice, never more than `armies − 1`. The defender automatically rolls
  `min(2, defending armies)` dice.
- Dice are generated on the server with `crypto/rand`. Highest dice are compared pairwise; the higher die wins,
  **ties go to the defender**; each loss removes one army.
- **Blitz** repeats maximum-dice attacks until the territory falls or the attacker has one army left.
- **Conquest:** ownership changes and the dice used in the final roll move in immediately. If more armies could
  follow, the player must choose a final count (min = dice used, max = all but one) before doing anything else.
- The attack phase may be ended at any time (`end_attack` → fortify) or the turn ended directly.

### Fortify
- Once per turn, move any number of armies (leaving at least one) between two owned territories connected by
  a continuous chain of owned territories. Fortifying ends the turn. Skipping is allowed.

## Cards

- Deck: one card per territory with symbols cycling infantry / cavalry / artillery, plus 2 wild cards
  (host setting). Shuffled on the server; deck order is never sent to clients.
- A player who conquered at least one territory during their turn draws one card at the end of that turn.
  When the deck runs out the discard pile is reshuffled.
- Valid sets: three of a kind, one of each, or any three including a wild.
- Set values increase globally: 4, 6, 8, 10, 12, 15, then +5 per set.
- If a traded card shows a territory the player owns, 2 bonus armies are placed there (once per trade).
- Other players only see how many cards you hold.

## Elimination and victory

- A player who loses their last territory is eliminated, removed from the turn order, and their cards pass
  to the conqueror. If that leaves the conqueror with 5+ cards they must trade (and deploy the resulting
  armies) before attacking again.
- Domination: a player wins when they control all 42 territories (equivalently, when they are the last active
  player). Final standings rank players by elimination order.

## Absent players

Disconnecting never eliminates anyone. If the current player has been disconnected longer than the reconnection
grace period (`RECONNECT_GRACE_SECONDS`, default 120 s), the server plays a passive turn for them: it places
setup/reinforcement armies on their most threatened border territory, makes any forced card trade, does not
attack, and ends the turn. Leaving a running game keeps your seat; you can return via the room link.

## Assumptions / simplifications

- Two-player games have no neutral third army (the classic two-player variant is not implemented).
- The defender's dice count is chosen automatically (always the maximum allowed).
- There is no turn timer for connected players.
