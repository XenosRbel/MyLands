import { describe, expect, it } from "vitest";
import { effectRows, effectValue } from "./building-model";

describe("building model", () => {
  const e = { type: "produce", resource: "wood", perLevel: 30, growth: 1.2, workers: 5 };
  it("grows the value per level", () => {
    expect([1, 2].map((l) => effectValue(e, l))).toEqual([30, 72]);
  });
  it("lists numeric effects only and zeroes level 0", () => {
    const defs = [e, { type: "modifier", perLevel: 1 }, { type: "housing", perLevel: 100 }];
    expect(effectRows(defs, 1).map((r) => r.kind)).toEqual(["produce", "housing"]);
    expect(effectRows(defs, 0).every((r) => r.value === 0)).toBe(true);
  });
});
