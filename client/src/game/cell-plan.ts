// Plan of the city cells (R-CITY-9, R-CITY-10). Positions are only a layout; the server owns the cells.

/** One cell as the server sends it in `CityView.plan`. */
export interface CellInfo {
  index: number;
  kind: "plain" | "deposit" | "dead";
  deposit?: string;
  building?: string;
  reserved?: string;
  terraformUntil?: string;
  eligibleBuildings?: string[];
}

export interface CellArtSource {
  terrain?: string;
  kind?: "plain" | "deposit" | "dead";
  deposit?: string;
}

/** Namespaced key for the full-scene terrain plate behind city and village cells. */
export function cityBackgroundArtKey(terrain: string): string {
  return terrain ? `city_background_${terrain}` : "city_background_default";
}

/** Namespaced theme keys for the painted biome and the cell's ground layer. */
export function cellArtKeys(terrainOrCell: string | CellArtSource, cellArg?: CellArtSource): { terrain: string; surface: string } {
  const cell = typeof terrainOrCell === "string" ? (cellArg ?? {}) : terrainOrCell;
  const terrain = typeof terrainOrCell === "string" ? terrainOrCell : terrainOrCell.terrain;
  return {
    terrain: terrain ? `cell_terrain_${terrain}` : "cell_terrain_default",
    surface: cell.kind === "dead" ? "cell_dead" : cell.kind === "deposit" && cell.deposit ? `cell_deposit_${cell.deposit}` : "",
  };
}

export interface Slot {
  q: number;
  r: number;
}

/** The camera over the ground: the board is turned by `rotationDeg` and foreshortened by `depth`. The Pixi stand can change it live. */
export const GROUND_VIEW = { rotationDeg: 30, depth: 0.72 };

/** Apply the oblique camera projection to a ground-plane point. */
export function projectGroundPoint({ x, y }: { x: number; y: number }): { x: number; y: number } {
  const a = (GROUND_VIEW.rotationDeg * Math.PI) / 180;
  const rotatedX = x * Math.cos(a) - y * Math.sin(a);
  const rotatedY = x * Math.sin(a) + y * Math.cos(a);
  return { x: rotatedX, y: rotatedY * GROUND_VIEW.depth };
}

/** Project the six vertices of one unit-radius flat-top axial hex. */
export function cellHexVertices(): { x: number; y: number }[] {
  return Array.from({ length: 6 }, (_, index) => {
    const angle = (index * Math.PI) / 3;
    return projectGroundPoint({ x: Math.cos(angle), y: Math.sin(angle) });
  });
}

/** Projected hex dimensions and clipping path shared by every city and village cell. */
export function cellHexGeometry(): { width: number; height: number; clipPath: string } {
  const points = cellHexVertices();
  const minX = Math.min(...points.map(({ x }) => x));
  const maxX = Math.max(...points.map(({ x }) => x));
  const minY = Math.min(...points.map(({ y }) => y));
  const maxY = Math.max(...points.map(({ y }) => y));
  const width = maxX - minX;
  const height = maxY - minY;
  const clipPath = `polygon(${points.map(({ x, y }) => `${(((x - minX) / width) * 100).toFixed(6)}% ${(((y - minY) / height) * 100).toFixed(6)}%`).join(", ")})`;
  return { width, height, clipPath };
}

/** Screen-plane coordinates in hex-radius units for the obliquely projected axial grid. */
export function cellScreenPosition({ q, r }: Slot): { x: number; y: number } {
  return projectGroundPoint({ x: 1.5 * q, y: Math.sqrt(3) * (r + q / 2) });
}

/**
 * Flat-top axial slots around the centre for `count` cells. The centre stays free for the
 * citadel and growth preserves indices.
 */
export function cellSlots(count: number): Slot[] {
  const out: Slot[] = [];
  const directions: [number, number][] = [[-1, 1], [-1, 0], [0, -1], [1, -1], [1, 0], [0, 1]];
  for (let radius = 1; out.length < count; radius++) {
    let q = radius;
    let r = 0;
    for (const [dq, dr] of directions) {
      for (let step = 0; step < radius; step++) {
        out.push({ q, r });
        q += dq;
        r += dr;
      }
    }
  }
  return out.slice(0, count);
}

/**
 * The ground the city hall covers: a 2 x 2 block of cells (two in the upper row, two below), as the sprite does.
 * The city cells grow round this block; the server only counts them.
 */
export const HALL_FOOTPRINT: Slot[] = [{ q: 0, r: 0 }, { q: 1, r: -1 }, { q: 0, r: 1 }, { q: 1, r: 0 }];

const ground = ({ q, r }: Slot) => ({ x: 1.5 * q, y: Math.sqrt(3) * (r + q / 2) });
const HALL_CENTRE = {
  x: HALL_FOOTPRINT.reduce((s, c) => s + ground(c).x, 0) / HALL_FOOTPRINT.length,
  y: HALL_FOOTPRINT.reduce((s, c) => s + ground(c).y, 0) / HALL_FOOTPRINT.length,
};

/**
 * City cells in growth order: the nearest free cells to the city hall first, ties by angle. A longer list only
 * appends, so the indices of the server cells keep their places while the city grows.
 */
export function citySlots(count: number): Slot[] {
  const taken = new Set(HALL_FOOTPRINT.map((c) => `${c.q},${c.r}`));
  const radius = 9;
  const all: { slot: Slot; d: number; a: number }[] = [];
  for (let q = -radius; q <= radius; q++) {
    for (let r = -radius; r <= radius; r++) {
      if (Math.abs(q + r) > radius || taken.has(`${q},${r}`)) continue;
      const g = ground({ q, r });
      const dx = g.x - HALL_CENTRE.x, dy = g.y - HALL_CENTRE.y;
      all.push({ slot: { q, r }, d: Math.round(Math.hypot(dx, dy) * 1e4) / 1e4, a: (Math.atan2(dy, dx) + 2 * Math.PI) % (2 * Math.PI) });
    }
  }
  all.sort((x, y) => x.d - y.d || x.a - y.a);
  return all.slice(0, Math.max(0, count)).map((c) => c.slot);
}

/** Screen position of a city cell with the middle of the city hall at the origin. */
export function cityCellPosition(slot: Slot): { x: number; y: number } {
  const c = projectGroundPoint(HALL_CENTRE);
  const p = cellScreenPosition(slot);
  return { x: p.x - c.x, y: p.y - c.y };
}

/** Whether a building can stand on a cell: the same rule the server applies (cell_unavailable, cell_occupied). */
export function fitsCell(building: string, cell: CellInfo, depositBuildings: Record<string, string>): boolean {
  if (cell.kind === "dead" || cell.building || cell.reserved) return false;
  const need = depositBuildings[building];
  return need ? cell.kind === "deposit" && cell.deposit === need : cell.kind === "plain";
}
