import { describe, expect, it } from "vitest";
import { cityPerimeter, gateEdgeIndex } from "./city-perimeter";

describe("cityPerimeter", () => {
  it.each([
    [22, 36], [27, 38], [33, 42], [38, 46], [43, 48], [51, 52],
  ])("forms only exposed edges for %i server cells", (count, expectedEdges) => {
    const edges = cityPerimeter(count);
    expect(edges).toHaveLength(expectedEdges);
    expect(new Set(edges.map((edge) => `${edge.q},${edge.r},${edge.side}`)).size).toBe(expectedEdges);
    expect(edges.every((edge) => edge.cellIndex >= 0)).toBe(true);
  });

  it("uses the citadel as ground and does not build an inner wall around it", () => {
    const edges = cityPerimeter(6);
    expect(edges).toHaveLength(18);
    expect(edges.some((edge) => edge.q === 0 && edge.r === 0)).toBe(false);
  });

  it("keeps segments at one hex side and selects one front gate edge", () => {
    const edges = cityPerimeter(22);
    expect(edges.every((edge) => Math.abs(Math.hypot(edge.end.x - edge.start.x, edge.end.y - edge.start.y) - 1) < 1e-9)).toBe(true);
    const gate = gateEdgeIndex(edges);
    expect(gate).not.toBeNull();
    expect(edges.filter((edge) => edge.index === gate)).toHaveLength(1);
    expect(gateEdgeIndex([])).toBeNull();
  });

  it("updates the real outline when a server cell is appended", () => {
    const before = cityPerimeter(22);
    const after = cityPerimeter(23);
    expect(after).toHaveLength(before.length);
    expect(after).not.toEqual(before);
  });
});
