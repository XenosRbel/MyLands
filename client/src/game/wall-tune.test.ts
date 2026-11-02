import { describe, expect, it } from "vitest";
import { BASE_GATE, BASE_WALL, tuneFor, wallPlacement } from "./wall-tune";

const edge = { start: { x: 0, y: 0 }, end: { x: 2, y: 0.4 }, midpoint: { x: 1, y: 0.2 } };

describe("wall tune", () => {
  it("falls back to the base and merges overrides per side", () => {
    expect(tuneFor(2, false, { wall: {}, sides: {}, gate: {} })).toEqual(BASE_WALL);
    expect(tuneFor(2, false, { wall: { width: 1.3 }, sides: { 2: { dy: 0.1 } }, gate: {} })).toMatchObject({ width: 1.3, dy: 0.1 });
    expect(tuneFor(3, false, { wall: { width: 1.3 }, sides: { 2: { dy: 0.1 } }, gate: {} }).dy).toBe(0);
    expect(tuneFor(2, true, { wall: {}, sides: {}, gate: {} })).toEqual(BASE_GATE);
  });
  it("places a piece on the side and adds the user skew", () => {
    const a = wallPlacement(edge, BASE_WALL);
    const b = wallPlacement(edge, { ...BASE_WALL, skew: 5, dx: 0.5 });
    expect(a.width).toBeCloseTo(2 * 1.12);
    expect(b.skewDeg - a.skewDeg).toBeCloseTo(5);
    expect(b.x - a.x).toBeCloseTo(0.5);
  });
});
