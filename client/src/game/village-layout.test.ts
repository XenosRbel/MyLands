import { describe, expect, it } from "vitest";
import { villageCellPosition } from "./village-layout";

describe("village patch", () => {
  const all = (v: number) => Array.from({ length: 8 }, (_, i) => villageCellPosition(v, i));
  it("has eight distinct cells, no two closer than one row step", () => {
    for (let v = 0; v < 4; v++) {
      const p = all(v);
      for (let i = 0; i < 8; i++) for (let j = i + 1; j < 8; j++) expect(Math.hypot(p[i].x - p[j].x, (p[i].y - p[j].y) * 1.6)).toBeGreaterThan(0.8);
    }
  });
  it("puts cell 1 under the long row at the top and above it at the bottom", () => {
    expect(all(0)[0].y).toBeGreaterThan(all(0)[7].y);
    expect(all(2)[0].y).toBeLessThan(all(2)[7].y);
  });
  it("mirrors the right corners", () => {
    expect(all(1)[7].x).toBeCloseTo(-all(0)[7].x);
  });
  it("is centred", () => {
    expect(all(0).reduce((s, p) => s + p.x, 0)).toBeCloseTo(0);
  });
});
