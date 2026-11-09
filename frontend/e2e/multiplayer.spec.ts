import { expect, test, type Page } from "@playwright/test";

// Two independent browser contexts (= two guests with separate cookies) play
// through lobby, setup, reinforcement, an attack and a full turn, and we
// verify that both clients converge on the same authoritative board.

const shots = process.env.E2E_SCREENSHOTS;

async function shot(page: Page, name: string) {
  if (shots) await page.screenshot({ path: `${shots}/${name}.png` });
}

/** Army counts per territory as rendered on the board (from aria labels). */
async function boardSnapshot(page: Page): Promise<string[]> {
  return page.locator("path[data-territory]").evaluateAll((els) => els.map((e) => `${e.getAttribute("data-territory")}=${e.getAttribute("aria-label")}`));
}

async function isMyTurn(page: Page): Promise<boolean> {
  return (await page.getByTestId("turn-info").textContent())?.includes("You") ?? false;
}

async function activePage(a: Page, b: Page): Promise<Page> {
  await expect(async () => {
    expect((await isMyTurn(a)) || (await isMyTurn(b))).toBe(true);
  }).toPass();
  return (await isMyTurn(a)) ? a : b;
}

async function deployAll(page: Page) {
  const panel = page.getByTestId("deploy-panel");
  await expect(panel).toBeVisible();
  await page.locator("path[data-mine]").first().click();
  await panel.getByRole("button", { name: /^All \d+/ }).click();
}

test("two players play a full turn with consistent state", async ({ browser }) => {
  const ctxA = await browser.newContext();
  const ctxB = await browser.newContext();
  const a = await ctxA.newPage();
  const b = await ctxB.newPage();

  // --- Player A creates a room -------------------------------------------
  await a.goto("/");
  await a.getByTestId("name-input").fill("Alice");
  await shot(a, "01-home");
  await a.getByTestId("create-game").click();
  await expect(a).toHaveURL(/\/room\/[A-Z0-9]{6}$/);
  const code = (await a.getByTestId("room-code").textContent())!.trim();

  // --- Player B joins through the invitation link -------------------------
  await b.goto(`/room/${code}`);
  await b.getByTestId("prompt-name").fill("Bob");
  await b.getByRole("button", { name: "Join the war" }).click();
  await expect(b.getByTestId("lobby-player")).toHaveCount(2);
  await expect(a.getByTestId("lobby-player")).toHaveCount(2);

  // Host speeds up initial placement, Bob readies up, host starts.
  await a.getByRole("combobox").nth(2).selectOption("10");
  await b.getByRole("button", { name: "I'm ready" }).click();
  await expect(a.getByTestId("start-hint")).toHaveText("All commanders are ready!");
  await shot(a, "02-lobby");
  await a.getByRole("button", { name: "Start the war" }).click();

  // --- Both see the board ---------------------------------------------------
  await expect(a.locator("path[data-territory]")).toHaveCount(42);
  await expect(b.locator("path[data-territory]")).toHaveCount(42);

  // --- Initial placement until reinforcement begins --------------------------
  for (let i = 0; i < 20; i++) {
    const turn = await a.getByTestId("turn-info").textContent();
    if (!turn?.includes("Initial Placement")) break;
    const p = await activePage(a, b);
    await deployAll(p);
    await expect(async () => {
      expect(await a.getByTestId("turn-info").textContent()).not.toBe(turn);
    }).toPass();
  }
  await expect(a.getByTestId("turn-info")).toContainText("Reinforce");
  await shot(a, "03-reinforce");

  // --- Reinforce ------------------------------------------------------------
  const p = await activePage(a, b);
  const other = p === a ? b : a;
  await deployAll(p);
  await expect(p.getByTestId("turn-info")).toContainText("Attack");

  // --- Attack once ------------------------------------------------------------
  const source = p.locator('path[data-territory][tabindex="0"]').first();
  await source.click();
  const target = p.locator("path[data-highlighted]").first();
  await expect(target).toBeVisible();
  await shot(p, "04-attack-select");
  await target.click({ force: true });
  const dialog = p.getByRole("dialog", { name: "Battle" });
  await expect(dialog).toBeVisible();
  await dialog.getByRole("button", { name: /^Roll/ }).click();
  await expect(dialog.locator("[data-die]").first()).toBeVisible();
  await shot(p, "05-combat");
  // The defender sees the same battle.
  await expect(other.getByTestId("combat-banner")).toBeVisible();
  await shot(other, "06-defender-banner");

  // Close the battle (or finish the conquest move if we won it).
  const moveDialog = p.getByRole("dialog", { name: "Advance into the conquered land" });
  if (await moveDialog.isVisible().catch(() => false)) {
    await moveDialog.getByRole("button", { name: /^Move/ }).click();
  } else {
    await dialog.getByRole("button", { name: /Retreat|Continue/ }).click();
    if (await moveDialog.isVisible().catch(() => false)) await moveDialog.getByRole("button", { name: /^Move/ }).click();
  }

  // --- Complete the turn -------------------------------------------------------
  await p.getByRole("button", { name: "Fortify →" }).click();
  await expect(p.getByTestId("turn-info")).toContainText("Fortify");
  await p.getByRole("button", { name: "End turn" }).click();
  await expect(other.getByTestId("turn-info")).toContainText("You");
  await expect(other.getByTestId("turn-info")).toContainText("Reinforce");
  await shot(other, "07-next-turn");

  // --- Both clients agree on the board ----------------------------------------
  await expect(async () => {
    expect(await boardSnapshot(a)).toEqual(await boardSnapshot(b));
  }).toPass();
  const log = other.getByRole("region", { name: "Game log" });
  await expect(log).toContainText("ended their turn");

  // --- Reconnection: reload the page and get the same game back ---------------
  await other.reload();
  await expect(other.getByTestId("turn-info")).toContainText("Reinforce");
  await expect(async () => {
    expect(await boardSnapshot(other)).toEqual(await boardSnapshot(p));
  }).toPass();

  await ctxA.close();
  await ctxB.close();
});
