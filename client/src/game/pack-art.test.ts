import { describe, expect, it } from "vitest";
import { PackIndex, type Pack } from "./pack";

// Race art (ML-U02): sprites by race, tier by level, a construction stage; the generic art is the fallback.
const pack = {
  id: "demo", version: "1", meta: { title: { en: "Demo" }, description: { en: "x" } }, locales: ["en"], defaultLocale: "en",
  params: {}, ui: { screens: [] }, resources: [], races: [{ id: "knights", name: { en: "K" }, modifiers: [] }],
  buildings: [{ id: "city_hall", name: { en: "Hall" }, category: "core", maxLevel: 5, effects: [] }, { id: "houses", name: { en: "Houses" }, category: "economy", maxLevel: 9, effects: [] }],
  units: [{ id: "scavenger_1", name: { en: "Scav" } }], terrains: [], techs: [], neutrals: [], quests: [],
  heroes: { classes: [], skills: [], items: [], slots: [], maxLevel: 0 },
  theme: {
    palette: {}, art: { houses: "buildings/generic_houses.webp" },
    raceArt: {
      knights: {
        city_hall: { t1: "buildings/knight/City_hall_t1.webp", t2: "buildings/knight/City_hall_t2.webp", build: "buildings/knight/City_hall_build.webp" },
        houses: { t1: "buildings/knight/Houses_t1.webp" },
        scavenger_1: { default: "units/knight/scavenger_1.webp" },
      },
    },
  },
} as unknown as Pack;

const url = (rel: string) => `/packs/demo/assets/${rel}`;

describe("PackIndex race art", () => {
  it("uses the current MyLands city artwork with an older world pack snapshot", () => {
    const stale = { ...pack, id: "mylands", theme: { palette: {}, art: {} }, ui: { screens: [] } } as Pack;
    const idx = new PackIndex(stale, "en");
    idx.race = "elves";
    expect(idx.art("city_background_mountains")).toBe("/packs/mylands/assets/terrain/city-backgrounds/mountains.webp");
    expect(idx.pack.ui.cityGateArt?.elves.wall).toBe("terrain/wall_elf.webp");
    expect(idx.pack.params).toBe(stale.params);
    expect(idx.pack.buildings).toBe(stale.buildings);
    expect(stale.ui.cityGateArt).toBeUndefined();
  });
  it("falls back to the generic art when the race has none", () => {
    const idx = new PackIndex(pack, "en");
    expect(idx.art("houses")).toBe(url("buildings/generic_houses.webp"));
    expect(idx.art("city_hall")).toBe("");
  });
  it("prefers the art of the race of the player", () => {
    const idx = new PackIndex(pack, "en");
    idx.race = "knights";
    expect(idx.art("city_hall")).toBe(url("buildings/knight/City_hall_t1.webp"));
    expect(idx.art("houses")).toBe(url("buildings/knight/Houses_t1.webp"));
    expect(idx.art("scavenger_1")).toBe(url("units/knight/scavenger_1.webp"));
  });
  it("picks the tier by level and falls back to the highest tier that exists", () => {
    const idx = new PackIndex(pack, "en");
    idx.race = "knights";
    expect(idx.art("city_hall", 1)).toBe(url("buildings/knight/City_hall_t1.webp"));
    expect(idx.art("city_hall", 4)).toBe(url("buildings/knight/City_hall_t2.webp"));
    expect(idx.art("city_hall", 9)).toBe(url("buildings/knight/City_hall_t2.webp")); // t3 missing: the highest existing tier
    expect(idx.art("houses", 9)).toBe(url("buildings/knight/Houses_t1.webp"));
  });
  it("gives the construction stage only when it exists", () => {
    const idx = new PackIndex(pack, "en");
    idx.race = "knights";
    expect(idx.buildArt("city_hall")).toBe(url("buildings/knight/City_hall_build.webp"));
    expect(idx.buildArt("houses")).toBe("");
  });
  it("ignores race art for a race without any", () => {
    const idx = new PackIndex(pack, "en");
    idx.race = "demons";
    expect(idx.art("houses")).toBe(url("buildings/generic_houses.webp"));
  });
});
