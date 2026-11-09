import { useEffect, useState, type FormEvent } from "react";
import { Link, useNavigate } from "react-router-dom";
import { Button, Emblem, Logo, Spinner } from "../components/common/ui";
import { api, ApiError } from "../services/api";
import { useSession } from "../stores/session";
import type { PublicRoom, Visibility } from "../types";

export function HomePage() {
  const navigate = useNavigate();
  const { player, activeRooms, status, load, ensure } = useSession();
  const [name, setName] = useState("");
  const [code, setCode] = useState("");
  const [visibility, setVisibility] = useState<Visibility>("private");
  const [busy, setBusy] = useState<"create" | "join" | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [rooms, setRooms] = useState<PublicRoom[] | null>(null);

  useEffect(() => {
    void load();
  }, [load]);
  useEffect(() => {
    if (player && !name) setName(player.name);
  }, [player, name]);

  useEffect(() => {
    let alive = true;
    const fetchRooms = () =>
      api
        .listRooms()
        .then((r) => alive && setRooms(r.rooms))
        .catch(() => alive && setRooms([]));
    void fetchRooms();
    const t = setInterval(fetchRooms, 5000);
    return () => {
      alive = false;
      clearInterval(t);
    };
  }, []);

  const requireName = (): string | null => {
    const n = name.trim();
    if (!n) {
      setError("Choose a commander name first.");
      return null;
    }
    return n;
  };

  const create = async () => {
    const n = requireName();
    if (!n) return;
    setBusy("create");
    setError(null);
    try {
      await ensure(n);
      const room = await api.createRoom({ visibility });
      navigate(`/room/${room.code}`);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Could not create a room.");
      setBusy(null);
    }
  };

  const join = async (target: string, e?: FormEvent) => {
    e?.preventDefault();
    const n = requireName();
    if (!n) return;
    const c = target.trim().toUpperCase();
    if (!/^[A-Z0-9]{6}$/.test(c)) {
      setError("Room codes have six letters and digits.");
      return;
    }
    setBusy("join");
    setError(null);
    try {
      await ensure(n);
      navigate(`/room/${c}`);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Could not join.");
      setBusy(null);
    }
  };

  return (
    <div className="min-h-full">
      <div className="relative overflow-hidden">
        <HeroMap />
        <div className="relative mx-auto flex max-w-6xl flex-col gap-10 px-4 pt-10 pb-12 sm:px-6 sm:pt-16 lg:flex-row lg:items-start lg:gap-16">
          <div className="flex-1 animate-fade-up">
            <Logo size="lg" />
            <p className="mt-6 max-w-xl text-lg leading-relaxed text-ink-200">
              Raise armies, seize continents and outwit your friends across the shattered world of{" "}
              <span className="font-display text-gold-300">Aetheria</span>. A real-time strategy board game for 2–6 commanders.
            </p>
            <ul className="mt-8 grid max-w-xl grid-cols-2 gap-3 text-sm text-ink-300 sm:grid-cols-3">
              <Feature icon="⚑" title="42 territories" text="across six continents" />
              <Feature icon="⚔" title="Server dice" text="fair, authoritative combat" />
              <Feature icon="⟳" title="Reconnect" text="pick up where you left off" />
            </ul>
            {activeRooms.length > 0 && (
              <div className="mt-8 max-w-xl">
                <div className="panel-title mb-2">Your campaigns</div>
                <div className="flex flex-wrap gap-2">
                  {activeRooms.map((r) => (
                    <Link
                      key={r.code}
                      to={`/room/${r.code}`}
                      className="rounded-lg bg-ink-800/80 px-3 py-2 text-sm ring-1 ring-gold-500/30 transition hover:ring-gold-400"
                    >
                      <span className="font-mono font-bold tracking-widest text-gold-300">{r.code}</span>
                      <span className="ml-2 text-xs text-ink-400">{r.status === "in_game" ? "in battle — rejoin" : "in lobby"}</span>
                    </Link>
                  ))}
                </div>
              </div>
            )}
          </div>

          <div className="panel w-full animate-fade-up p-6 lg:w-[400px]" style={{ animationDelay: "80ms" }}>
            <label className="block">
              <span className="panel-title">Commander name</span>
              <input
                value={name}
                onChange={(e) => setName(e.target.value)}
                maxLength={20}
                placeholder="e.g. Ser Amir"
                autoComplete="nickname"
                className="mt-2 h-11 w-full rounded-lg bg-ink-900 px-3 text-base ring-1 ring-white/10 outline-none placeholder:text-ink-500 focus:ring-gold-500/60"
                data-testid="name-input"
              />
            </label>
            {status === "loading" && <Spinner className="mt-2 h-4 w-4 text-ink-400" />}

            <div className="mt-6 grid grid-cols-2 gap-1 rounded-lg bg-ink-900 p-1 ring-1 ring-white/5" role="radiogroup" aria-label="Room visibility">
              {(["private", "public"] as const).map((v) => (
                <button
                  key={v}
                  role="radio"
                  aria-checked={visibility === v}
                  onClick={() => setVisibility(v)}
                  className={`rounded-md py-1.5 text-sm font-semibold capitalize transition ${visibility === v ? "bg-ink-700 text-ink-100" : "text-ink-400 hover:text-ink-200"}`}
                >
                  {v}
                </button>
              ))}
            </div>
            <Button variant="gold" size="lg" className="mt-3 w-full" onClick={create} disabled={busy !== null} data-testid="create-game">
              {busy === "create" ? <Spinner /> : "Create game"}
            </Button>

            <div className="my-6 flex items-center gap-3 text-xs tracking-[0.2em] text-ink-500 uppercase">
              <span className="h-px flex-1 bg-white/10" />
              or join
              <span className="h-px flex-1 bg-white/10" />
            </div>
            <form className="flex gap-2" onSubmit={(e) => join(code, e)}>
              <input
                value={code}
                onChange={(e) => setCode(e.target.value.toUpperCase())}
                maxLength={6}
                placeholder="ROOM CODE"
                aria-label="Room code"
                className="h-11 min-w-0 flex-1 rounded-lg bg-ink-900 px-3 font-mono text-base tracking-[0.3em] uppercase ring-1 ring-white/10 outline-none placeholder:tracking-[0.2em] placeholder:text-ink-500 focus:ring-gold-500/60"
                data-testid="join-code"
              />
              <Button type="submit" size="lg" disabled={busy !== null} data-testid="join-game">
                {busy === "join" ? <Spinner /> : "Join"}
              </Button>
            </form>
            {error && (
              <p className="mt-4 rounded-md bg-red-950/60 px-3 py-2 text-sm text-red-200 ring-1 ring-red-500/30" role="alert">
                {error}
              </p>
            )}
          </div>
        </div>
      </div>

      <div className="mx-auto grid max-w-6xl gap-6 px-4 pb-16 sm:px-6 lg:grid-cols-[minmax(0,1fr)_400px] lg:gap-16">
        <section aria-label="How to play">
          <h2 className="font-display text-2xl font-semibold text-gold-300">How to play</h2>
          <div className="divider my-4" />
          <ol className="grid gap-4 sm:grid-cols-2">
            <Step n={1} title="Gather your rivals">
              Create a room and share the invitation link. Everyone picks a banner colour and readies up.
            </Step>
            <Step n={2} title="Divide the world">
              Territories are dealt at random. Players take turns placing their remaining starting armies.
            </Step>
            <Step n={3} title="Reinforce">
              Each turn you receive max(3, territories ÷ 3) armies, plus bonuses for whole continents.
            </Step>
            <Step n={4} title="Attack">
              Attack neighbouring enemy lands with up to three dice against two. Highest dice are compared; ties defend.
            </Step>
            <Step n={5} title="Fortify">
              Finish your turn by moving armies once through a chain of your own territories.
            </Step>
            <Step n={6} title="Conquer">
              Earn a card for every turn you capture land and trade sets for armies. Hold every territory to win.
            </Step>
          </ol>
        </section>

        <section aria-label="Public rooms">
          <h2 className="font-display text-2xl font-semibold text-gold-300">Open war councils</h2>
          <div className="divider my-4" />
          {rooms === null ? (
            <Spinner className="h-5 w-5 text-ink-400" />
          ) : rooms.length === 0 ? (
            <p className="text-sm text-ink-400">No public rooms right now. Create one and set it to public!</p>
          ) : (
            <ul className="space-y-2">
              {rooms.map((r) => (
                <li key={r.code} className="panel flex items-center gap-3 px-4 py-3">
                  <span className="font-mono font-bold tracking-widest text-gold-300">{r.code}</span>
                  <span className="min-w-0 flex-1 truncate text-sm text-ink-300">{r.host_name}'s room</span>
                  <span className="text-xs text-ink-400 tabular-nums">
                    {r.player_count}/{r.max_players}
                  </span>
                  <Button size="sm" onClick={() => join(r.code)} disabled={busy !== null}>
                    Join
                  </Button>
                </li>
              ))}
            </ul>
          )}
        </section>
      </div>
    </div>
  );
}

