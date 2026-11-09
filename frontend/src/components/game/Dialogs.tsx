import { useEffect, useRef, useState } from "react";
import { Button, ColorDot, Modal, Stepper } from "../common/ui";
import { DiceDuel } from "./Dice";
import { maxAttackDice } from "../../lib/board";
import type { ClientAction, CombatResult, GameView, WorldMap } from "../../types";

type Act = (a: ClientAction) => Promise<boolean>;

function nameOf(map: WorldMap, id: string): string {
  return map.territories.find((t) => t.id === id)?.name ?? id;
}

function Side({ game, map, id, label }: { game: GameView; map: WorldMap; id: string; label: string }) {
  const t = game.territories[id];
  const owner = game.players.find((p) => p.id === t?.owner);
  return (
    <div className="flex-1 rounded-lg border border-white/5 bg-ink-900/70 p-3 text-center">
      <div className="text-[10px] font-semibold tracking-[0.2em] text-ink-400 uppercase">{label}</div>
      <div className="mt-1 truncate font-display font-semibold text-ink-100">{nameOf(map, id)}</div>
      <div className="mt-1 flex items-center justify-center gap-1.5 text-xs text-ink-300">
        {owner && <ColorDot color={owner.color} className="h-2.5 w-2.5" />}
        <span className="truncate">{owner?.name}</span>
      </div>
      <div className="mt-2 font-display text-3xl font-bold text-gold-300 tabular-nums" data-testid={`${label.toLowerCase()}-armies`}>
        {t?.armies ?? 0}
      </div>
      <div className="text-[10px] tracking-wide text-ink-400 uppercase">armies</div>
    </div>
  );
}

export function CombatDialog({
  game,
  map,
  me,
  from,
  to,
  combat,
  busy,
  act,
  onClose,
}: {
  game: GameView;
  map: WorldMap;
  me: string;
  from: string;
  to: string;
  combat: CombatResult | null;
  busy: boolean;
  act: Act;
  onClose: () => void;
}) {
  const armies = game.territories[from]?.armies ?? 0;
  const maxDice = maxAttackDice(armies);
  const [dice, setDice] = useState(maxDice);
  const openedAt = useRef(combat?.id ?? 0);
  useEffect(() => {
    setDice((d) => Math.min(Math.max(d, 1), Math.max(maxDice, 1)));
  }, [maxDice]);

  const conquered = game.territories[to]?.owner === me;
  useEffect(() => {
    if (conquered) {
      const t = setTimeout(onClose, 900);
      return () => clearTimeout(t);
    }
  }, [conquered, onClose]);

  const result = combat && combat.from === from && combat.to === to && combat.id > openedAt.current ? combat : null;
  const canAttack = maxDice > 0 && !conquered && game.phase === "attack" && !game.pending_move;

  return (
    <Modal open onClose={onClose} title="Battle" className="max-w-lg">
      <div className="flex items-stretch gap-3">
        <Side game={game} map={map} id={from} label="Attacker" />
        <div className="flex items-center font-display text-2xl text-red-400" aria-hidden>
          ⚔
        </div>
        <Side game={game} map={map} id={to} label="Defender" />
      </div>

      <div className="mt-4 flex min-h-[150px] flex-col items-center justify-center rounded-lg bg-black/25 p-3" aria-live="polite">
        {result ? (
          <>
            <DiceDuel attacker={result.attacker_dice} defender={result.defender_dice} rollKey={result.id} />
            <p className="mt-3 animate-fade-up text-center text-sm text-ink-200" style={{ animationDelay: "500ms" }}>
              {result.rounds > 1 && <span className="text-ink-400">{result.rounds} rounds · </span>}
              You lost <b className="text-red-300">{result.attacker_losses}</b>, defender lost{" "}
              <b className="text-emerald-300">{result.defender_losses}</b>
              {result.conquered && <span className="mt-1 block font-display text-lg text-gold-300">Territory conquered!</span>}
            </p>
          </>
        ) : (
          <p className="text-sm text-ink-400">Choose your dice and roll. Ties go to the defender.</p>
        )}
      </div>

      {canAttack ? (
        <>
          <div className="mt-4 flex items-center justify-between gap-3">
            <span className="text-sm text-ink-300">Attack dice</span>
            <div className="flex gap-1.5" role="radiogroup" aria-label="Attack dice">
              {[1, 2, 3].map((n) => (
                <button
                  key={n}
                  role="radio"
                  aria-checked={dice === n}
                  disabled={n > maxDice}
                  onClick={() => setDice(n)}
                  className={`h-9 w-9 rounded-lg font-bold ring-1 transition ${
                    dice === n ? "bg-red-700 text-white ring-red-400" : "bg-ink-700 text-ink-200 ring-white/10 hover:bg-ink-600"
                  } disabled:opacity-25`}
                >
                  {n}
                </button>
              ))}
            </div>
          </div>
          <div className="mt-4 grid grid-cols-2 gap-2">
            <Button
              variant="gold"
              disabled={busy}
              onClick={() => act({ type: "attack", payload: { from_territory: from, to_territory: to, attacker_dice: dice, blitz: false } })}
            >
              Roll {dice} {dice === 1 ? "die" : "dice"}
            </Button>
            <Button
              variant="danger"
              disabled={busy}
              title="Keep attacking with maximum dice until you conquer or run out of armies"
              onClick={() => act({ type: "attack", payload: { from_territory: from, to_territory: to, attacker_dice: maxDice, blitz: true } })}
            >
              Blitz
            </Button>
          </div>
        </>
      ) : (
        !conquered && <p className="mt-4 text-center text-sm text-ink-300">You need at least two armies to keep attacking.</p>
      )}
      <Button variant="ghost" className="mt-2 w-full" onClick={onClose}>
        {conquered ? "Continue" : "Retreat"}
      </Button>
    </Modal>
  );
}

