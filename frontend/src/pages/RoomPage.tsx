import { useEffect, useState, type FormEvent } from "react";
import { Link, useParams } from "react-router-dom";
import { Button, FullScreenMessage, Spinner } from "../components/common/ui";
import { Lobby } from "../components/lobby/Lobby";
import { GameScreen } from "../components/game/GameScreen";
import { api, ApiError } from "../services/api";
import { useMap } from "../stores/map";
import { useRoom } from "../stores/room";
import { useSession } from "../stores/session";

type Stage = "session" | "joining" | "ready" | "error";

export function RoomPage() {
  const params = useParams();
  const code = (params.code ?? "").toUpperCase();
  const session = useSession();
  const [stage, setStage] = useState<Stage>("session");
  const [error, setError] = useState<string | null>(null);

  const room = useRoom((s) => s.room);
  const game = useRoom((s) => s.game);
  const me = useRoom((s) => s.me?.id ?? null);
  const spectator = useRoom((s) => s.spectator);
  const busy = useRoom((s) => s.busy);
  const connection = useRoom((s) => s.connection);
  const fatal = useRoom((s) => s.fatal);
  const act = useRoom((s) => s.act);
  const connect = useRoom((s) => s.connect);
  const disconnect = useRoom((s) => s.disconnect);
  const map = useMap((s) => s.map);
  const loadMap = useMap((s) => s.load);

  useEffect(() => {
    if (session.status === "unknown") void session.load();
  }, [session]);

  useEffect(() => {
    void loadMap();
  }, [loadMap]);

  // Join (when possible) and then open the real-time connection.
  useEffect(() => {
    if (!session.player || stage !== "session") return;
    let cancelled = false;
    setStage("joining");
    (async () => {
      try {
        const r = await api.getRoom(code);
        const member = r.players.some((p) => p.player_id === session.player!.id);
        if (!member && r.status === "lobby" && r.players.length < r.max_players) {
          await api.joinRoom(code);
        }
        if (cancelled) return;
        connect(code);
        setStage("ready");
      } catch (e) {
        if (cancelled) return;
        setError(e instanceof ApiError && e.status === 404 ? `Room ${code} does not exist.` : e instanceof Error ? e.message : "Could not open the room.");
        setStage("error");
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [session.player?.id, code]);

  useEffect(() => () => disconnect(), [disconnect]);

  if (session.status === "anonymous" && !session.player) {
    return <NamePrompt code={code} />;
  }
  if (stage === "error" || fatal) {
    return (
      <FullScreenMessage title={fatal ? "Disconnected" : "Room unavailable"}>
        <p className="text-ink-300">{fatal ?? error}</p>
        <Link to="/">
          <Button variant="gold">Back to the main menu</Button>
        </Link>
      </FullScreenMessage>
    );
  }
  if (!room || stage !== "ready") {
    return (
      <FullScreenMessage title="Entering the war room…">
        <Spinner className="h-6 w-6 text-gold-400" />
      </FullScreenMessage>
    );
  }
  if (room.status === "lobby" || !game) {
    if (room.status !== "lobby" && !game) {
      return (
        <FullScreenMessage title="Loading battle…">
          <Spinner className="h-6 w-6 text-gold-400" />
        </FullScreenMessage>
      );
    }
    return <Lobby room={room} me={me} spectator={spectator} busy={busy} connection={connection} act={act} />;
  }
  if (!map) {
    return (
      <FullScreenMessage title="Unrolling the map…">
        <Spinner className="h-6 w-6 text-gold-400" />
      </FullScreenMessage>
    );
  }
  return (
    <>
      {spectator && (
        <div className="bg-ink-800 px-4 py-1.5 text-center text-xs text-ink-300">
          You are spectating this battle. <Link className="text-gold-300 underline" to="/">Main menu</Link>
        </div>
      )}
      <GameScreen game={game} map={map} />
    </>
  );
}

function NamePrompt({ code }: { code: string }) {
  const ensure = useSession((s) => s.ensure);
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!name.trim()) return;
    setBusy(true);
    try {
      await ensure(name.trim());
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not create your session");
      setBusy(false);
    }
  };
  return (
    <FullScreenMessage title={`You've been summoned to room ${code}`}>
      <form onSubmit={submit} className="panel flex w-full max-w-sm flex-col gap-3 p-5">
        <label className="text-left">
          <span className="panel-title">Commander name</span>
          <input
            autoFocus
            value={name}
            onChange={(e) => setName(e.target.value)}
            maxLength={20}
            className="mt-2 h-11 w-full rounded-lg bg-ink-900 px-3 ring-1 ring-white/10 outline-none focus:ring-gold-500/60"
            data-testid="prompt-name"
          />
        </label>
        <Button type="submit" variant="gold" size="lg" disabled={busy || !name.trim()}>
          {busy ? <Spinner /> : "Join the war"}
        </Button>
        {error && <p className="text-sm text-red-300">{error}</p>}
      </form>
    </FullScreenMessage>
  );
}
