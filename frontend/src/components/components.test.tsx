import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import Board from "./board/Board";
import { Lobby } from "./lobby/Lobby";
import { PlayerPanel } from "./player/PlayerPanel";
import { CombatDialog, MoveDialog } from "./game/Dialogs";
import { ActionPanel } from "./game/ActionPanel";
import { fixtureGame, fixtureMap, fixtureRoom } from "../test/fixtures";
import type { ClientAction } from "../types";

function mockAct() {
  return vi.fn<(a: ClientAction) => Promise<boolean>>().mockResolvedValue(true);
}

describe("Board", () => {
  const game = fixtureGame();
  const colors = { p1: "crimson", p2: "cobalt" };

  it("renders every territory with its army count", () => {
    const { container } = render(<Board map={fixtureMap} territories={game.territories} colors={colors} me="p1" />);
    expect(container.querySelectorAll("path[data-territory]")).toHaveLength(5);
    expect(screen.getByRole("button", { name: "Birch, 5 armies" })).toBeInTheDocument();
    expect(screen.getByText("Dogwood")).toBeInTheDocument();
  });

  it("reports clicks and marks selection, ownership and highlights", async () => {
    const onClick = vi.fn();
    const { container } = render(
      <Board
        map={fixtureMap}
        territories={game.territories}
        colors={colors}
        me="p1"
        selected="a2"
        highlighted={new Set(["b1"])}
        highlightKind="attack"
        interactive={new Set(["a2", "b1"])}
        onTerritoryClick={onClick}
      />,
    );
    await userEvent.click(screen.getByRole("button", { name: "Cedar, 3 armies" }));
    expect(onClick).toHaveBeenCalledWith("b1");
    expect(container.querySelector('[data-territory="a2"]')).toHaveAttribute("data-selected", "true");
    expect(container.querySelector('[data-territory="b1"]')).toHaveAttribute("data-highlighted", "true");
    expect(container.querySelectorAll("path[data-mine]")).toHaveLength(3);
  });
});

describe("PlayerPanel", () => {
  it("shows stats, connection and turn indicators", () => {
    const game = fixtureGame({ players: [...fixtureGame().players.slice(0, 1), { ...fixtureGame().players[1]!, status: "eliminated", eliminated_by: "p1" }] });
    render(<PlayerPanel game={game} me="p1" hostId="p1" presence={fixtureRoom().presence} />);
    const alice = screen.getByTestId("player-p1");
    expect(within(alice).getByText("You")).toBeInTheDocument();
    expect(within(alice).getByText("Taking turn")).toBeInTheDocument();
    expect(within(alice).getByLabelText("Connected")).toBeInTheDocument();
    const bob = screen.getByTestId("player-p2");
    expect(within(bob).getByText(/Eliminated by Alice/)).toBeInTheDocument();
    expect(within(bob).getByLabelText("Disconnected")).toBeInTheDocument();
  });
});

describe("Lobby", () => {
  const renderLobby = (me: string, room = fixtureRoom()) => {
    const act = mockAct();
    render(
      <MemoryRouter>
        <Lobby room={room} me={me} spectator={false} busy={false} connection="open" act={act} />
      </MemoryRouter>,
    );
    return act;
  };

  it("lets the host start only when everyone is ready", async () => {
    renderLobby("p1");
    expect(screen.getAllByTestId("lobby-player")).toHaveLength(2);
    expect(screen.getAllByText("Awaiting commander…")).toHaveLength(2);
    expect(screen.getByRole("button", { name: "Start the war" })).toBeDisabled();
    expect(screen.getByTestId("start-hint")).toHaveTextContent("Waiting for every commander");
  });

  it("enables start for a ready room", async () => {
    const room = fixtureRoom();
    room.players[1]!.ready = true;
    const act = renderLobby("p1", room);
    await userEvent.click(screen.getByRole("button", { name: "Start the war" }));
    expect(act).toHaveBeenCalledWith({ type: "start_game" });
  });

  it("lets other players ready up and pick a free colour", async () => {
    const act = renderLobby("p2");
    expect(screen.queryByRole("button", { name: "Start the war" })).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "I'm ready" }));
    expect(act).toHaveBeenCalledWith({ type: "set_ready", payload: { ready: true } });
    expect(screen.getByRole("radio", { name: "Crimson" })).toBeDisabled();
    await userEvent.click(screen.getByRole("radio", { name: "Jade" }));
    expect(act).toHaveBeenCalledWith({ type: "set_color", payload: { color: "jade" } });
    // Settings are read-only for non-hosts.
    expect(screen.getAllByRole("combobox")[0]).toBeDisabled();
  });
});

