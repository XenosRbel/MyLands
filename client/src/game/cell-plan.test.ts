import { describe, expect, it } from "vitest";
import { cellArtKeys, cellSlots, fitsCell, type CellInfo } from "./cell-plan";

const cell = (kind: CellInfo["kind"], deposit = "", building = "", reserved = ""): CellInfo => ({ index: 0, kind, deposit, building, reserved });
const deposits = { mine_stone: "stone", windmill: "grain" };

describe("cellSlots", () => {
  it("gives every cell its own spot, for 22 and 51 cells", () => {
    for (const n of [22, 43, 51]) {
      const slots = cellSlots(n);
      expect(slots).toHaveLength(n);
      expect(new Set(slots.map((s) => `${s.x},${s.y}`)).size).toBe(n);
    }
  });
  it("is deterministic and keeps the first cells when the plan grows", () => {
    expect(cellSlots(51).slice(0, 22)).toEqual(cellSlots(22));
  });
  it("leaves the centre for the citadel", () => {
    expect(cellSlots(22).some((s) => s.x === 0 && s.y === 0)).toBe(false);
  });
});

describe("cellArtKeys", () => {
  it("namespaces biome art and selects a resource surface without hard-coded resource IDs", () => {
    expect(cellArtKeys("mountains", cell("deposit", "stone"))).toEqual({
      terrain: "cell_terrain_mountains",
      surface: "cell_deposit_stone",
    });
  });

  it("maps village cells with an empty deposit to the plain surface", () => {
    expect(cellArtKeys("underground", { deposit: "" })).toEqual({
      terrain: "cell_terrain_underground",
      surface: "cell_plain",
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
