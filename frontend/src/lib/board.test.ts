import { attackTargets, buildAdjacency, continentOwners, formatDuration, fortifyTargets, maxAttackDice } from "./board";
import { fixtureGame, fixtureMap } from "../test/fixtures";
import { interactionMode } from "../hooks/useGameInteraction";
import { isValidSet } from "../components/game/ActionPanel";

const adj = buildAdjacency(fixtureMap);

describe("board helpers", () => {
  it("lists adjacent enemy territories as attack targets", () => {
    expect(attackTargets(fixtureGame(), adj, "a2", "p1")).toEqual(["b1"]);
  });

  it("offers no targets from a territory with one army or owned by someone else", () => {
    expect(attackTargets(fixtureGame(), adj, "a1", "p1")).toEqual([]);
    expect(attackTargets(fixtureGame(), adj, "b1", "p1")).toEqual([]);
  });

  it("finds fortification destinations through friendly chains only", () => {
    expect(fortifyTargets(fixtureGame(), adj, "a2", "p1").sort()).toEqual(["a1", "c1"]);
    expect(fortifyTargets(fixtureGame(), adj, "c1", "p1").sort()).toEqual(["a1", "a2"]);
    const cut = fixtureGame({ territories: { ...fixtureGame().territories, a2: { owner: "p2", armies: 2 } } });
    expect(fortifyTargets(cut, adj, "c1", "p1")).toEqual([]);
  });

  it("caps attack dice at three and leaves one army behind", () => {
    expect(maxAttackDice(1)).toBe(0);
    expect(maxAttackDice(2)).toBe(1);
    expect(maxAttackDice(4)).toBe(3);
    expect(maxAttackDice(20)).toBe(3);
  });

  it("detects continent ownership", () => {
    const owners = continentOwners(fixtureGame(), fixtureMap);
    expect(owners.get("north")).toBe("p1");
    expect(owners.get("south")).toBe("p2");
    expect(owners.get("isle")).toBe("p1");
  });

  it("formats durations", () => {
    expect(formatDuration(42_000)).toBe("42s");
    expect(formatDuration(125_000)).toBe("2m 5s");
    expect(formatDuration(3_725_000)).toBe("1h 2m");
  });
});

describe("interaction modes", () => {
  it("maps phases to what the local player can do", () => {
    expect(interactionMode(fixtureGame(), "p1", false)).toBe("attack");
    expect(interactionMode(fixtureGame(), "p2", false)).toBe("waiting");
    expect(interactionMode(fixtureGame(), "p1", true)).toBe("spectate");
    expect(interactionMode(fixtureGame({ phase: "reinforce", reinforcements: 3 }), "p1", false)).toBe("deploy");
    expect(interactionMode(fixtureGame({ phase: "setup" }), "p1", false)).toBe("deploy");
    expect(interactionMode(fixtureGame({ reinforcements: 4 }), "p1", false)).toBe("deploy");
    expect(interactionMode(fixtureGame({ pending_move: { from: "a2", to: "b1", min: 3, max: 4 } }), "p1", false)).toBe("move");
    expect(interactionMode(fixtureGame({ phase: "fortify" }), "p1", false)).toBe("fortify");
    expect(interactionMode(fixtureGame({ phase: "finished" }), "p1", false)).toBe("finished");
  });
});

describe("card sets", () => {
  it("accepts three of a kind, one of each, and sets with wilds", () => {
    const c = (symbol: "infantry" | "cavalry" | "artillery" | "wild", id: number) => ({ id, symbol });
    expect(isValidSet([c("infantry", 1), c("infantry", 2), c("infantry", 3)])).toBe(true);
    expect(isValidSet([c("infantry", 1), c("cavalry", 2), c("artillery", 3)])).toBe(true);
    expect(isValidSet([c("wild", 1), c("cavalry", 2), c("cavalry", 3)])).toBe(true);
    expect(isValidSet([c("infantry", 1), c("infantry", 2), c("cavalry", 3)])).toBe(false);
    expect(isValidSet([c("infantry", 1), c("infantry", 2)])).toBe(false);
  });
});
