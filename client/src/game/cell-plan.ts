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

/** Screen-plane coordinates in hex-radius units for a flat-top axial grid. */
export function cellScreenPosition({ q, r }: Slot): { x: number; y: number } {
  return { x: 1.5 * q, y: Math.sqrt(3) * (r + q / 2) };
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