export function MoveDialog({ game, map, busy, act }: { game: GameView; map: WorldMap; busy: boolean; act: Act }) {
  const pm = game.pending_move!;
  const [count, setCount] = useState(pm.max);
  return (
    <Modal open title="Advance into the conquered land">
      <p className="text-sm text-ink-300">
        Move armies from <b className="text-ink-100">{nameOf(map, pm.from)}</b> into <b className="text-ink-100">{nameOf(map, pm.to)}</b>.
        At least {pm.min} must advance; one stays behind.
      </p>
      <div className="mt-5 flex flex-col items-center gap-3">
        <Stepper value={count} min={pm.min} max={pm.max} onChange={setCount} label="armies to move" />
        <input
          type="range"
          className="w-full"
          min={pm.min}
          max={pm.max}
          value={count}
          onChange={(e) => setCount(Number(e.target.value))}
          aria-label="Armies to move"
        />
        <div className="flex w-full justify-between text-xs text-ink-400">
          <button onClick={() => setCount(pm.min)}>Min {pm.min}</button>
          <span>
            {nameOf(map, pm.from)} keeps {pm.max - count + 1}
          </span>
          <button onClick={() => setCount(pm.max)}>Max {pm.max}</button>
        </div>
      </div>
      <Button variant="gold" className="mt-5 w-full" disabled={busy} onClick={() => act({ type: "move_armies", payload: { count } })}>
        Move {count} {count === 1 ? "army" : "armies"}
      </Button>
    </Modal>
  );
}

export function FortifyDialog({
  game,
  map,
  from,
  to,
  busy,
  act,
  onClose,
}: {
  game: GameView;
  map: WorldMap;
  from: string;
  to: string;
  busy: boolean;
  act: Act;
  onClose: () => void;
}) {
  const max = Math.max(1, (game.territories[from]?.armies ?? 1) - 1);
  const [count, setCount] = useState(max);
  return (
    <Modal open onClose={onClose} title="Fortify">
      <p className="text-sm text-ink-300">
        March armies from <b className="text-ink-100">{nameOf(map, from)}</b> to <b className="text-ink-100">{nameOf(map, to)}</b>. You may
        fortify once, and doing so ends your turn.
      </p>
      <div className="mt-5 flex flex-col items-center gap-3">
        <Stepper value={count} min={1} max={max} onChange={setCount} label="armies to move" />
        <input type="range" className="w-full" min={1} max={max} value={count} onChange={(e) => setCount(Number(e.target.value))} aria-label="Armies to move" />
      </div>
      <div className="mt-5 grid grid-cols-2 gap-2">
        <Button variant="ghost" onClick={onClose}>
          Cancel
        </Button>
        <Button
          variant="gold"
          disabled={busy}
          onClick={async () => {
            if (await act({ type: "fortify", payload: { from_territory: from, to_territory: to, count } })) onClose();
          }}
        >
          Fortify &amp; end turn
        </Button>
      </div>
    </Modal>
  );
}
