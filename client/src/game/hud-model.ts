import type { Screen } from "./context";
import type { PackUnitDef } from "./pack";

// HUD of the city window (T-040). The original has no side menus and no queue panel: the buttons open
// modals, or leave the city for the kingdom map.
export type HudModal = "research" | "mail" | "missions" | "queues" | "rankings" | "market";
export type HudAction = { kind: "screen"; screen: Screen } | { kind: "modal"; modal: HudModal };
export type HudButtonId = "shop" | "science" | "map" | "mail" | "missions";

export interface HudButton { id: HudButtonId; action: HudAction; icon: string }

export const HUD_BUTTONS: HudButton[] = [
  { id: "shop", action: { kind: "modal", modal: "market" }, icon: "bag" },
  { id: "science", action: { kind: "modal", modal: "research" }, icon: "book" },
  { id: "map", action: { kind: "screen", screen: "map" }, icon: "map" },
  { id: "mail", action: { kind: "modal", modal: "mail" }, icon: "mail" },
  { id: "missions", action: { kind: "modal", modal: "missions" }, icon: "eye" },
];

/** A button that leaves the city is shown only when the pack enables that screen. A modal button is always shown:
 * the research screen is not in the screen list of mylands, but the science button must still open it. */
export function hudButtonVisible(b: HudButton, enabled: Screen[]): boolean {
  return b.action.kind === "modal" || enabled.includes(b.action.screen);
}

/** The original shows the hero card and eight unit cards. */
export const ARMY_SLOTS = 8;

/** The army row: up to ARMY_SLOTS units, the ones with the most troops first. No empty placeholders. */
export function armySlots<T extends { id: string }>(units: T[], count: (id: string) => number): T[] {
  return units.map((u, i) => ({ u, i, n: count(u.id) })).sort((a, b) => b.n - a.n || a.i - b.i).slice(0, ARMY_SLOTS).map((x) => x.u);
}

export type CategoryNote = "healer" | "miner" | "mage" | "scavenger";
/** What a unit category beats and what beats it, in the words of the customer (HUD_CITY_CUSTOMER HC-20..HC-27). */
export function categoryMatchups(category: string): { strong: string[]; weak: string[]; note?: CategoryNote } {
  const rules: Record<string, { strong: string[]; weak: string[]; note?: CategoryNote }> = {
    melee: { strong: ["range"], weak: ["cavalry"] },
    cavalry: { strong: ["melee"], weak: ["flyer"] },
    flyer: { strong: ["cavalry"], weak: ["range"] },
    range: { strong: ["flyer"], weak: ["melee"] },
    healer: { strong: [], weak: [], note: "healer" },
    miner: { strong: [], weak: [], note: "miner" },
    mage: { strong: [], weak: [], note: "mage" },
    scavenger: { strong: [], weak: [], note: "scavenger" },
  };
  return rules[category] ?? { strong: [], weak: [] };
}

export interface MyLandsHudUnit {
  id: string;
  category: string;
  name: string;
  attackMin?: number;
  attackMax?: number;
  defense: 0;
  hp?: number;
  upkeep?: number;
}

/** Read-only level-one roster for the My Lands HUD. It does not make UnitDefs trainable. */
export function myLandsHudRoster(defs: PackUnitDef[], race: string): MyLandsHudUnit[] {
  return defs.filter((def) => def.level === 1 && !!def.names?.[race]).map((def) => ({
    id: def.id,
    category: def.category,
    name: def.names![race].ru ?? def.names![race].en ?? def.id,
    attackMin: typeof def.params.attackMin === "number" ? def.params.attackMin : undefined,
    attackMax: typeof def.params.attackMax === "number" ? def.params.attackMax : undefined,
    defense: 0,
    hp: typeof def.params.health === "number" ? def.params.health : undefined,
    upkeep: typeof def.params.upkeep === "number" ? def.params.upkeep : undefined,
  }));
}

export function activeJobs(queues: { build: unknown[]; research: unknown[]; train: unknown[] }): number {
  return queues.build.length + queues.research.length + queues.train.length;
}

/** Glyphs of the base resources when the pack gives no icon (the glyph set has no art for premium or crystals). */
const RESOURCE_GLYPH: Record<string, string> = { gold: "coin", wood: "log", stone: "stone", grain: "wheat", food: "wheat", iron: "ingot" };
export function resourceGlyph(id: string, packIcon: string): string {
  return packIcon || RESOURCE_GLYPH[id] || "star";
}

export interface MatchupUnit { id: string; class: string; bonuses?: { vsClass: string; pct: number }[] }

/** Classes a unit beats (its own bonuses) and classes that beat it (the bonuses of other units against its class). */
export function unitMatchups(units: MatchupUnit[], unit: MatchupUnit): { strongVs: string[]; weakVs: string[] } {
  const strongVs = [...new Set((unit.bonuses ?? []).filter((b) => b.pct > 0).map((b) => b.vsClass))];
  const weakVs = [...new Set(units.filter((u) => u.id !== unit.id && (u.bonuses ?? []).some((b) => b.pct > 0 && b.vsClass === unit.class)).map((u) => u.class))];
  return { strongVs, weakVs };
}

/** The top bar lists the base resources only. Population pools (people_*) and premium or crystal resources have their own places. */
export function hudResources<T extends { id: string; kind: string }>(resources: T[]): T[] {
  return resources.filter((r) => r.kind !== "premium" && r.kind !== "crystal" && !r.id.startsWith("people_"));
}

/** The three counters of the top bar: all inhabitants, the idle ones and the employed ones (GAME_RULES §3). */
export function populationStats(population: number, rates: { housing: number; workersNeeded: number; idle: number }) {
  const idle = Math.min(Math.max(0, rates.idle), population);
  const employed = population - idle;
  return { total: population, idle, employed, housing: rates.housing, freeJobs: Math.max(0, rates.workersNeeded - employed) };
}
