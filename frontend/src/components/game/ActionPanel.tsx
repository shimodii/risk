import { useEffect, useState } from "react";
import { Button, ColorDot, Spinner, Stepper } from "../common/ui";
import { PHASE_LABEL } from "../../lib/board";
import type { InteractionMode } from "../../hooks/useGameInteraction";
import type { Card, CardSymbol, ClientAction, GameView, WorldMap } from "../../types";

type Act = (a: ClientAction) => Promise<boolean>;

const SYMBOL_ICON: Record<CardSymbol, string> = { infantry: "♟", cavalry: "♞", artillery: "✹", wild: "★" };

export function isValidSet(cards: Card[]): boolean {
  if (cards.length !== 3) return false;
  const symbols = cards.map((c) => c.symbol);
  if (symbols.includes("wild")) return true;
  const unique = new Set(symbols).size;
  return unique === 1 || unique === 3;
}

export function CardHand({
  game,
  map,
  me,
  canTrade,
  busy,
  act,
}: {
  game: GameView;
  map: WorldMap;
  me: string | null;
  canTrade: boolean;
  busy: boolean;
  act: Act;
}) {
  const [picked, setPicked] = useState<number[]>([]);
  const cards = game.my_cards;
  useEffect(() => {
    setPicked((p) => p.filter((id) => cards.some((c) => c.id === id)));
  }, [cards]);
  if (cards.length === 0) {
    return <p className="text-xs text-ink-400">No territory cards yet — conquer a territory this turn to earn one.</p>;
  }
  const selected = cards.filter((c) => picked.includes(c.id));
  const valid = isValidSet(selected);
  const toggle = (id: number) =>
    setPicked((p) => (p.includes(id) ? p.filter((x) => x !== id) : p.length < 3 ? [...p, id] : p));
  return (
    <div>
      <div className="flex flex-wrap gap-1.5" role="group" aria-label="Your cards">
        {cards.map((c) => {
          const on = picked.includes(c.id);
          const terr = c.territory ? map.territories.find((t) => t.id === c.territory)?.name : "Wild";
          const owned = c.territory && game.territories[c.territory]?.owner === me;
          return (
            <button
              key={c.id}
              onClick={() => toggle(c.id)}
              aria-pressed={on}
              title={`${c.symbol}${c.territory ? ` — ${terr}` : ""}`}
              className={`flex w-[68px] flex-col items-center rounded-md border px-1 py-1.5 text-center transition ${
                on ? "-translate-y-1 border-gold-400 bg-gold-500/15 shadow-lg" : "border-white/10 bg-ink-900/80 hover:border-white/25"
              }`}
            >
              <span className={`text-xl leading-none ${c.symbol === "wild" ? "text-gold-300" : "text-ink-100"}`}>{SYMBOL_ICON[c.symbol]}</span>
              <span className="mt-1 text-[9px] font-semibold tracking-wide text-ink-300 uppercase">{c.symbol}</span>
              <span className={`w-full truncate text-[10px] ${owned ? "text-emerald-300" : "text-ink-400"}`}>{terr}</span>
            </button>
          );
        })}
      </div>
      {canTrade && (
        <Button
          variant="gold"
          size="sm"
          className="mt-2 w-full"
          disabled={!valid || busy}
          onClick={async () => {
            if (await act({ type: "trade_cards", payload: { card_ids: picked } })) setPicked([]);
          }}
        >
          {valid ? `Trade set for ${game.next_set_value} armies` : "Select a valid set of 3"}
        </Button>
      )}
    </div>
  );
}

