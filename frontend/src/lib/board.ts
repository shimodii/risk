// Presentation helpers for the board. These only drive highlighting and
// button states; the server remains the sole judge of whether an action is
// legal and rejects anything invalid.
import type { GameView, WorldMap } from "../types";

export type Adjacency = Map<string, string[]>;

export function buildAdjacency(map: WorldMap): Adjacency {
  return new Map(map.territories.map((t) => [t.id, t.adjacent]));
}

/** Enemy territories adjacent to `from` that can be attacked from it. */
export function attackTargets(game: GameView, adj: Adjacency, from: string, me: string): string[] {
  const src = game.territories[from];
  if (!src || src.owner !== me || src.armies < 2) return [];
  return (adj.get(from) ?? []).filter((id) => {
    const t = game.territories[id];
    return t !== undefined && t.owner !== me;
  });
}

/** Friendly territories reachable from `from` through a chain of friendly territories. */
export function fortifyTargets(game: GameView, adj: Adjacency, from: string, me: string): string[] {
  const src = game.territories[from];
  if (!src || src.owner !== me || src.armies < 2) return [];
  const seen = new Set([from]);
  const queue = [from];
  while (queue.length) {
    const cur = queue.shift()!;
    for (const nb of adj.get(cur) ?? []) {
      if (!seen.has(nb) && game.territories[nb]?.owner === me) {
        seen.add(nb);
        queue.push(nb);
      }
    }
  }
  seen.delete(from);
  return [...seen];
}

export function maxAttackDice(armies: number): number {
  return Math.max(0, Math.min(3, armies - 1));
}

/** Mirrors the reinforcement rule for display: max(3, floor(n/3)) + continent bonuses. */
export function continentOwners(game: GameView, map: WorldMap): Map<string, string | null> {
  const out = new Map<string, string | null>();
  for (const c of map.continents) {
    let owner: string | null | undefined;
    for (const t of map.territories) {
      if (t.continent !== c.id) continue;
      const o = game.territories[t.id]?.owner ?? null;
      if (owner === undefined) owner = o;
      else if (owner !== o) owner = null;
    }
    out.set(c.id, owner ?? null);
  }
  return out;
}

export function formatDuration(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const sec = s % 60;
  if (h > 0) return `${h}h ${m}m`;
  if (m > 0) return `${m}m ${sec}s`;
  return `${sec}s`;
}

export const PHASE_LABEL: Record<string, string> = {
  setup: "Initial Placement",
  reinforce: "Reinforce",
  attack: "Attack",
  fortify: "Fortify",
  finished: "Game Over",
};
