import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { Button, ColorDot } from "../common/ui";
import { TopBar, copyInvite, inviteLink } from "../common/TopBar";
import { COLOR_IDS, palette } from "../../lib/colors";
import { api } from "../../services/api";
import { toast } from "../../stores/toasts";
import type { ColorId, ClientAction, RoomState } from "../../types";
import type { ConnectionStatus } from "../../services/socket";

export interface LobbyProps {
  room: RoomState;
  me: string | null;
  spectator: boolean;
  busy: boolean;
  connection: ConnectionStatus | "idle";
  act: (a: ClientAction) => Promise<boolean>;
}

export function Lobby({ room, me, spectator, busy, connection, act }: LobbyProps) {
  const navigate = useNavigate();
  const self = room.players.find((p) => p.player_id === me);
  const isHost = room.host_id === me;
  const others = room.players.filter((p) => p.player_id !== room.host_id);
  const everyoneReady = others.every((p) => p.ready);
  const canStart = isHost && room.players.length >= 2 && everyoneReady;
  const taken = new Set(room.players.filter((p) => p.player_id !== me).map((p) => p.color));
  const [name, setName] = useState(self?.name ?? "");
  const [leaving, setLeaving] = useState(false);

  const leave = async () => {
    setLeaving(true);
    try {
      await api.leaveRoom(room.code);
      navigate("/");
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Could not leave the room");
      setLeaving(false);
    }
  };

  const startHint = !isHost
    ? "Waiting for the host to start the game."
    : room.players.length < 2
      ? "Invite at least one more commander."
      : !everyoneReady
        ? "Waiting for every commander to be ready."
        : "All commanders are ready!";

  return (
    <div className="flex min-h-full flex-col">
      <TopBar code={room.code} connection={connection} />
      <div className="mx-auto grid w-full max-w-6xl flex-1 grid-cols-1 gap-4 p-3 sm:p-6 lg:grid-cols-[minmax(0,1fr)_360px]">
        <section className="panel flex flex-col p-5 sm:p-7" aria-label="Lobby">
          <div className="flex flex-wrap items-end justify-between gap-4">
            <div>
              <div className="panel-title">War Council</div>
              <h1 className="mt-1 font-display text-3xl font-bold tracking-wide sm:text-4xl">
                Room <span className="font-mono tracking-[0.2em] text-gold-300">{room.code}</span>
              </h1>
              <p className="mt-1 text-sm text-ink-300">
                {room.visibility === "public" ? "Public room — listed on the main menu." : "Private room — invite only."}
              </p>
            </div>
            <div className="flex w-full flex-col gap-2 sm:w-auto">
              <div className="flex items-center gap-2 rounded-lg bg-ink-900/80 px-3 py-2 ring-1 ring-white/10">
                <span className="truncate font-mono text-xs text-ink-300" data-testid="invite-link">
                  {inviteLink(room.code)}
                </span>
              </div>
              <Button variant="secondary" size="sm" onClick={() => copyInvite(room.code)}>
                Copy invitation link
              </Button>
            </div>
          </div>

          <div className="divider my-6" />

          <ul className="grid grid-cols-1 gap-3 sm:grid-cols-2" data-testid="lobby-players">
            {Array.from({ length: room.max_players }).map((_, i) => {
              const p = room.players[i];
              if (!p) {
                return (
                  <li key={`empty-${i}`} className="flex h-[76px] items-center justify-center rounded-xl border border-dashed border-white/10 text-sm text-ink-500">
                    Awaiting commander…
                  </li>
                );
              }
              const online = room.presence[p.player_id]?.connected ?? false;
              const pal = palette(p.color);
              const ready = p.ready || p.player_id === room.host_id;
              return (
                <li
                  key={p.player_id}
                  className="flex h-[76px] animate-fade-up items-center gap-3 rounded-xl border bg-ink-900/70 px-4"
                  style={{ borderColor: `${pal.base}55`, boxShadow: `inset 4px 0 0 ${pal.base}` }}
                  data-testid="lobby-player"
                >
                  <ColorDot color={p.color} className="h-8 w-8" />
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-1.5">
                      <span className="truncate font-semibold">{p.name}</span>
                      {p.player_id === me && <span className="rounded bg-white/10 px-1.5 text-[10px] font-bold text-ink-200 uppercase">You</span>}
                      {p.player_id === room.host_id && (
                        <span className="text-gold-400" title="Host">
                          ♛
                        </span>
                      )}
                    </div>
                    <div className="mt-0.5 flex items-center gap-1.5 text-xs text-ink-400">
                      <span className={`h-1.5 w-1.5 rounded-full ${online ? "bg-emerald-400" : "bg-ink-500"}`} />
                      {online ? "Connected" : "Away"}
                    </div>
                  </div>
                  <span
                    className={`rounded-full px-2.5 py-1 text-[11px] font-bold tracking-wide uppercase ${
                      ready ? "bg-emerald-500/15 text-emerald-300 ring-1 ring-emerald-400/30" : "bg-white/5 text-ink-400 ring-1 ring-white/10"
                    }`}
                  >
                    {p.player_id === room.host_id ? "Host" : p.ready ? "Ready" : "Not ready"}
                  </span>
                </li>
              );
            })}
          </ul>

          <div className="mt-auto pt-8">
            <h2 className="panel-title mb-2">Rules of engagement</h2>
            <ul className="grid gap-x-6 gap-y-1 text-sm text-ink-300 sm:grid-cols-2">
              <li>• Territories are dealt randomly; take turns placing starting armies.</li>
              <li>• Each turn: reinforce, attack, then fortify once.</li>
              <li>• Reinforcements: max(3, lands ÷ 3) + continent bonuses.</li>
              <li>• Up to 3 attack dice vs 2 defence dice; ties favour the defender.</li>
              <li>• Conquer a land in your turn to earn a territory card.</li>
              <li>• Trade sets of cards for ever-growing reinforcements.</li>
            </ul>
          </div>
        </section>

        <aside className="flex flex-col gap-4">
          {self && !spectator ? (
            <section className="panel p-5" aria-label="Your commander">
              <h2 className="panel-title mb-3">Your commander</h2>
              <form
                className="flex gap-2"
                onSubmit={(e) => {
                  e.preventDefault();
                  if (name.trim() && name.trim() !== self.name) void act({ type: "set_name", payload: { name: name.trim() } });
                }}
              >
                <input
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  maxLength={20}
                  aria-label="Display name"
                  className="h-10 min-w-0 flex-1 rounded-lg bg-ink-900 px-3 text-sm ring-1 ring-white/10 outline-none focus:ring-gold-500/60"
                />
                <Button type="submit" size="md" disabled={busy || !name.trim() || name.trim() === self.name}>
                  Rename
                </Button>
              </form>
              <div className="mt-4 text-xs font-semibold tracking-wide text-ink-400 uppercase">Banner colour</div>
              <div className="mt-2 flex flex-wrap gap-2" role="radiogroup" aria-label="Banner colour">
                {COLOR_IDS.map((c: ColorId) => (
                  <button
                    key={c}
                    role="radio"
                    aria-checked={self.color === c}
                    aria-label={palette(c).label}
                    title={taken.has(c) ? `${palette(c).label} (taken)` : palette(c).label}
                    disabled={taken.has(c) || busy}
                    onClick={() => act({ type: "set_color", payload: { color: c } })}
                    className={`rounded-full p-1 ring-2 transition ${self.color === c ? "ring-gold-300" : "ring-transparent hover:ring-white/30"} disabled:opacity-25`}
                  >
                    <ColorDot color={c} className="h-7 w-7" />
                  </button>
                ))}
              </div>
            </section>
          ) : (
            <section className="panel p-5 text-sm text-ink-300">You are viewing this lobby as a spectator.</section>
          )}

          <SettingsPanel room={room} isHost={isHost && !spectator} busy={busy} act={act} />

          <section className="panel flex flex-col gap-3 p-5">
            <p className="text-sm text-ink-300" data-testid="start-hint">
              {startHint}
            </p>
            {self && !isHost && (
              <Button
                variant={self.ready ? "secondary" : "gold"}
                size="lg"
                disabled={busy}
                onClick={() => act({ type: "set_ready", payload: { ready: !self.ready } })}
              >
                {self.ready ? "Not ready" : "I'm ready"}
              </Button>
            )}
            {isHost && (
              <Button variant="gold" size="lg" disabled={!canStart || busy} onClick={() => act({ type: "start_game" })}>
                Start the war
              </Button>
            )}
            {self && (
              <Button variant="ghost" size="sm" disabled={leaving} onClick={leave}>
                Leave room
              </Button>
            )}
          </section>
        </aside>
      </div>
    </div>
  );
}

