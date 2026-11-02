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

const CITY_GROUND_ROTATION = Math.PI / 6;
const CITY_GROUND_DEPTH = 0.72;

/** Apply the oblique camera projection to a ground-plane point. */
export function projectGroundPoint({ x, y }: { x: number; y: number }): { x: number; y: number } {
  const rotatedX = x * Math.cos(CITY_GROUND_ROTATION) - y * Math.sin(CITY_GROUND_ROTATION);
  const rotatedY = x * Math.sin(CITY_GROUND_ROTATION) + y * Math.cos(CITY_GROUND_ROTATION);
  return { x: rotatedX, y: rotatedY * CITY_GROUND_DEPTH };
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

/** Whether a building can stand on a cell: the same rule the server applies (cell_unavailable, cell_occupied). */
export function fitsCell(building: string, cell: CellInfo, depositBuildings: Record<string, string>): boolean {
  if (cell.kind === "dead" || cell.building || cell.reserved) return false;
  const need = depositBuildings[building];
  return need ? cell.kind === "deposit" && cell.deposit === need : cell.kind === "plain";
}
