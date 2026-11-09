import { ColorDot } from "../common/ui";
import type { GameView, WorldMap } from "../../types";

export function TerritoryInfo({ id, game, map }: { id: string; game: GameView; map: WorldMap }) {
  const t = map.territories.find((x) => x.id === id);
  const state = game.territories[id];
  if (!t || !state) return null;
  const continent = map.continents.find((c) => c.id === t.continent);
  const owner = game.players.find((p) => p.id === state.owner);
  const enemies = t.adjacent.filter((a) => game.territories[a]?.owner !== state.owner).length;
  return (
    <div className="panel pointer-events-none w-56 animate-fade-up p-3 text-sm" data-testid="territory-info">
      <div className="font-display text-base font-semibold text-gold-200">{t.name}</div>
      <div className="text-xs text-ink-300">
        {continent?.name} · +{continent?.bonus} bonus
      </div>
      <div className="divider my-2" />
      <div className="flex items-center gap-2">
        {owner && <ColorDot color={owner.color} />}
        <span className="truncate">{owner?.name ?? "Unclaimed"}</span>
        <span className="ml-auto font-bold tabular-nums">{state.armies} ⚔</span>
      </div>
      <div className="mt-1 text-xs text-ink-300">
        {t.adjacent.length} neighbours · {enemies} hostile
      </div>
    </div>
  );
}
