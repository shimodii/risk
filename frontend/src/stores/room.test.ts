import { useRoom } from "./room";
import { fixtureGame, fixtureRoom } from "../test/fixtures";
import type { LogEntry } from "../types";

const entry = (seq: number): LogEntry => ({ seq, type: "combat", message: `event ${seq}`, created_at: "2026-01-01T00:00:00Z" });

function reset() {
  useRoom.setState({ me: null, room: null, game: null, version: 0, log: [], combat: null, selected: null, target: null, spectator: false });
}

describe("room store real-time updates", () => {
  beforeEach(reset);

  it("applies the welcome snapshot", () => {
    useRoom.getState().applyMessage({
      v: 1,
      type: "welcome",
      payload: { you: { id: "p1", name: "Alice" }, spectator: false, room: fixtureRoom(), game: { game: fixtureGame(), version: 4 }, log: [entry(1), entry(2)] },
    });
    const s = useRoom.getState();
    expect(s.me?.id).toBe("p1");
    expect(s.game?.turn).toBe(3);
    expect(s.version).toBe(4);
    expect(s.log).toHaveLength(2);
  });

  it("replaces game state, ignores stale versions and clears selection on turn change", () => {
    const { applyMessage } = useRoom.getState();
    applyMessage({ v: 1, type: "game_state", payload: { game: fixtureGame(), version: 5 } });
    useRoom.setState({ me: { id: "p1", name: "Alice" }, selected: "a2" });

    applyMessage({ v: 1, type: "game_state", payload: { game: fixtureGame({ turn: 1 }), version: 3 } });
    expect(useRoom.getState().game?.turn).toBe(3);

    applyMessage({
      v: 1,
      type: "game_state",
      payload: { game: fixtureGame({ territories: { ...fixtureGame().territories, a2: { owner: "p1", armies: 9 } } }), version: 6 },
    });
    expect(useRoom.getState().game?.territories.a2?.armies).toBe(9);
    expect(useRoom.getState().selected).toBe("a2");

    applyMessage({ v: 1, type: "game_state", payload: { game: fixtureGame({ current_player_id: "p2", phase: "reinforce" }), version: 7 } });
    expect(useRoom.getState().selected).toBeNull();
  });

  it("appends log entries without duplicates", () => {
    const { applyMessage } = useRoom.getState();
    applyMessage({ v: 1, type: "log", payload: { entries: [entry(1), entry(2)] } });
    applyMessage({ v: 1, type: "log", payload: { entries: [entry(2), entry(3)] } });
    expect(useRoom.getState().log.map((e) => e.seq)).toEqual([1, 2, 3]);
  });

  it("tracks combat results and spectator status from room updates", () => {
    const { applyMessage } = useRoom.getState();
    useRoom.setState({ me: { id: "p9", name: "Watcher" } });
    applyMessage({ v: 1, type: "room_state", payload: fixtureRoom() });
    expect(useRoom.getState().spectator).toBe(true);
    applyMessage({
      v: 1,
      type: "combat_result",
      payload: {
        id: 7,
        from: "a2",
        to: "b1",
        attacker: "p1",
        defender: "p2",
        attacker_dice: [6, 3],
        defender_dice: [2],
        attacker_losses: 0,
        defender_losses: 1,
        rounds: 1,
        conquered: false,
      },
    });
    expect(useRoom.getState().combat?.id).toBe(7);
  });

  it("clears the game when the room returns to the lobby", () => {
    const { applyMessage } = useRoom.getState();
    applyMessage({ v: 1, type: "game_state", payload: { game: fixtureGame(), version: 2 } });
    applyMessage({ v: 1, type: "game_state", payload: null });
    expect(useRoom.getState().game).toBeNull();
  });
});
