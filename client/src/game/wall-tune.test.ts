import { describe, expect, it } from "vitest";
import { BASE_GATE, BASE_WALL, tuneFor, WALL_SPRITE, wallPlacement } from "./wall-tune";

const edge = { start: { x: 0, y: 0 }, end: { x: 2, y: 0.4 }, midpoint: { x: 1, y: 0.2 } };

describe("wall tune", () => {
  it("falls back to the base and merges overrides per side", () => {
    expect(tuneFor(2, false, { wall: {}, sides: {}, gate: {} })).toEqual(BASE_WALL);
    expect(tuneFor(2, false, { wall: { width: 1.3 }, sides: { 2: { dy: 0.1 } }, gate: {} })).toMatchObject({ width: 1.3, dy: 0.1 });
    expect(tuneFor(3, false, { wall: { width: 1.3 }, sides: { 2: { dy: 0.1 } }, gate: {} }).dy).toBe(0);
    expect(tuneFor(2, true, { wall: {}, sides: {}, gate: {} })).toEqual(BASE_GATE);
  });
  it("derives width, skew and height from the geometry", () => {
    const a = wallPlacement(edge, BASE_WALL, { depth: 0.6 });
    expect(a.width).toBeCloseTo(2 / (1 - WALL_SPRITE.towerFrac)); // end towers stand on the corners
    expect(a.skewDeg).toBeCloseTo((Math.atan(0.2) * 180) / Math.PI); // the base lies on the side
    expect(a.height).toBeCloseTo(WALL_SPRITE.heightWorld * 0.8); // sqrt(1 - 0.36)
  });
  it("a flatter camera makes the wall higher and a top-down camera hides it", () => {
    const h = (depth: number) => wallPlacement(edge, BASE_WALL, { depth }).height;
    expect(h(0.3)).toBeGreaterThan(h(0.6));
    expect(h(1)).toBe(0);
  });
  it("adds the user tuning on top", () => {
    const a = wallPlacement(edge, BASE_WALL, { depth: 0.6 });
    const b = wallPlacement(edge, { ...BASE_WALL, skew: 5, dx: 0.5, height: 2 }, { depth: 0.6 });
    expect(b.skewDeg - a.skewDeg).toBeCloseTo(5);
    expect(b.x - a.x).toBeCloseTo(0.5);
    expect(b.height / a.height).toBeCloseTo(2);
  });
  it("makes the gate wider by its larger towers and higher", () => {
    const w = wallPlacement(edge, BASE_WALL, { depth: 0.6 });
    const g = wallPlacement(edge, BASE_GATE, { depth: 0.6, gate: true });
    expect(g.width).toBeGreaterThan(w.width);
    expect(g.height).toBeGreaterThan(w.height);
  });
  it("draws a side that runs along the line of sight end-on", () => {
    const steep = { start: { x: 0, y: 0 }, end: { x: 0, y: 1 }, midpoint: { x: 0, y: 0.5 } };
    const p = wallPlacement(steep, BASE_WALL, { depth: 0.6 });
    expect(p.kind).toBe("side");
    expect(p.width).toBeCloseTo(WALL_SPRITE.thickness);
    expect(p.y).toBeCloseTo(1); // the base stands on the lower corner
    expect(p.height).toBeCloseTo(1 + WALL_SPRITE.heightWorld * 0.8); // from the wall top at the upper corner
    expect(wallPlacement(edge, BASE_WALL, { depth: 0.6 }).kind).toBe("front");
  });
});
