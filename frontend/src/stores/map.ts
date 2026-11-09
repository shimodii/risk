import { create } from "zustand";
import { api } from "../services/api";
import { buildAdjacency, type Adjacency } from "../lib/board";
import type { MapTerritory, WorldMap } from "../types";

interface MapState {
  map: WorldMap | null;
  adjacency: Adjacency;
  byId: Map<string, MapTerritory>;
  error: string | null;
  load: () => Promise<void>;
  setMap: (m: WorldMap) => void;
}

export const useMap = create<MapState>((set, get) => ({
  map: null,
  adjacency: new Map(),
  byId: new Map(),
  error: null,
  load: async () => {
    if (get().map) return;
    try {
      get().setMap(await api.getMap());
    } catch (e) {
      set({ error: e instanceof Error ? e.message : "Failed to load map" });
    }
  },
  setMap: (m) => set({ map: m, adjacency: buildAdjacency(m), byId: new Map(m.territories.map((t) => [t.id, t])), error: null }),
}));
