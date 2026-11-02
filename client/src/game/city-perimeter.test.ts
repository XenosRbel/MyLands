import { describe, expect, it } from "vitest";
import { cityPerimeter, cityWallCellCount, gateEdgeIndex } from "./city-perimeter";
import { cellHexVertices, citySlots, HALL_FOOTPRINT } from "./cell-plan";

describe("cityPerimeter", () => {
  it.each([22, 27, 33, 38, 43, 51])("forms only exposed edges for %i server cells", (count) => {
    const edges = cityPerimeter(count);
    const own = new Set([...citySlots(count), ...HALL_FOOTPRINT].map(({ q, r }) => `${q},${r}`));
    const dirs = [[1, 0], [0, 1], [-1, 1], [-1, 0], [0, -1], [1, -1]];
    // every edge looks at a cell outside the city, and every outside-facing side of a city cell is an edge
    expect(edges.every((e) => !own.has(`${e.q + dirs[e.side][0]},${e.r + dirs[e.side][1]}`))).toBe(true);
    const exposed = citySlots(count).reduce((n, c) => n + dirs.filter(([dq, dr]) => !own.has(`${c.q + dq},${c.r + dr}`)).length, 0);
    expect(edges).toHaveLength(exposed);
    expect(new Set(edges.map((edge) => `${edge.q},${edge.r},${edge.side}`)).size).toBe(edges.length);
  });

  it("grows the city round the 2 x 2 city hall and never builds on it", () => {
    const taken = new Set(HALL_FOOTPRINT.map(({ q, r }) => `${q},${r}`));
    const cells = citySlots(51);
    expect(HALL_FOOTPRINT).toHaveLength(4);
    expect(new Set(cells.map(({ q, r }) => `${q},${r}`)).size).toBe(51);
    expect(cells.some(({ q, r }) => taken.has(`${q},${r}`))).toBe(false);
    expect(citySlots(22)).toEqual(cells.slice(0, 22));
    expect(cityPerimeter(6).some((edge) => taken.has(`${edge.q},${edge.r}`))).toBe(false);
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
