import { cellScreenPosition, cellSlots, type Slot } from "./cell-plan";

export interface CityPerimeterEdge {
  /** Array position in the perimeter list, useful for substituting the gate art. */
  index: number;
  /** Stable server cell index owning this exposed side. */
  cellIndex: number;
  q: number;
  r: number;
  side: number;
  start: { x: number; y: number };
  end: { x: number; y: number };
  midpoint: { x: number; y: number };
  angle: number;
}

const NEIGHBORS: readonly Slot[] = [
  { q: 1, r: 0 }, { q: 0, r: 1 }, { q: -1, r: 1 },
  { q: -1, r: 0 }, { q: 0, r: -1 }, { q: 1, r: -1 },
];

const vertices = Array.from({ length: 6 }, (_, index) => {
  const angle = (index * Math.PI) / 3;
  return { x: Math.cos(angle), y: Math.sin(angle) };
});

/** Exposed sides of the city-cell union. The unbuildable citadel centre closes its inner ring. */
export function cityPerimeter(cellCount: number): CityPerimeterEdge[] {
  const cells = cellSlots(Math.max(0, cellCount));
  if (cells.length === 0) return [];

  const occupied = new Set([...cells, { q: 0, r: 0 }].map(({ q, r }) => `${q},${r}`));
  const edges: CityPerimeterEdge[] = [];
  cells.forEach((cell, cellIndex) => {
    const center = cellScreenPosition(cell);
    NEIGHBORS.forEach((neighbor, side) => {
      if (occupied.has(`${cell.q + neighbor.q},${cell.r + neighbor.r}`)) return;
      const a = vertices[side];
      const b = vertices[(side + 1) % vertices.length];
      const start = { x: center.x + a.x, y: center.y + a.y };
      const end = { x: center.x + b.x, y: center.y + b.y };
      const midpoint = { x: (start.x + end.x) / 2, y: (start.y + end.y) / 2 };
      edges.push({
        index: edges.length,
        cellIndex,
        q: cell.q,
        r: cell.r,
        side,
        start,
        end,
        midpoint,
        angle: (Math.atan2(end.y - start.y, end.x - start.x) * 180) / Math.PI,
      });
    });
  });
  return edges;
}

/** Pick one lower, near-center perimeter side for the city gate. */
export function gateEdgeIndex(edges: CityPerimeterEdge[]): number | null {
  if (edges.length === 0) return null;
  let selected = 0;
  let best = Number.NEGATIVE_INFINITY;
  edges.forEach((edge, index) => {
    const score = edge.midpoint.y - Math.abs(edge.midpoint.x) * 0.25;
    if (score > best) {
      best = score;
      selected = index;
    }
  });
  return selected;
}
