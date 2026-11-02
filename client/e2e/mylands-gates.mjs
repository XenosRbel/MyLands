// My Lands gate E2E: validates original raster wall art and server-authoritative gate transitions.
// Usage: node e2e/mylands-gates.mjs http://127.0.0.1:8080 <screenshotDir>
import { createRequire } from "node:module";
const require = createRequire(import.meta.url);
const { chromium } = require("playwright");

const base = process.argv[2] ?? "http://127.0.0.1:8080";
const out = process.argv[3] ?? ".";
const fail = (message) => { console.error("[mylands-gates] FAIL:", message); process.exit(1); };

const browser = await chromium.launch();
const context = await browser.newContext({ viewport: { width: 1360, height: 860 } });
const page = await context.newPage();
const errors = [];
page.on("pageerror", (error) => errors.push(String(error)));
page.on("console", (message) => message.type() === "error" && errors.push(message.text()));

await page.goto(base);
await page.getByRole("button", { name: "Play as guest" }).click();
await page.getByText("My Lands Demo").waitFor();
await page.locator("li", { hasText: "My Lands Demo" }).getByRole("button").click();
await page.getByLabel("Ruler name").fill("Gate " + String(Date.now()).slice(-6));
await page.locator("label.race").filter({ has: page.locator('input[value="knights"]') }).click();
await page.getByRole("button", { name: "Join" }).click();
await page.locator(".city-defense[data-state='closed']").waitFor();

// T-039: both the town and village boards use the same painted, pack-driven cell layers.
const cellBoard = page.locator(".city-plan");
await cellBoard.waitFor();
const boardTabs = cellBoard.locator(".city-plan-boards button");
if (await boardTabs.count() < 5) fail("city board and all four village boards must be available");
const cityCells = cellBoard.locator(".plan-cell");
await page.waitForFunction(() => [...document.querySelectorAll(".cell-paint img, .plan-cell-resource")].every((image) =>
  image.complete && image.naturalWidth > 0));
if (await cityCells.count() < 22) fail("city board is missing server-provided cells");
const resourceCells = cellBoard.locator(".plan-cell.deposit");
for (const resourceCell of await resourceCells.all()) {
  const occupied = await resourceCell.evaluate((cell) => cell.classList.contains("built") || cell.classList.contains("reserved"));
  if (occupied) continue;
  const index = await resourceCell.getAttribute("data-cell");
  if (await resourceCell.locator(".cell-terrain").count() !== 1 ||
      await cellBoard.locator(`.plan-cell-resource[data-cell="${index}"]`).count() !== 1)
    fail("a resource cell is missing its terrain or resource sprite");
}
const cityBackdrop = await page.locator(".city-scene").evaluate((scene) => getComputedStyle(scene).backgroundImage);
if (!cityBackdrop.includes("/terrain/city-backgrounds/")) fail("city must use its full-scene terrain plate");
await page.screenshot({ path: `${out}/mylands-city-cells.png` });
await boardTabs.nth(1).click();
await cellBoard.locator(".plan-cell").first().click();
await page.getByRole("dialog").waitFor();
await page.screenshot({ path: `${out}/mylands-village-cells.png` });
await page.keyboard.press("Escape");
await boardTabs.first().click();
await page.locator(".plan-cell.free").first().click();
await page.getByRole("dialog").waitFor();
await page.keyboard.press("Escape");
await page.setViewportSize({ width: 390, height: 844 });
if (await page.evaluate(() => document.documentElement.scrollWidth - innerWidth) > 2)
  fail("painted city and village boards overflow horizontally on mobile");
await page.screenshot({ path: `${out}/mylands-mobile-city-cells.png` });
await page.setViewportSize({ width: 1360, height: 860 });

const hudQueuePanels = page.locator(".global-game-rail .game-queue-panel");
if (await hudQueuePanels.count() !== 3) fail("HUD must expose build, research, and training queues.");
const dockFrame = await page.locator(".game-dock").evaluate((dock) => ({
  borderImage: getComputedStyle(dock).borderImageSource,
  globe: dock.querySelector(".game-dock-globe img")?.getAttribute("src"),
}));
if (!dockFrame.borderImage.includes("/ui/hud/bottom-dock-frame.webp") || dockFrame.globe !== "/ui/world-globe.webp")
  fail("Bottom HUD must use the original raster dock frame and globe art.");
const premium = page.locator('.resbar-item[data-resource-kind="premium"]');
if (await premium.count() !== 1 || !(await premium.getAttribute("aria-label"))?.includes("Янтарь") ||
    !((await premium.locator("img").getAttribute("src")) ?? "").endsWith("/resources/amber.webp"))
  fail("My Lands HUD must show Янтарь with its original raster icon.");

const wall = page.locator(".city-plan-perimeter:not(.gate)");
const gate = page.locator(".city-plan-perimeter.gate");
if (await wall.count() < 18) fail("city wall must follow the exposed hex edges");
if (await gate.count() !== 1) fail("the city perimeter must replace exactly one wall edge with a gate");
if (await gate.getAttribute("data-edge-side") !== "1") fail("the gate must stay on its fixed axial face");
const uprightWalls = await wall.evaluateAll((images) => images.every((image) => {
  const matrix = new DOMMatrix(getComputedStyle(image).transform);
  return Math.abs(matrix.a - 1) < .001 && Math.abs(matrix.c) < .001 && Math.abs(matrix.d - 1) < .001;
}));
if (!uprightWalls) fail("wall towers must stay upright along every perimeter edge");
const closedArt = await gate.getAttribute("src");
if (!closedArt?.endsWith("gate_knight_closed.webp")) fail(`closed gate art is wrong: ${closedArt}`);
await page.waitForFunction(() => [...document.querySelectorAll(".city-plan-perimeter")].every((image) =>
  image.complete && image.naturalWidth > 0));
await page.screenshot({ path: `${out}/mylands-gate-closed.png` });

await page.locator(".city-gate-control").getByRole("button").click();
await page.locator(".city-defense[data-state='opening']").waitFor();
await page.locator(".city-gate-control").getByRole("button").waitFor({ state: "detached" });
await page.screenshot({ path: `${out}/mylands-gate-opening.png` });
await page.locator(".city-defense[data-state='open']").waitFor({ timeout: 20000 });
const openArt = await gate.getAttribute("src");
if (!openArt?.endsWith("gate_knight_open.webp")) fail(`open gate art is wrong: ${openArt}`);
await page.screenshot({ path: `${out}/mylands-gate-open.png` });

await page.locator(".city-gate-control").getByRole("button").click();
await page.locator(".city-defense[data-state='closing']").waitFor();
await page.locator(".city-gate-control").locator(".timer").waitFor();
await page.screenshot({ path: `${out}/mylands-gate-closing.png` });

await page.setViewportSize({ width: 390, height: 844 });
const toggle = page.locator(".global-game-rail-toggle");
await toggle.waitFor();
await toggle.click();
if (!await page.locator(".global-game-rail-body").isVisible()) fail("mobile queue drawer did not open");
if (await page.evaluate(() => document.documentElement.scrollWidth - innerWidth) > 2)
  fail("mobile city and queue drawer overflow horizontally");
await page.screenshot({ path: `${out}/mylands-mobile-gate-and-queues.png` });

if (errors.length) fail(`browser errors: ${errors.join(" | ")}`);
await browser.close();
console.log("[mylands-gates] PASS: closed/open art, server transitions, and mobile queue drawer");
