// Shared types mirroring the backend wire format (see docs/api.md).

export type ColorId = "crimson" | "cobalt" | "jade" | "amber" | "violet" | "rose";

export interface Player {
  id: string;
  name: string;
  created_at?: string;
}

export interface ActiveRoom {
  code: string;
  status: RoomStatus;
}

export interface SessionResponse {
  player: Player;
  active_rooms: ActiveRoom[];
}

export type RoomStatus = "lobby" | "in_game" | "finished";
export type Visibility = "public" | "private";

export interface RoomSettings {
  setup_armies_per_turn: number;
  wild_cards: boolean;
}

export interface RoomPlayer {
  player_id: string;
  name: string;
  color: ColorId;
  ready: boolean;
  seat: number;
  joined_at: string;
}

export interface Room {
  code: string;
  host_id: string;
  visibility: Visibility;
  status: RoomStatus;
  max_players: number;
  settings: RoomSettings;
  current_game_id: string | null;
  created_at: string;
  updated_at: string;
  players: RoomPlayer[];
}

export interface PresenceInfo {
  connected: boolean;
  disconnected_for: number;
}

export interface RoomState extends Room {
  presence: Record<string, PresenceInfo>;
  reconnect_grace_seconds: number;
}

export interface PublicRoom {
  code: string;
  host_name: string;
  player_count: number;
  max_players: number;
  created_at: string;
}

// ---------------------------------------------------------------- game ---

export type Phase = "setup" | "reinforce" | "attack" | "fortify" | "finished";
export type CardSymbol = "infantry" | "cavalry" | "artillery" | "wild";

export interface Card {
  id: number;
  territory?: string;
  symbol: CardSymbol;
}

export interface TerritoryState {
  owner: string;
  armies: number;
}

export interface PendingMove {
  from: string;
  to: string;
  min: number;
  max: number;
}

export interface CombatResult {
  id: number;
  from: string;
  to: string;
  attacker: string;
  defender: string;
  attacker_dice: number[];
  defender_dice: number[];
  attacker_losses: number;
  defender_losses: number;
  rounds: number;
  conquered: boolean;
  eliminated?: string;
}

export interface GamePlayer {
  id: string;
  name: string;
  color: ColorId;
  seat: number;
  status: "active" | "eliminated";
  card_count: number;
  setup_armies: number;
  territories: number;
  armies: number;
  reinforcements_next: number;
  eliminated_by?: string;
  place?: number;
}

export interface GameView {
  id: string;
  phase: Phase;
  turn: number;
  current_player_id: string;
  players: GamePlayer[];
  territories: Record<string, TerritoryState>;
  reinforcements: number;
  setup_placed: number;
  setup_quota: number;
  conquered_this_turn: boolean;
  pending_move?: PendingMove;
  deck_count: number;
  sets_traded: number;
  next_set_value: number;
  last_combat?: CombatResult;
  winner_id?: string;
  started_at: string;
  finished_at?: string;
  settings: RoomSettings;
  my_cards: Card[];
}

export interface LogEntry {
  seq: number;
  type: string;
  actor?: string;
  message: string;
  data?: Record<string, unknown>;
  created_at: string;
}

// ----------------------------------------------------------------- map ---

export interface MapContinent {
  id: string;
  name: string;
  bonus: number;
  path: string;
}

export interface MapTerritory {
  id: string;
  name: string;
  continent: string;
  adjacent: string[];
  path: string;
  label: { x: number; y: number };
}

export interface SeaRoute {
  a: string;
  b: string;
  x1: number;
  y1: number;
  x2: number;
  y2: number;
}

export interface WorldMap {
  version: number;
  name: string;
  width: number;
  height: number;
  continents: MapContinent[];
  territories: MapTerritory[];
  seaRoutes: SeaRoute[];
}

// ------------------------------------------------------------ protocol ---

export interface GamePayload {
  game: GameView;
  version: number;
}

export interface WelcomePayload {
  you: Player;
  spectator: boolean;
  room: RoomState;
  game: GamePayload | null;
  log: LogEntry[];
}

export interface PresencePayload {
  player_id: string;
  name: string;
  connected: boolean;
}

export interface ErrorPayload {
  code: string;
  message: string;
}

export type ServerMessage =
  | { v: number; type: "welcome"; request_id?: string; payload: WelcomePayload }
  | { v: number; type: "room_state"; payload: RoomState }
  | { v: number; type: "game_state"; payload: GamePayload | null }
  | { v: number; type: "log"; payload: { entries: LogEntry[] } }
  | { v: number; type: "combat_result"; payload: CombatResult }
  | { v: number; type: "presence"; payload: PresencePayload }
  | { v: number; type: "ack"; request_id: string; payload?: { duplicate?: boolean } }
  | { v: number; type: "error"; request_id?: string; payload: ErrorPayload }
  | { v: number; type: "pong"; request_id?: string; payload: unknown };

export type ClientAction =
  | { type: "ping" }
  | { type: "sync" }
  | { type: "set_ready"; payload: { ready: boolean } }
  | { type: "set_color"; payload: { color: ColorId } }
  | { type: "set_name"; payload: { name: string } }
  | {
      type: "update_settings";
      payload: Partial<{ visibility: Visibility; max_players: number; setup_armies_per_turn: number; wild_cards: boolean }>;
    }
  | { type: "start_game" }
  | { type: "rematch" }
  | { type: "deploy_armies"; payload: { territory: string; count: number } }
  | { type: "attack"; payload: { from_territory: string; to_territory: string; attacker_dice: number; blitz: boolean } }
  | { type: "move_armies"; payload: { count: number } }
  | { type: "end_attack" }
  | { type: "fortify"; payload: { from_territory: string; to_territory: string; count: number } }
  | { type: "end_turn" }
  | { type: "trade_cards"; payload: { card_ids: number[] } };
