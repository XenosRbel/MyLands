import { describe, expect, it } from "vitest";
import { NODE, SCIENCE_MEDALS, SCIENCE_NODES, TREE_H, TREE_W, edgeBetween, nodeState, treeEdges } from "./science-layout";

const node = (id: string) => SCIENCE_NODES.find((x) => x.id === id)!;

describe("science tree layout", () => {
  it("keeps every node inside the design and every parent real", () => {
    const ids = new Set(SCIENCE_NODES.map((x) => x.id));
    expect(ids.size).toBe(SCIENCE_NODES.length);
    for (const x of SCIENCE_NODES) {
      expect(x.x - NODE / 2).toBeGreaterThanOrEqual(0);
      expect(x.x + NODE / 2).toBeLessThanOrEqual(TREE_W);
      expect(x.y + NODE / 2).toBeLessThanOrEqual(TREE_H);
      for (const p of x.parents ?? []) expect(ids.has(p)).toBe(true);
    }
    expect(SCIENCE_NODES.filter((x) => !x.parents?.length).map((x) => x.id)).toEqual(["building"]); // one root
    expect(SCIENCE_MEDALS).toHaveLength(6);
  });

  it("joins nodes of one column with a vertical line that ends in an arrow", () => {
    const e = edgeBetween(node("terraforming"), node("repairing"));
    expect(e.arrow.dir).toBe("down");
    expect(e.segments).toHaveLength(1);
    expect(e.segments[0].w).toBeLessThan(5);
    expect(e.segments[0].h).toBe(448 - 290 - NODE);
  });

  it("joins nodes of one row sideways, to the left and to the right", () => {
    expect(edgeBetween(node("fortification"), node("tower")).arrow.dir).toBe("left");
    expect(edgeBetween(node("fortification"), node("temple")).arrow.dir).toBe("right");
  });

  it("bends the lines of the root sideways first and the lines into the gate down first", () => {
    const fromRoot = edgeBetween(node("building"), node("fortification"), "hv");
    expect(fromRoot.segments).toHaveLength(2);
    expect(fromRoot.segments[0].h).toBeLessThan(5); // horizontal
    expect(fromRoot.arrow.dir).toBe("down");
    const toGate = edgeBetween(node("sectors"), node("gate"), "vh");
    expect(toGate.segments[0].w).toBeLessThan(5); // vertical first
    expect(toGate.arrow.dir).toBe("left");
  });

  it("draws a diagonal as one turned segment", () => {
    const e = edgeBetween(node("t_knights"), node("t_tent"), "diag");
    expect(e.arrow.dir).toBe("diag");
    expect(e.segments[0].angle).toBeGreaterThan(0);
  });

  it("has an edge for every parent link", () => {
    const links = SCIENCE_NODES.reduce((s, x) => s + (x.parents?.length ?? 0), 0);
    expect(treeEdges()).toHaveLength(links);
  });

  it("opens a node when the root is it or a parent has a level", () => {
    const levels: Record<string, number> = { building: 1 };
    const get = (id: string) => levels[id] ?? 0;
    expect(nodeState(node("building"), 0, get)).toBe("open");
    expect(nodeState(node("fortification"), 0, get)).toBe("open");
    expect(nodeState(node("tower"), 0, get)).toBe("closed");
    expect(nodeState(node("tower"), 1, get)).toBe("learned");
  });
});
