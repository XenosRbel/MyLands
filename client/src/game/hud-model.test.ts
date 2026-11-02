import { describe, expect, it } from "vitest";
import { categoryMatchups, hudResources, myLandsHudRoster, unitMatchups, resourceGlyph, activeJobs, armySlots, ARMY_SLOTS, HUD_BUTTONS, hudButtonVisible, populationStats } from "./hud-model";
import type { PackUnitDef } from "./pack";

describe("HUD model", () => {
  it("opens modals for science, mail and missions and leaves the city only for the map and the shop", () => {
    const kind = (id: string) => HUD_BUTTONS.find((b) => b.id === id)!.action;
    expect(kind("science")).toEqual({ kind: "modal", modal: "research" });
    expect(kind("mail")).toEqual({ kind: "modal", modal: "mail" });
    expect(kind("missions")).toEqual({ kind: "modal", modal: "missions" });
    expect(kind("map")).toEqual({ kind: "screen", screen: "map" });
  });

  it("hides a leaving button whose screen the pack does not enable, and keeps every modal button", () => {
    const find = (id: string) => HUD_BUTTONS.find((b) => b.id === id)!;
    expect(hudButtonVisible(find("map"), ["city"])).toBe(false);
    expect(hudButtonVisible(find("map"), ["city", "map"])).toBe(true);
    expect(hudButtonVisible(find("science"), ["city"])).toBe(true);
  });

  it("gives at most eight army cards, the strongest first, and no empty placeholders", () => {
    const units = ["a", "b", "c"].map((id) => ({ id }));
    const n: Record<string, number> = { a: 0, b: 5, c: 5 };
    const row = armySlots(units, (id) => n[id]);
    expect(row.map((x) => x.id)).toEqual(["b", "c", "a"]); // ties keep the pack order
    const many = Array.from({ length: 20 }, (_, i) => ({ id: "u" + i }));
    expect(armySlots(many, () => 1)).toHaveLength(ARMY_SLOTS);
    expect(ARMY_SLOTS).toBe(8);
  });

  it("knows what each unit category beats and what beats it (customer HC-21..HC-27)", () => {
    expect(categoryMatchups("melee")).toEqual({ strong: ["range"], weak: ["cavalry"] });
    expect(categoryMatchups("cavalry")).toEqual({ strong: ["melee"], weak: ["flyer"] });
    expect(categoryMatchups("flyer")).toEqual({ strong: ["cavalry"], weak: ["range"] });
    expect(categoryMatchups("range")).toEqual({ strong: ["flyer"], weak: ["melee"] });
    expect(categoryMatchups("healer").note).toBe("healer");
    expect(categoryMatchups("miner").note).toBe("miner");
    expect(categoryMatchups("mage").note).toBe("mage");
    expect(categoryMatchups("scavenger").note).toBe("scavenger");
    expect(categoryMatchups("unknown")).toEqual({ strong: [], weak: [] });
  });

  it("builds a race-specific HUD roster from player unit definitions only", () => {
    const defs: PackUnitDef[] = [
      { id: "melee_1", category: "melee", level: 1, params: { attackMin: 2, attackMax: 3, health: 10, upkeep: 0.2 }, names: { knights: { ru: "Крестьянин" }, elves: { ru: "Стражник" } } },
      { id: "melee_2", category: "melee", level: 2, params: { attackMin: 4, attackMax: 6, health: 15 }, names: { knights: { ru: "Пикинёр" } } },
      { id: "melee_monster_1", category: "melee", level: 1, params: { attackMin: 1, attackMax: 1 }, names: { monsters: { ru: "Монстр" } } },
    ];
    expect(myLandsHudRoster(defs, "knights")).toEqual([
      { id: "melee_1", category: "melee", name: "Крестьянин", attackMin: 2, attackMax: 3, defense: 0, hp: 10, upkeep: 0.2 },
    ]);
    expect(myLandsHudRoster(defs, "elves").map((unit) => unit.name)).toEqual(["Стражник"]);
  });

  it("counts the jobs of all queues", () => {
    expect(activeJobs({ build: [1], research: [], train: [1, 2] })).toBe(3);
  });

  it("picks a glyph for a base resource and keeps the icon of the pack", () => {
    expect(resourceGlyph("gold", "")).toBe("coin");
    expect(resourceGlyph("gold", "resources/gold.webp")).toBe("resources/gold.webp");
    expect(resourceGlyph("mana", "")).toBe("star");
  });

  it("derives what a unit beats and what beats it from the pack bonuses", () => {
    const units = [
      { id: "rider", class: "cavalry", bonuses: [{ vsClass: "infantry", pct: 50 }] },
      { id: "spear", class: "infantry", bonuses: [{ vsClass: "ranged", pct: 50 }] },
      { id: "bow", class: "ranged", bonuses: [{ vsClass: "flying", pct: 0 }] },
    ];
    expect(unitMatchups(units, units[0])).toEqual({ strongVs: ["infantry"], weakVs: [] });
    expect(unitMatchups(units, units[1])).toEqual({ strongVs: ["ranged"], weakVs: ["cavalry"] });
    expect(unitMatchups(units, units[2])).toEqual({ strongVs: [], weakVs: ["infantry"] }); // a zero bonus is no strength
  });

  it("keeps the base resources in the top bar", () => {
    const list = [
      { id: "gold", kind: "basic" }, { id: "people_free", kind: "basic" }, { id: "pearl", kind: "premium" }, { id: "gem", kind: "crystal" }, { id: "wood", kind: "basic" },
    ];
    expect(hudResources(list).map((r) => r.id)).toEqual(["gold", "wood"]);
  });
});

describe("populationStats", () => {
  it("splits the inhabitants and counts the free jobs", () => {
    expect(populationStats(609, { housing: 700, workersNeeded: 114, idle: 495 })).toEqual({ total: 609, idle: 495, employed: 114, housing: 700, freeJobs: 0 });
    expect(populationStats(10, { housing: 20, workersNeeded: 30, idle: 0 }).freeJobs).toBe(20);
    expect(populationStats(10, { housing: 20, workersNeeded: 0, idle: 99 }).idle).toBe(10);
  });
});
