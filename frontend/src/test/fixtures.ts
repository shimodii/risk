import type { GamePlayer, GameView, RoomState, WorldMap } from "../types";

// A tiny five-territory world:  a1 - a2 - b1 - b2,  a2 - c1 (sea)
export const fixtureMap: WorldMap = {
  version: 1,
  name: "Testland",
  width: 400,
  height: 200,
  continents: [
    { id: "north", name: "North", bonus: 2, path: "M0 0L200 0L200 100L0 100Z" },
    { id: "south", name: "South", bonus: 3, path: "M200 0L400 0L400 100L200 100Z" },
    { id: "isle", name: "Isle", bonus: 1, path: "M0 120L100 120L100 200L0 200Z" },
  ],
  territories: [
    { id: "a1", name: "Alder", continent: "north", adjacent: ["a2"], path: "M0 0L100 0L100 100L0 100Z", label: { x: 50, y: 50 } },
    { id: "a2", name: "Birch", continent: "north", adjacent: ["a1", "b1", "c1"], path: "M100 0L200 0L200 100L100 100Z", label: { x: 150, y: 50 } },
    { id: "b1", name: "Cedar", continent: "south", adjacent: ["a2", "b2"], path: "M200 0L300 0L300 100L200 100Z", label: { x: 250, y: 50 } },
    { id: "b2", name: "Dogwood", continent: "south", adjacent: ["b1"], path: "M300 0L400 0L400 100L300 100Z", label: { x: 350, y: 50 } },
    { id: "c1", name: "Elm", continent: "isle", adjacent: ["a2"], path: "M0 120L100 120L100 200L0 200Z", label: { x: 50, y: 160 } },
  ],
  seaRoutes: [{ a: "a2", b: "c1", x1: 150, y1: 100, x2: 50, y2: 120 }],
};

function player(id: string, name: string, color: GamePlayer["color"], seat: number, extra: Partial<GamePlayer> = {}): GamePlayer {
  return {
    id,
    name,
    color,
    seat,
    status: "active",
    card_count: 0,
    setup_armies: 0,
    territories: 0,
    armies: 0,
    reinforcements_next: 3,
    ...extra,
  };
}

export function fixtureGame(overrides: Partial<GameView> = {}): GameView {
  return {
    id: "g1",
    phase: "attack",
    turn: 3,
    current_player_id: "p1",
    players: [player("p1", "Alice", "crimson", 0, { territories: 3, armies: 9 }), player("p2", "Bob", "cobalt", 1, { territories: 2, armies: 4 })],
    territories: {
      a1: { owner: "p1", armies: 1 },
      a2: { owner: "p1", armies: 5 },
      b1: { owner: "p2", armies: 3 },
      b2: { owner: "p2", armies: 1 },
      c1: { owner: "p1", armies: 3 },
    },
    reinforcements: 0,
    setup_placed: 0,
    setup_quota: 0,
    conquered_this_turn: false,
    deck_count: 40,
    sets_traded: 0,
    next_set_value: 4,
    started_at: "2026-01-01T00:00:00Z",
    settings: { setup_armies_per_turn: 3, wild_cards: true },
    my_cards: [],
    ...overrides,
  };
}

export function fixtureRoom(overrides: Partial<RoomState> = {}): RoomState {
  return {
    code: "ABCD23",
    host_id: "p1",
    visibility: "private",
    status: "lobby",
    max_players: 4,
    settings: { setup_armies_per_turn: 3, wild_cards: true },
    current_game_id: null,
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
    players: [
      { player_id: "p1", name: "Alice", color: "crimson", ready: false, seat: 0, joined_at: "2026-01-01T00:00:00Z" },
      { player_id: "p2", name: "Bob", color: "cobalt", ready: false, seat: 1, joined_at: "2026-01-01T00:00:00Z" },
    ],
    presence: { p1: { connected: true, disconnected_for: 0 }, p2: { connected: false, disconnected_for: 12 } },
    reconnect_grace_seconds: 120,
    ...overrides,
  };
}
