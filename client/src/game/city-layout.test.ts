import { describe, expect, it } from "vitest";
import { insidePolygon, cellKey, cellOffset, DEFAULT_LAYOUT, layoutFor, placeOf } from "./city-layout";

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
