import { describe, expect, it } from "vitest";
import { PackIndex, type Pack } from "./pack";

// A pack such as mylands omits techs, units, heroes, neutrals and quests; the server may send null for them.
const bare = {
  id: "bare", version: "1", meta: { title: { en: "Bare" }, description: { en: "x" } }, locales: ["en"], defaultLocale: "en",
  theme: { palette: {} }, params: {}, ui: { screens: [] },
  resources: [{ id: "gold", name: { en: "Gold" }, kind: "basic", capped: true, tradable: true, lootable: true }],
  races: [{ id: "knights", name: { en: "Knights" }, modifiers: [] }],
  buildings: [{ id: "market", name: { en: "Market" }, category: "economy", maxLevel: 9, effects: [] }],
  terrains: [], techs: null, units: undefined, heroes: { classes: null, skills: null, items: null, slots: null, maxLevel: 0 }, neutrals: null, quests: undefined,
} as unknown as Pack;

describe("PackIndex with a minimal pack", () => {
  it("does not fail without techs, units, heroes, neutrals and quests", () => {
    const idx = new PackIndex(bare, "en");
    expect(idx.name("market")).toBe("Market");
    expect(idx.pack.techs).toEqual([]);
    expect(idx.pack.units).toEqual([]);
    expect(idx.pack.heroes.classes).toEqual([]);
  });
});