function SettingsPanel({ room, isHost, busy, act }: { room: RoomState; isHost: boolean; busy: boolean; act: LobbyProps["act"] }) {
  const update = (payload: Extract<ClientAction, { type: "update_settings" }>["payload"]) => act({ type: "update_settings", payload });
  const row = "flex items-center justify-between gap-3 py-2";
  const select = "h-9 rounded-md bg-ink-900 px-2 text-sm ring-1 ring-white/10 disabled:opacity-60";
  return (
    <section className="panel p-5" aria-label="Game settings">
      <div className="mb-1 flex items-center justify-between">
        <h2 className="panel-title">Game settings</h2>
        {!isHost && <span className="text-[11px] text-ink-400">Host controls</span>}
      </div>
      <div className="divide-y divide-white/5 text-sm">
        <label className={row}>
          <span className="text-ink-300">Visibility</span>
          <select
            className={select}
            value={room.visibility}
            disabled={!isHost || busy}
            onChange={(e) => update({ visibility: e.target.value as "public" | "private" })}
          >
            <option value="private">Private</option>
            <option value="public">Public</option>
          </select>
        </label>
        <label className={row}>
          <span className="text-ink-300">Max players</span>
          <select
            className={select}
            value={room.max_players}
            disabled={!isHost || busy}
            onChange={(e) => update({ max_players: Number(e.target.value) })}
          >
            {[2, 3, 4, 5, 6].map((n) => (
              <option key={n} value={n} disabled={n < room.players.length}>
                {n}
              </option>
            ))}
          </select>
        </label>
        <label className={row}>
          <span className="text-ink-300">Armies per placement round</span>
          <select
            className={select}
            value={room.settings.setup_armies_per_turn}
            disabled={!isHost || busy}
            onChange={(e) => update({ setup_armies_per_turn: Number(e.target.value) })}
          >
            {[1, 2, 3, 5, 10].map((n) => (
              <option key={n} value={n}>
                {n}
              </option>
            ))}
          </select>
        </label>
        <label className={row}>
          <span className="text-ink-300">Wild cards</span>
          <input
            type="checkbox"
            className="h-4 w-4 accent-gold-500"
            checked={room.settings.wild_cards}
            disabled={!isHost || busy}
            onChange={(e) => update({ wild_cards: e.target.checked })}
          />
        </label>
      </div>
    </section>
  );
}
