import { useEffect, useRef } from "react";
import { ColorDot } from "../common/ui";
import type { GamePlayer, LogEntry } from "../../types";

const ICONS: Record<string, string> = {
  combat: "⚔",
  territory_conquered: "⚑",
  continent_captured: "♜",
  player_eliminated: "☠",
  game_finished: "♛",
  cards_traded: "▤",
  card_earned: "▤",
  turn_started: "◆",
  fortified: "⇄",
  auto_turn: "⏸",
};

const EMPHASIS: Record<string, string> = {
  territory_conquered: "text-ink-100",
  continent_captured: "text-gold-300",
  player_eliminated: "text-red-300",
  game_finished: "text-gold-200 font-semibold",
  turn_started: "text-ink-100 font-medium",
  setup_complete: "text-gold-300",
  game_started: "text-gold-300",
};

export function GameLog({ entries, players, className = "" }: { entries: LogEntry[]; players: GamePlayer[]; className?: string }) {
  const ref = useRef<HTMLOListElement>(null);
  const pinned = useRef(true);
  useEffect(() => {
    const el = ref.current;
    if (el && pinned.current) el.scrollTop = el.scrollHeight;
  }, [entries]);
  const colorOf = (id?: string) => players.find((p) => p.id === id)?.color;

  return (
    <section className={`panel flex min-h-0 flex-col p-3 ${className}`} aria-label="Game log">
      <h2 className="panel-title mb-2 px-1">Chronicle</h2>
      <ol
        ref={ref}
        onScroll={(e) => {
          const el = e.currentTarget;
          pinned.current = el.scrollHeight - el.scrollTop - el.clientHeight < 24;
        }}
        className="scrollbar-thin min-h-0 flex-1 space-y-1 overflow-y-auto pr-1 text-[13px] leading-snug"
      >
        {entries.length === 0 && <li className="text-ink-400 italic">The chronicle is empty.</li>}
        {entries.map((e) => {
          const color = colorOf(e.actor);
          return (
            <li key={e.seq} className={`flex animate-fade-up gap-2 ${EMPHASIS[e.type] ?? "text-ink-300"}`}>
              <span className="mt-[3px] w-3 shrink-0 text-center text-[11px] text-ink-400" aria-hidden>
                {ICONS[e.type] ?? "·"}
              </span>
              {color ? <ColorDot color={color} className="mt-[5px] h-2 w-2" /> : <span className="w-2 shrink-0" />}
              <span>{e.message}</span>
            </li>
          );
        })}
      </ol>
    </section>
  );
}