describe("Combat interface", () => {
  it("limits dice to available armies and sends the attack", async () => {
    const act = mockAct();
    const game = fixtureGame({ territories: { ...fixtureGame().territories, a2: { owner: "p1", armies: 3 } } });
    render(<CombatDialog game={game} map={fixtureMap} me="p1" from="a2" to="b1" combat={null} busy={false} act={act} onClose={() => {}} />);
    expect(screen.getByTestId("attacker-armies")).toHaveTextContent("3");
    expect(screen.getByTestId("defender-armies")).toHaveTextContent("3");
    expect(screen.getByRole("radio", { name: "3" })).toBeDisabled();
    await userEvent.click(screen.getByRole("button", { name: "Roll 2 dice" }));
    expect(act).toHaveBeenCalledWith({ type: "attack", payload: { from_territory: "a2", to_territory: "b1", attacker_dice: 2, blitz: false } });
    await userEvent.click(screen.getByRole("button", { name: "Blitz" }));
    expect(act).toHaveBeenLastCalledWith({ type: "attack", payload: { from_territory: "a2", to_territory: "b1", attacker_dice: 2, blitz: true } });
  });

  it("shows server dice results and casualties", () => {
    const { rerender } = render(
      <CombatDialog game={fixtureGame()} map={fixtureMap} me="p1" from="a2" to="b1" combat={null} busy={false} act={mockAct()} onClose={() => {}} />,
    );
    rerender(
      <CombatDialog
        game={fixtureGame()}
        map={fixtureMap}
        me="p1"
        from="a2"
        to="b1"
        combat={{ id: 3, from: "a2", to: "b1", attacker: "p1", defender: "p2", attacker_dice: [6, 4, 1], defender_dice: [5, 4], attacker_losses: 1, defender_losses: 1, rounds: 1, conquered: false }}
        busy={false}
        act={mockAct()}
        onClose={() => {}}
      />,
    );
    expect(screen.getByLabelText("Attacker rolled 6")).toBeInTheDocument();
    expect(screen.getByLabelText("Defender rolled 5")).toBeInTheDocument();
    expect(screen.getByText(/You lost/)).toHaveTextContent("You lost 1, defender lost 1");
  });

  it("moves armies after a conquest", async () => {
    const act = mockAct();
    render(<MoveDialog game={fixtureGame({ pending_move: { from: "a2", to: "b1", min: 2, max: 4 } })} map={fixtureMap} busy={false} act={act} />);
    await userEvent.click(screen.getByRole("button", { name: "Decrease armies to move" }));
    await userEvent.click(screen.getByRole("button", { name: "Move 3 armies" }));
    expect(act).toHaveBeenCalledWith({ type: "move_armies", payload: { count: 3 } });
  });
});

describe("Action panel phases", () => {
  it("deploys reinforcements to the selected territory", async () => {
    const act = mockAct();
    render(<ActionPanel game={fixtureGame({ phase: "reinforce", reinforcements: 4 })} map={fixtureMap} me="p1" mode="deploy" selected="a2" busy={false} act={act} />);
    expect(screen.getByTestId("armies-to-deploy")).toHaveTextContent("4");
    await userEvent.click(screen.getByRole("button", { name: "All 4" }));
    expect(act).toHaveBeenCalledWith({ type: "deploy_armies", payload: { territory: "a2", count: 4 } });
  });

  it("requires trading when holding five cards", () => {
    const cards = [1, 2, 3, 4, 5].map((id) => ({ id, symbol: "infantry" as const }));
    render(
      <ActionPanel game={fixtureGame({ phase: "reinforce", reinforcements: 4, my_cards: cards })} map={fixtureMap} me="p1" mode="deploy" selected="a2" busy={false} act={mockAct()} />,
    );
    expect(screen.getByText(/must trade|trade a set/i)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "All 4" })).not.toBeInTheDocument();
  });

  it("offers end-of-turn actions in the attack phase and waits otherwise", async () => {
    const act = mockAct();
    const { unmount } = render(<ActionPanel game={fixtureGame()} map={fixtureMap} me="p1" mode="attack" selected={null} busy={false} act={act} />);
    await userEvent.click(screen.getByRole("button", { name: "Fortify →" }));
    expect(act).toHaveBeenCalledWith({ type: "end_attack" });
    unmount();
    render(<ActionPanel game={fixtureGame()} map={fixtureMap} me="p2" mode="waiting" selected={null} busy={false} act={act} />);
    expect(screen.getByText(/Waiting for Alice/)).toBeInTheDocument();
  });
});
