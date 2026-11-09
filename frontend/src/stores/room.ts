import { create } from "zustand";
import { ActionError, GameSocket, type ConnectionStatus } from "../services/socket";
import { toast } from "./toasts";
import type { ClientAction, CombatResult, GameView, LogEntry, Player, RoomState, ServerMessage } from "../types";

const LOG_LIMIT = 300;

export interface RoomStore {
  code: string | null;
  connection: ConnectionStatus | "idle";
  me: Player | null;
  spectator: boolean;
  room: RoomState | null;
  game: GameView | null;
  version: number;
  log: LogEntry[];
  combat: CombatResult | null;
  fatal: string | null;

  // UI selection state (purely local).
  selected: string | null;
  target: string | null;
  busy: boolean;

  socket: GameSocket | null;
  connect: (code: string) => void;
  disconnect: () => void;
  act: (action: ClientAction) => Promise<boolean>;
  select: (id: string | null) => void;
  setTarget: (id: string | null) => void;
  clearSelection: () => void;
  applyMessage: (msg: ServerMessage) => void;
}

function mergeLog(existing: LogEntry[], incoming: LogEntry[]): LogEntry[] {
  if (incoming.length === 0) return existing;
  const last = existing.length ? existing[existing.length - 1]!.seq : 0;
  const fresh = incoming.filter((e) => e.seq > last);
  return [...existing, ...fresh].slice(-LOG_LIMIT);
}

export const useRoom = create<RoomStore>((set, get) => ({
  code: null,
  connection: "idle",
  me: null,
  spectator: false,
  room: null,
  game: null,
  version: 0,
  log: [],
  combat: null,
  fatal: null,
  selected: null,
  target: null,
  busy: false,
  socket: null,

  connect: (code) => {
    const prev = get().socket;
    if (prev && get().code === code) return;
    prev?.close();
    const socket = new GameSocket(code, {
      onMessage: (m) => get().applyMessage(m),
      onStatus: (s) => set({ connection: s }),
      onFatal: (_code, message) => set({ fatal: message }),
    });
    set({
      code,
      socket,
      room: null,
      game: null,
      log: [],
      combat: null,
      fatal: null,
      selected: null,
      target: null,
      connection: "connecting",
    });
    socket.connect();
  },

  disconnect: () => {
    get().socket?.close();
    set({ socket: null, code: null, connection: "idle", room: null, game: null, log: [], selected: null, target: null });
  },

  act: async (action) => {
    const socket = get().socket;
    if (!socket) return false;
    set({ busy: true });
    try {
      await socket.send(action);
      return true;
    } catch (e) {
      const msg = e instanceof ActionError ? e.message : "Action failed";
      toast.error(msg);
      return false;
    } finally {
      set({ busy: false });
    }
  },

  select: (id) => set({ selected: id, target: null }),
  setTarget: (id) => set({ target: id }),
  clearSelection: () => set({ selected: null, target: null }),

  applyMessage: (msg) => {
    const s = get();
    switch (msg.type) {
      case "welcome": {
        const p = msg.payload;
        set({
          me: p.you,
          spectator: p.spectator,
          room: p.room,
          game: p.game?.game ?? null,
          version: p.game?.version ?? 0,
          log: p.log.slice(-LOG_LIMIT),
          combat: s.combat,
        });
        break;
      }
      case "room_state":
        set({ room: msg.payload, spectator: s.me ? !msg.payload.players.some((p) => p.player_id === s.me!.id) : s.spectator });
        break;
      case "game_state": {
        const payload = msg.payload;
        if (!payload) {
          set({ game: null, version: 0, log: [], combat: null, selected: null, target: null });
          break;
        }
        if (payload.version < s.version && s.game?.id === payload.game.id) break;
        const prev = s.game;
        const next = payload.game;
        const turnChanged =
          !prev || prev.id !== next.id || prev.phase !== next.phase || prev.current_player_id !== next.current_player_id;
        const selectionGone = s.selected !== null && next.territories[s.selected]?.owner !== s.me?.id;
        set({
          game: next,
          version: payload.version,
          ...(prev && prev.id !== next.id ? { log: [] } : {}),
          ...(turnChanged || selectionGone ? { selected: null, target: null } : {}),
        });
        break;
      }
      case "log":
        set({ log: mergeLog(s.log, msg.payload.entries) });
        break;
      case "combat_result":
        set({ combat: msg.payload });
        break;
      case "presence":
        if (msg.payload.player_id !== s.me?.id) {
          if (msg.payload.connected) toast.success(`${msg.payload.name} is online`);
          else toast.warning(`${msg.payload.name} lost connection`);
        }
        break;
      case "error":
        if (!msg.request_id) toast.error(msg.payload.message);
        break;
      default:
        break;
    }
  },
}));