export function ActionPanel({
  game,
  map,
  me,
  mode,
  selected,
  busy,
  act,
}: {
  game: GameView;
  map: WorldMap;
  me: string | null;
  mode: InteractionMode;
  selected: string | null;
  busy: boolean;
  act: Act;
}) {
  const current = game.players.find((p) => p.id === game.current_player_id);
  const mine = game.players.find((p) => p.id === me);
  const cardCount = game.my_cards.length;
  const mustTrade = cardCount >= 5 && (game.phase === "reinforce" || game.phase === "attack") && mode !== "waiting";
  const canTrade = mode === "deploy" || mustTrade;

  const deployMax =
    game.phase === "setup" ? Math.max(0, game.setup_quota - game.setup_placed) : game.reinforcements;
  const [count, setCount] = useState(1);
  useEffect(() => {
    setCount((c) => Math.min(Math.max(1, c), Math.max(1, deployMax)));
  }, [deployMax]);
  const selectedName = selected ? map.territories.find((t) => t.id === selected)?.name : null;
  const selectedMine = selected ? game.territories[selected]?.owner === me : false;

  const deploy = async (n: number) => {
    if (!selected) return;
    if (await act({ type: "deploy_armies", payload: { territory: selected, count: n } })) setCount(1);
  };

  return (
    <section className="panel flex min-h-0 flex-col gap-3 p-4" aria-label="Actions">
      <div className="flex items-center justify-between gap-2">
        <h2 className="panel-title">{PHASE_LABEL[game.phase]}</h2>
        {current && game.phase !== "finished" && (
          <span className="flex items-center gap-1.5 text-xs text-ink-300">
            <ColorDot color={current.color} className="h-2.5 w-2.5" />
            {current.id === me ? "Your turn" : `${current.name}'s turn`}
          </span>
        )}
      </div>

      {mode === "spectate" && <p className="text-sm text-ink-300">You are watching this battle as a spectator.</p>}

      {mode === "waiting" && (
        <div className="flex items-center gap-3 text-sm text-ink-300">
          <Spinner className="h-4 w-4 text-gold-400" />
          Waiting for {current?.name} to {game.phase === "setup" ? "place armies" : game.phase}…
        </div>
      )}

      {mode === "deploy" && (
        <div className="flex flex-col gap-3" data-testid="deploy-panel">
          <div className="flex items-baseline justify-between">
            <span className="text-sm text-ink-300">
              {game.phase === "setup" ? "Armies to place this round" : "Reinforcements available"}
            </span>
            <span className="font-display text-2xl font-bold text-gold-300 tabular-nums" data-testid="armies-to-deploy">
              {deployMax}
            </span>
          </div>
          {game.phase === "setup" && mine && (
            <p className="text-xs text-ink-400">{mine.setup_armies} starting armies left in total. Players place in turn.</p>
          )}
          {mustTrade ? (
            <p className="rounded-md bg-amber-900/30 px-3 py-2 text-sm text-amber-200">You hold {cardCount} cards — trade a set before deploying.</p>
          ) : selected && selectedMine ? (
            <div className="flex flex-wrap items-center gap-3">
              <span className="min-w-0 flex-1 truncate font-semibold text-ink-100">{selectedName}</span>
              <Stepper value={count} min={1} max={Math.max(1, deployMax)} onChange={setCount} label="armies to deploy" />
              <div className="flex w-full gap-2">
                <Button variant="gold" className="flex-1" disabled={busy || deployMax < 1} onClick={() => deploy(count)}>
                  Deploy {count}
                </Button>
                <Button variant="secondary" disabled={busy || deployMax < 1} onClick={() => deploy(deployMax)}>
                  All {deployMax}
                </Button>
              </div>
            </div>
          ) : (
            <p className="text-sm text-ink-400">Select one of your territories on the map to deploy armies.</p>
          )}
        </div>
      )}

      {mode === "attack" && (
        <div className="flex flex-col gap-3">
          {mustTrade ? (
            <p className="rounded-md bg-amber-900/30 px-3 py-2 text-sm text-amber-200">
              You captured enemy cards — trade down below five before continuing.
            </p>
          ) : (
            <p className="text-sm text-ink-300">
              {selected && selectedMine
                ? `Attacking from ${selectedName}. Choose a highlighted enemy territory.`
                : "Select a territory with at least two armies, then an adjacent enemy to attack."}
            </p>
          )}
          <div className="flex gap-2">
            <Button variant="secondary" className="flex-1" disabled={busy || mustTrade} onClick={() => act({ type: "end_attack" })}>
              Fortify →
            </Button>
            <Button variant="ghost" disabled={busy || mustTrade} onClick={() => act({ type: "end_turn" })}>
              End turn
            </Button>
          </div>
        </div>
      )}

      {mode === "fortify" && (
        <div className="flex flex-col gap-3">
          <p className="text-sm text-ink-300">
            {selected && selectedMine
              ? `Moving from ${selectedName}. Choose a highlighted friendly territory.`
              : "Optionally move armies once between connected territories you control."}
          </p>
          <Button variant="gold" disabled={busy} onClick={() => act({ type: "end_turn" })}>
            End turn
          </Button>
        </div>
      )}

      {mode === "move" && <p className="text-sm text-ink-300">Move armies into the conquered territory.</p>}

      {mine && game.phase !== "finished" && (
        <div className="mt-auto">
          <div className="divider mb-2" />
          <div className="mb-1.5 flex items-center justify-between">
            <span className="text-[11px] font-semibold tracking-[0.15em] text-ink-400 uppercase">Your cards</span>
            <span className="text-[11px] text-ink-400">Next set: {game.next_set_value}</span>
          </div>
          <CardHand game={game} map={map} me={me} canTrade={canTrade} busy={busy} act={act} />
        </div>
      )}
    </section>
  );
}