function Feature({ icon, title, text }: { icon: string; title: string; text: string }) {
  return (
    <li className="rounded-lg border border-white/5 bg-ink-900/50 p-3">
      <div className="text-lg text-gold-400">{icon}</div>
      <div className="mt-1 font-semibold text-ink-100">{title}</div>
      <div className="text-xs">{text}</div>
    </li>
  );
}

function Step({ n, title, children }: { n: number; title: string; children: string }) {
  return (
    <li className="flex gap-3">
      <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full border border-gold-600/50 font-display font-bold text-gold-300">
        {n}
      </span>
      <div>
        <div className="font-semibold text-ink-100">{title}</div>
        <p className="mt-0.5 text-sm text-ink-300">{children}</p>
      </div>
    </li>
  );
}

/** Faint decorative world map behind the hero, drawn from the real board. */
function HeroMap() {
  const [paths, setPaths] = useState<string[]>([]);
  useEffect(() => {
    api
      .getMap()
      .then((m) => setPaths(m.continents.map((c) => c.path)))
      .catch(() => setPaths([]));
  }, []);
  return (
    <svg viewBox="0 0 1400 800" className="pointer-events-none absolute inset-0 h-full w-full opacity-[0.13]" preserveAspectRatio="xMidYMid slice" aria-hidden>
      {paths.map((d, i) => (
        <path key={i} d={d} fill="none" stroke="#e5b95d" strokeWidth="1.5" />
      ))}
      {paths.length === 0 && <Emblem />}
    </svg>
  );
}
