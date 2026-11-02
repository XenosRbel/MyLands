import { describe, expect, it } from "vitest";
import { cellHexVertices, cellScreenPosition, cellSlots } from "./cell-plan";
import { boundaryEdges } from "./board-rim";

describe("board rim", () => {
  const verts = cellHexVertices();
  const edgesOf = (n: number) => boundaryEdges(cellSlots(n).map(cellScreenPosition), verts);
  it("one cell has six rim edges", () => {
    expect(boundaryEdges([{ x: 0, y: 0 }], verts)).toHaveLength(6);
  });
  it("hides the edges shared by two cells", () => {
    expect(boundaryEdges([{ x: 0, y: 0 }, cellScreenPosition({ q: 1, r: 0 })], verts)).toHaveLength(10);
  });
  it("drops the six shared edges of a ring of six cells", () => {
    expect(edgesOf(6)).toHaveLength(36 - 2 * 6);
  });
});
