import { describe, expect, it } from "vitest";
import { cityPerimeter, cityWallCellCount, gateEdgeIndex } from "./city-perimeter";
import { cellHexVertices } from "./cell-plan";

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

  it("keeps perimeter segments on projected hex sides and selects one fixed gate edge", () => {
    const edges = cityPerimeter(22);
    const vertices = cellHexVertices();
    expect(edges.every((edge) => {
      const a = vertices[edge.side];
      const b = vertices[(edge.side + 1) % vertices.length];
      return Math.abs(Math.hypot(edge.end.x - edge.start.x, edge.end.y - edge.start.y) - Math.hypot(b.x - a.x, b.y - a.y)) < 1e-9;
    })).toBe(true);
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

  it("grows the walled area by the city hall level while leaving outer capital cells outside", () => {
    const capacities = [22, 27, 33, 38, 43];
    const levels = capacities.map((_, index) => cityWallCellCount(51, index + 1, capacities));

    expect(levels).toEqual(capacities);
    expect(levels.every((count, index) => index === 0 || count > levels[index - 1])).toBe(true);
    expect(cityWallCellCount(30, 4, capacities)).toBe(30);
    expect(cityWallCellCount(51, undefined, capacities)).toBe(22);
  });

  it("keeps the gate on the same axial side as the wall grows", () => {
    const gateSides = [22, 27, 33, 38, 43].map((count) => {
      const edges = cityPerimeter(count);
      const gate = edges[gateEdgeIndex(edges)!];
      return gate.side;
    });

    expect(gateSides).toEqual([1, 1, 1, 1, 1]);
  });
});
