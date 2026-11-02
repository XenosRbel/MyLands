import { cellHexVertices, cityCellPosition, citySlots, HALL_FOOTPRINT, type Slot } from "./cell-plan";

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


/** Number of city cells enclosed by the wall at the current city hall level. */
export function cityWallCellCount(cellCount: number, cityHallLevel: number | undefined, maxByLevel?: number[]): number {
  const total = Math.max(0, Math.floor(cellCount));
  if (!maxByLevel?.length) return total;
  const normalizedLevel = cityHallLevel && Number.isFinite(cityHallLevel) ? Math.max(1, Math.floor(cityHallLevel)) : 1;
  const levelIndex = Math.min(maxByLevel.length - 1, normalizedLevel - 1);
  const levelCapacity = maxByLevel[levelIndex];
  if (!Number.isFinite(levelCapacity)) return total;
  return Math.min(total, Math.max(0, Math.floor(levelCapacity)));
}

/** Exposed sides of the city-cell union. The ground of the city hall closes the inner side. */
export function cityPerimeter(cellCount: number): CityPerimeterEdge[] {
  const vertices = cellHexVertices();
  const cells = citySlots(Math.max(0, cellCount));
  if (cells.length === 0) return [];

  const occupied = new Set([...cells, ...HALL_FOOTPRINT].map(({ q, r }) => `${q},${r}`));
  const edges: CityPerimeterEdge[] = [];
  cells.forEach((cell, cellIndex) => {
    const center = cityCellPosition(cell);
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

/** Pick the lowest edge with the fixed axial side used for the city gate. */
export function gateEdgeIndex(edges: CityPerimeterEdge[]): number | null {
  const frontEdges = edges.map((edge, index) => ({ edge, index })).filter(({ edge }) => edge.side === 1);
  if (frontEdges.length === 0) return null;
  let selected = frontEdges[0].index;
  let best = Number.NEGATIVE_INFINITY;
  frontEdges.forEach(({ edge, index }) => {
    const score = edge.midpoint.y - Math.abs(edge.midpoint.x) * 0.25;
    if (score > best) {
      best = score;
      selected = index;
    }
  });
  return selected;
}
