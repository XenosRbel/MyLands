import { describe, expect, it } from "vitest";
import { cellArtKeys, cellHexGeometry, cellSlots, cellScreenPosition, cityBackgroundArtKey, fitsCell, GROUND_VIEW, type CellInfo } from "./cell-plan";

const cell = (kind: CellInfo["kind"], deposit = "", building = "", reserved = ""): CellInfo => ({ index: 0, kind, deposit, building, reserved });
const deposits = { mine_stone: "stone", windmill: "grain" };

describe("city background art", () => {
  it("uses a terrain-specific scene plate", () => {
    expect(cityBackgroundArtKey("forest")).toBe("city_background_forest");
    expect(cityBackgroundArtKey("")).toBe("city_background_default");
  });
});

describe("cellSlots", () => {
  it("places every city cell on a stable flat-top axial lattice", () => {
    for (const n of [22, 43, 51]) {
      const slots = cellSlots(n);
      expect(slots).toHaveLength(n);
      expect(new Set(slots.map((s) => `${s.q},${s.r}`)).size).toBe(n);
      expect(slots.every(({ q, r }) => Number.isInteger(q) && Number.isInteger(r))).toBe(true);
    }
  });
  it("is deterministic and keeps the first cells when the plan grows", () => {
    expect(cellSlots(51).slice(0, 22)).toEqual(cellSlots(22));
  });
  it("leaves the centre for the citadel", () => {
    expect(cellSlots(22).some((s) => s.q === 0 && s.r === 0)).toBe(false);
  });

  it("places the innermost ring in six adjacent hexes", () => {
    const slots = cellSlots(6);
    expect(slots).toEqual([
      { q: 1, r: 0 }, { q: 0, r: 1 }, { q: -1, r: 1 },
      { q: -1, r: 0 }, { q: 0, r: -1 }, { q: 1, r: -1 },
    ]);
  });

  it("projects cell centers onto a rotated, foreshortened ground plane", () => {
    const point = cellScreenPosition({ q: 1, r: 0 });
    expect(point.x).toBeCloseTo(Math.sqrt(3) / 2, 9);
    expect(point.y).toBeCloseTo(1.5 * GROUND_VIEW.depth, 9);
  });

  it("returns one matching clip shape and footprint for the projected hex", () => {
    const geometry = cellHexGeometry();
    expect(geometry.width).toBeCloseTo(Math.sqrt(3), 9);
    expect(geometry.height).toBeCloseTo(2 * GROUND_VIEW.depth, 9);
    expect(geometry.clipPath).toMatch(/^polygon\(.+\)$/);
  });
});

describe("cellArtKeys", () => {
  it("namespaces biome art and selects a resource surface without hard-coded resource IDs", () => {
    expect(cellArtKeys("mountains", cell("deposit", "stone"))).toEqual({
      terrain: "cell_terrain_mountains",
      surface: "cell_deposit_stone",
    });
  });

  it.each(["gold", "grain", "iron", "stone"])("maps the %s deposit to its own sprite", (deposit) => {
    expect(cellArtKeys("forest", cell("deposit", deposit)).surface).toBe(`cell_deposit_${deposit}`);
  });

  it("uses the biome base for a plain village cell without an extra overlay", () => {
    expect(cellArtKeys("underground", { deposit: "" })).toEqual({
      terrain: "cell_terrain_underground",
      surface: "",
    });
  });

  it("keeps dead city cells distinct from their biome", () => {
    expect(cellArtKeys("forest", cell("dead"))).toEqual({
      terrain: "cell_terrain_forest",
      surface: "cell_dead",
    });
  });
});

describe("fitsCell (R-CITY-9)", () => {
  it("a deposit building fits only its deposit", () => {
    expect(fitsCell("mine_stone", cell("deposit", "stone"), deposits)).toBe(true);
    expect(fitsCell("mine_stone", cell("deposit", "grain"), deposits)).toBe(false);
    expect(fitsCell("mine_stone", cell("plain"), deposits)).toBe(false);
  });
  it("a plain building fits only a plain cell", () => {
    expect(fitsCell("market", cell("plain"), deposits)).toBe(true);
    expect(fitsCell("market", cell("deposit", "stone"), deposits)).toBe(false);
  });
  it("nothing fits a dead, built or reserved cell", () => {
    expect(fitsCell("market", cell("dead"), deposits)).toBe(false);
    expect(fitsCell("market", cell("plain", "", "lumber"), deposits)).toBe(false);
    expect(fitsCell("market", cell("plain", "", "", "smithy"), deposits)).toBe(false);
  });
});
