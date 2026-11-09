import { create } from "zustand";
import { api, ApiError } from "../services/api";
import type { ActiveRoom, Player } from "../types";

interface SessionState {
  player: Player | null;
  activeRooms: ActiveRoom[];
  status: "unknown" | "loading" | "ready" | "anonymous";
  load: () => Promise<void>;
  /** Creates a guest session, or renames the existing one. */
  ensure: (name: string) => Promise<Player>;
  rename: (name: string) => Promise<void>;
}

export const useSession = create<SessionState>((set, get) => ({
  player: null,
  activeRooms: [],
  status: "unknown",
  load: async () => {
    if (get().status === "loading") return;
    set({ status: "loading" });
    try {
      const s = await api.getSession();
      set({ player: s.player, activeRooms: s.active_rooms, status: "ready" });
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) set({ player: null, status: "anonymous" });
      else set({ status: "anonymous" });
    }
  },
  ensure: async (name) => {
    const current = get().player;
    if (current && current.name === name) return current;
    const s = await api.createSession(name);
    set({ player: s.player, activeRooms: s.active_rooms, status: "ready" });
    return s.player;
  },
  rename: async (name) => {
    const s = await api.rename(name);
    set({ player: s.player, activeRooms: s.active_rooms });
  },
}));
