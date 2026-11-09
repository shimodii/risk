import { useCallback, useMemo, useState } from "react";
import Board from "../board/Board";
import { ColorDot } from "../common/ui";
import { TopBar } from "../common/TopBar";
import { PlayerPanel } from "../player/PlayerPanel";
import { ActionPanel } from "./ActionPanel";
import { CombatDialog, FortifyDialog, MoveDialog } from "./Dialogs";
import { GameLog } from "./GameLog";
import { CombatBanner, VictoryScreen } from "./Overlays";
import { TerritoryInfo } from "./TerritoryInfo";
import { continentOwners, PHASE_LABEL } from "../../lib/board";
import { useGameInteraction } from "../../hooks/useGameInteraction";
import { useMap } from "../../stores/map";
import { useRoom } from "../../stores/room";
import type { GameView, WorldMap } from "../../types";

export function GameScreen({ game, map }: { game: GameView; map: WorldMap }) {
  const adjacency = useMap((s) => s.adjacency);
  const room = useRoom((s) => s.room);
  const me = useRoom((s) => s.me?.id ?? null);
  const spectator = useRoom((s) => s.spectator);
  const selected = useRoom((s) => s.selected);
  const target = useRoom((s) => s.target);
  const combat = useRoom((s) => s.combat);
  const log = useRoom((s) => s.log);
  const busy = useRoom((s) => s.busy);
  const connection = useRoom((s) => s.connection);
  const act = useRoom((s) => s.act);
  const select = useRoom((s) => s.select);
  const setTarget = useRoom((s) => s.setTarget);
  const [hovered, setHovered] = useState<string | null>(null);

  const interaction = useGameInteraction(game, adjacency, me, spectator, selected, select, setTarget);
  const colors = useMemo(() => Object.fromEntries(game.players.map((p) => [p.id, p.color])), [game.players]);
  const closeTarget = useCallback(() => setTarget(null), [setTarget]);
  const current = game.players.find((p) => p.id === game.current_player_id);

  const combatOpen = interaction.mode === "attack" && !!selected && !!target;
  const fortifyOpen = interaction.mode === "fortify" && !!selected && !!target;
  const infoId = hovered ?? selected;

  return (
    <div className="flex min-h-full flex-col lg:h-full">
      <TopBar code={room?.code ?? ""} connection={connection}>
        {game.phase !== "finished" && current && (
          <div className="hidden items-center gap-2 rounded-md bg-ink-800/80 px-3 py-1 text-sm ring-1 ring-white/10 sm:flex" data-testid="turn-info">
            <span className="text-ink-400">Turn {Math.max(game.turn, 1)}</span>
            <span className="text-ink-500">·</span>
            <span className="font-semibold text-gold-300">{PHASE_LABEL[game.phase]}</span>
            <span className="text-ink-500">·</span>
            <ColorDot color={current.color} className="h-2.5 w-2.5" />
            <span className="max-w-[120px] truncate">{current.id === me ? "You" : current.name}</span>
          </div>
        )}
      </TopBar>

      <div className="grid flex-1 grid-cols-1 gap-3 px-3 pb-3 lg:min-h-0 lg:grid-cols-[250px_minmax(0,1fr)] lg:grid-rows-[minmax(0,1fr)_auto]">
        <div className="order-2 lg:order-1 lg:row-span-2 lg:overflow-y-auto scrollbar-thin">
          <PlayerPanel game={game} me={me} hostId={room?.host_id} presence={room?.presence ?? {}} />
        </div>

        <main className="relative order-1 aspect-[7/5] overflow-hidden rounded-xl border border-white/[0.06] bg-sea-950 shadow-2xl md:aspect-auto md:min-h-[56vh] lg:order-2 lg:min-h-0">
          <Board
            map={map}
            territories={game.territories}
            colors={colors}
            me={me}
            selected={selected}
            highlighted={interaction.highlighted}
            highlightKind={interaction.highlightKind}
            interactive={interaction.interactive}
            combat={game.phase === "attack" ? (game.last_combat ?? null) : null}
            onTerritoryClick={interaction.onTerritoryClick}
            onHover={setHovered}
          />
          <CombatBanner combat={combat} game={game} map={map} hidden={combatOpen} />
          {infoId && (
            <div className="absolute top-3 left-3 hidden md:block">
              <TerritoryInfo id={infoId} game={game} map={map} />
            </div>
          )}
          <ContinentLegend map={map} game={game} />
        </main>

        <div className="order-3 grid grid-cols-1 gap-3 md:grid-cols-[minmax(0,1fr)_minmax(320px,420px)] lg:h-[250px] lg:min-h-0">
          <GameLog entries={log} players={game.players} className="h-[220px] md:h-[260px] lg:h-auto" />
          <ActionPanel game={game} map={map} me={me} mode={interaction.mode} selected={selected} busy={busy} act={act} />
        </div>
      </div>

      {combatOpen && me && (
        <CombatDialog game={game} map={map} me={me} from={selected!} to={target!} combat={combat} busy={busy} act={act} onClose={closeTarget} />
      )}
      {fortifyOpen && <FortifyDialog game={game} map={map} from={selected!} to={target!} busy={busy} act={act} onClose={closeTarget} />}
      {interaction.mode === "move" && game.pending_move && (
        <MoveDialog key={`${game.pending_move.from}-${game.pending_move.to}`} game={game} map={map} busy={busy} act={act} />
      )}
      {game.phase === "finished" && (
        <VictoryScreen game={game} me={me} isHost={room?.host_id === me} onRematch={() => act({ type: "rematch" })} />
      )}
    </div>
  );
}

function ContinentLegend({ map, game }: { map: WorldMap; game: GameView }) {
  const [open, setOpen] = useState(false);
  const owners = useMemo(() => continentOwners(game, map), [map, game]);
  return (
    <div className="absolute bottom-2 left-2 text-xs">
      <button
        onClick={() => setOpen((o) => !o)}
        className="rounded-md bg-ink-900/80 px-2.5 py-1.5 font-semibold text-ink-200 ring-1 ring-white/10 backdrop-blur hover:bg-ink-700"
        aria-expanded={open}
      >
        Continents {open ? "▾" : "▸"}
      </button>
      {open && (
        <ul className="panel mt-1 w-56 animate-fade-up space-y-1 p-2">
          {map.continents.map((c) => {
            const owner = game.players.find((p) => p.id === owners.get(c.id));
            const count = map.territories.filter((t) => t.continent === c.id).length;
            return (
              <li key={c.id} className="flex items-center gap-2">
                <span className="flex-1 truncate">{c.name}</span>
                <span className="text-ink-400">{count}</span>
                <span className="w-6 text-right font-bold text-gold-300">+{c.bonus}</span>
                <span className="w-3">{owner && <ColorDot color={owner.color} className="h-2.5 w-2.5" />}</span>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
