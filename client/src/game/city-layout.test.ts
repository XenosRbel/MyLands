import { describe, expect, it } from "vitest";
import { depositOffset, DEFAULT_SPRITE_OFFSET, DOM_BOTTOM_OFFSET, MEASURED_OFFSETS, insidePolygon, spriteOffset, cellKey, cellOffset, DEFAULT_LAYOUT, layoutFor, placeOf } from "./city-layout";

describe("city layout", () => {
  it("falls back to the default for an unknown terrain", () => {
    expect(layoutFor("forest", {})).toBe(DEFAULT_LAYOUT);
    expect(layoutFor(undefined)).toBe(DEFAULT_LAYOUT);
  });
  it("merges a made layout over the default", () => {
    const l = layoutFor("forest", { forest: { city: { x: 40, y: 45, scale: 1.2 }, villages: [] } });
    expect(l.city.x).toBe(40);
    expect(l.villages).toHaveLength(4);
  });
  it("finds places and cell offsets", () => {
    const l = { ...DEFAULT_LAYOUT, cells: { [cellKey("city", 3)]: [0.5, -1] as [number, number] } };
    expect(placeOf(l, 1).x).toBe(76.2);
    expect(cellOffset(l, "city", 3)).toEqual([0.5, -1]);
    expect(cellOffset(l, 1, 0)).toEqual([0, 0]);
    expect(cellKey(2, 7)).toBe("v2:7");
  });
  it("tests a point against a zone polygon", () => {
    const square: [number, number][] = [[0, 0], [10, 0], [10, 10], [0, 10]];
    expect(insidePolygon(5, 5, square)).toBe(true);
    expect(insidePolygon(11, 5, square)).toBe(false);
  });
});

describe("sprite offsets", () => {
  it("defaults to the cell middle and reads the table", () => {
    expect(spriteOffset("market", {})).toEqual(DEFAULT_SPRITE_OFFSET);
    expect(DEFAULT_SPRITE_OFFSET).toEqual([0, 0]);
    expect(spriteOffset("market", { market: [0.1, -0.2] })).toEqual([0.1, -0.2]);
  });
  it("uses the mean of the measured offsets, close to every single measure", () => {
    expect(DOM_BOTTOM_OFFSET).toEqual([0.19, 0.39]);
    for (const [x, y] of Object.values(MEASURED_OFFSETS)) {
      expect(Math.abs(x - DOM_BOTTOM_OFFSET[0])).toBeLessThan(0.11);
      expect(Math.abs(y - DOM_BOTTOM_OFFSET[1])).toBeLessThan(0.06);
    }
  });
  it("centres resource sprites unless a kind or all of them are moved", () => {
    expect(depositOffset("gold", {})).toEqual([0, 0]);
    expect(depositOffset("gold", { deposit: [0.1, 0.1] })).toEqual([0.1, 0.1]);
    expect(depositOffset("gold", { deposit: [0.1, 0.1], "deposit:gold": [0.3, -0.2] })).toEqual([0.3, -0.2]);
    expect(depositOffset("iron", { "deposit:gold": [0.3, -0.2] })).toEqual([0, 0]);
  });
});
