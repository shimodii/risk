import { useCallback, useMemo } from "react";
import { attackTargets, fortifyTargets, type Adjacency } from "../lib/board";
import type { HighlightKind } from "../components/board/Board";
import type { GameView } from "../types";

export type InteractionMode = "spectate" | "waiting" | "deploy" | "attack" | "fortify" | "move" | "finished";

export interface Interaction {
  mode: InteractionMode;
  isMyTurn: boolean;
  interactive: Set<string> | undefined;
  highlighted: Set<string>;
  highlightKind: HighlightKind;
  onTerritoryClick: (id: string) => void;
}

export function interactionMode(game: GameView, me: string | null, spectator: boolean): InteractionMode {
  if (game.phase === "finished") return "finished";
  if (spectator || !me) return "spectate";
  if (game.current_player_id !== me) return "waiting";
  if (game.pending_move) return "move";
  if (game.phase === "setup" || game.phase === "reinforce") return "deploy";
  if (game.phase === "attack") return game.reinforcements > 0 ? "deploy" : "attack";
  return "fortify";
}

/**
 * Derives what the board should highlight and how clicks behave for the
 * current phase. The rules here only guide the player; every action is
 * validated again by the server.
 */
export function useGameInteraction(
  game: GameView | null,
  adjacency: Adjacency,
  me: string | null,
  spectator: boolean,
  selected: string | null,
  select: (id: string | null) => void,
  setTarget: (id: string | null) => void,
): Interaction {
  const mode = game ? interactionMode(game, me, spectator) : "spectate";

  const { interactive, highlighted, highlightKind } = useMemo(() => {
    const none = { interactive: undefined, highlighted: new Set<string>(), highlightKind: "adjacent" as HighlightKind };
    if (!game || !me) {
      return selected ? { ...none, highlighted: new Set(adjacency.get(selected) ?? []) } : none;
    }
    const own = Object.entries(game.territories)
      .filter(([, t]) => t.owner === me)
      .map(([id]) => id);
    switch (mode) {
      case "deploy":
        return { interactive: new Set(own), highlighted: new Set<string>(), highlightKind: "adjacent" as HighlightKind };
      case "attack": {
        const sources = own.filter((id) => attackTargets(game, adjacency, id, me).length > 0);
        if (selected && game.territories[selected]?.owner === me) {
          const targets = attackTargets(game, adjacency, selected, me);
          return { interactive: new Set([...sources, ...targets]), highlighted: new Set(targets), highlightKind: "attack" as HighlightKind };
        }
        return { interactive: new Set(sources), highlighted: new Set<string>(), highlightKind: "attack" as HighlightKind };
      }
      case "fortify": {
        const sources = own.filter((id) => (game.territories[id]?.armies ?? 0) > 1);
        if (selected && game.territories[selected]?.owner === me) {
          const targets = fortifyTargets(game, adjacency, selected, me);
          return { interactive: new Set([...sources, ...targets]), highlighted: new Set(targets), highlightKind: "fortify" as HighlightKind };
        }
        return { interactive: new Set(sources), highlighted: new Set<string>(), highlightKind: "fortify" as HighlightKind };
      }
      default:
        return selected ? { ...none, highlighted: new Set(adjacency.get(selected) ?? []) } : none;
    }
  }, [game, me, mode, selected, adjacency]);

  const onTerritoryClick = useCallback(
    (id: string) => {
      if (id === selected) {
        select(null);
        return;
      }
      if ((mode === "attack" || mode === "fortify") && selected && highlighted.has(id)) {
        setTarget(id);
        return;
      }
      if (interactive && !interactive.has(id)) {
        // Outside the actionable set: show info only when nothing actionable is selected.
        if (mode === "deploy" || mode === "attack" || mode === "fortify") {
          select(null);
          return;
        }
      }
      select(id);
    },
    [mode, selected, highlighted, interactive, select, setTarget],
  );

  return { mode, isMyTurn: mode !== "spectate" && mode !== "waiting" && mode !== "finished", interactive, highlighted, highlightKind, onTerritoryClick };
}
