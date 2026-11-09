import { ColorDot } from "../common/ui";
import { palette } from "../../lib/colors";
import type { GameView, PresenceInfo } from "../../types";

export function PlayerPanel({
  game,
  me,
  hostId,
  presence,
}: {
  game: GameView;
  me: string | null;
  hostId?: string;
  presence: Record<string, PresenceInfo>;
}) {
  const total = Object.keys(game.territories).length || 1;
  return (
    <section className="panel flex flex-col gap-2 p-3" aria-label="Players">
      <h2 className="panel-title px-1">Commanders</h2>
      <ul className="flex gap-2 overflow-x-auto pb-1 lg:flex-col lg:overflow-visible lg:pb-0">
        {game.players.map((p) => {
          const current = p.id === game.current_player_id && game.phase !== "finished";
          const out = p.status === "eliminated";
          const online = presence[p.id]?.connected ?? false;
          const pal = palette(p.color);
          return (
            <li
              key={p.id}
              data-testid={`player-${p.id}`}
              className={`relative min-w-[190px] rounded-lg border px-3 py-2 transition-all lg:min-w-0 ${
                current ? "border-gold-500/70 bg-gold-500/[0.07] shadow-[0_0_24px_-8px_rgb(217_164_65/0.6)]" : "border-white/5 bg-ink-900/60"
              } ${out ? "opacity-45" : ""}`}
            >
              {current && <span className="absolute top-2 -left-px h-[calc(100%-1rem)] w-[3px] rounded-r bg-gold-400" aria-hidden />}
              <div className="flex items-center gap-2">
                <ColorDot color={p.color} className="h-3.5 w-3.5" />
                <span className={`truncate font-semibold ${out ? "line-through" : ""}`} title={p.name}>
                  {p.name}
                </span>
                {p.id === me && <span className="rounded bg-white/10 px-1.5 text-[10px] font-bold tracking-wide text-ink-200 uppercase">You</span>}
                {p.id === hostId && (
                  <span title="Host" aria-label="Host" className="text-gold-400">
                    ♛
                  </span>
                )}
                <span
                  className={`ml-auto h-2 w-2 shrink-0 rounded-full ${online ? "bg-emerald-400 shadow-[0_0_6px] shadow-emerald-400" : "bg-ink-500"}`}
                  title={online ? "Connected" : "Disconnected"}
                  aria-label={online ? "Connected" : "Disconnected"}
                />
              </div>
              {out ? (
                <div className="mt-1 text-xs text-ink-300">
                  ☠ Eliminated{p.eliminated_by ? ` by ${game.players.find((x) => x.id === p.eliminated_by)?.name ?? "?"}` : ""}
                </div>
              ) : (
                <>
                  <div className="mt-1.5 grid grid-cols-3 gap-1 text-[11px] text-ink-300">
                    <Stat label="Lands" value={p.territories} />
                    <Stat label="Armies" value={p.armies} />
                    <Stat label="Cards" value={p.card_count} />
                  </div>
                  <div className="mt-1.5 h-1 overflow-hidden rounded-full bg-black/40">
                    <div
                      className="h-full rounded-full transition-all duration-500"
                      style={{ width: `${(p.territories / total) * 100}%`, background: pal.base }}
                    />
                  </div>
                  {game.phase === "setup" && p.setup_armies > 0 && (
                    <div className="mt-1 text-[11px] text-ink-300">{p.setup_armies} armies left to place</div>
                  )}
                </>
              )}
              {current && <div className="mt-1 text-[11px] font-semibold tracking-wide text-gold-300 uppercase">Taking turn</div>}
            </li>
          );
        })}
      </ul>
    </section>
  );
}

function Stat({ label, value }: { label: string; value: number }) {
  return (
    <div>
      <div className="text-sm font-bold text-ink-100 tabular-nums">{value}</div>
      <div className="tracking-wide uppercase">{label}</div>
    </div>
  );
}
