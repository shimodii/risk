import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { Button, ColorDot, Emblem } from "../common/ui";
import { DiceDuel } from "./Dice";
import { formatDuration } from "../../lib/board";
import type { CombatResult, GameView, WorldMap } from "../../types";

/** Shows every player the latest battle on the board. */
export function CombatBanner({ combat, game, map, hidden }: { combat: CombatResult | null; game: GameView; map: WorldMap; hidden: boolean }) {
  const [visible, setVisible] = useState<CombatResult | null>(null);
  useEffect(() => {
    if (!combat) return;
    setVisible(combat);
    const t = setTimeout(() => setVisible(null), 4200);
    return () => clearTimeout(t);
  }, [combat]);
  if (!visible || hidden) return null;
  const attacker = game.players.find((p) => p.id === visible.attacker);
  const defender = game.players.find((p) => p.id === visible.defender);
  const name = (id: string) => map.territories.find((t) => t.id === id)?.name ?? id;
  return (
    <div className="pointer-events-none absolute top-3 left-1/2 z-10 w-[min(92%,380px)] -translate-x-1/2 animate-fade-up" data-testid="combat-banner">
      <div className="panel flex flex-col items-center gap-2 px-4 py-3 sm:flex-row sm:gap-4">
        <DiceDuel attacker={visible.attacker_dice} defender={visible.defender_dice} rollKey={visible.id} size={26} horizontal />
        <div className="min-w-0 text-sm">
          <div className="flex items-center gap-1.5 font-semibold">
            {attacker && <ColorDot color={attacker.color} className="h-2.5 w-2.5" />}
            <span className="truncate">{attacker?.name}</span>
            <span className="text-ink-400">⚔</span>
            {defender && <ColorDot color={defender.color} className="h-2.5 w-2.5" />}
            <span className="truncate">{defender?.name}</span>
          </div>
          <div className="truncate text-xs text-ink-300">
            {name(visible.from)} → {name(visible.to)}
          </div>
          <div className="text-xs text-ink-300">
            −{visible.attacker_losses} / −{visible.defender_losses}
            {visible.conquered && <span className="ml-1 font-semibold text-gold-300">Conquered!</span>}
          </div>
        </div>
      </div>
    </div>
  );
}

export function VictoryScreen({
  game,
  me,
  isHost,
  onRematch,
}: {
  game: GameView;
  me: string | null;
  isHost: boolean;
  onRematch: () => void;
}) {
  const [open, setOpen] = useState(true);
  const winner = game.players.find((p) => p.id === game.winner_id);
  const duration = game.finished_at ? new Date(game.finished_at).getTime() - new Date(game.started_at).getTime() : 0;
  const standings = [...game.players].sort((a, b) => (a.place ?? 99) - (b.place ?? 99));
  if (!open) {
    return (
      <Button variant="gold" className="absolute bottom-3 left-1/2 z-10 -translate-x-1/2" onClick={() => setOpen(true)}>
        Show results
      </Button>
    );
  }
  return (
    <div className="fixed inset-0 z-40 flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm" data-testid="victory-screen">
      <div className="panel w-full max-w-lg animate-pop p-6 text-center">
        <Emblem className="mx-auto h-16 w-16" />
        <div className="mt-3 text-xs font-semibold tracking-[0.3em] text-ink-400 uppercase">
          {winner?.id === me ? "Victory" : "The war is over"}
        </div>
        <h2 className="mt-1 font-display text-3xl font-bold text-gold-300">
          {winner?.id === me ? "You conquered the world!" : `${winner?.name ?? "Someone"} conquers the world`}
        </h2>
        <div className="mt-5 grid grid-cols-3 gap-2">
          <Fact label="Territories" value={winner?.territories ?? 0} />
          <Fact label="Armies" value={winner?.armies ?? 0} />
          <Fact label="Duration" value={formatDuration(duration)} />
        </div>
        <div className="divider my-5" />
        <ol className="space-y-1.5 text-left">
          {standings.map((p, i) => (
            <li key={p.id} className="flex items-center gap-3 rounded-md bg-ink-900/60 px-3 py-2">
              <span className="w-6 font-display font-bold text-gold-400">{p.place ?? i + 1}</span>
              <ColorDot color={p.color} />
              <span className="flex-1 truncate font-semibold">
                {p.name}
                {p.id === me && <span className="ml-1 text-xs text-ink-400">(you)</span>}
              </span>
              <span className="text-xs text-ink-300">
                {p.status === "eliminated" ? `out on turn ${game.turn}` : `${p.territories} lands · ${p.armies} armies`}
              </span>
            </li>
          ))}
        </ol>
        <div className="mt-6 flex flex-wrap justify-center gap-2">
          <Button variant="ghost" onClick={() => setOpen(false)}>
            View board
          </Button>
          {isHost ? (
            <Button variant="gold" onClick={onRematch}>
              Back to lobby
            </Button>
          ) : (
            <span className="self-center text-xs text-ink-400">Waiting for the host to open a new lobby…</span>
          )}
          <Link to="/">
            <Button variant="secondary">Main menu</Button>
          </Link>
        </div>
      </div>
    </div>
  );
}

function Fact({ label, value }: { label: string; value: string | number }) {
  return (
    <div className="rounded-lg bg-ink-900/70 py-3">
      <div className="font-display text-2xl font-bold text-ink-100 tabular-nums">{value}</div>
      <div className="text-[10px] tracking-[0.2em] text-ink-400 uppercase">{label}</div>
    </div>
  );
}
