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
    surface: cell.kind === "dead" ? "cell_dead" : cell.kind === "deposit" && cell.deposit ? `cell_deposit_${cell.deposit}` : "cell_plain",
  };
}

export interface Slot {
  x: number; // isometric column, 0 is the centre
  y: number; // isometric row, 0 is the centre
}

/**
 * Isometric slots around the centre for `count` cells. The cells fill Chebyshev rings 1, 2, 3, …;
 * inside a ring the front slots (near the viewer) come first. The centre stays free for the citadel.
 * The order does not depend on `count`, so a growing plan keeps its first cells in place.
 */
export function cellSlots(count: number): Slot[] {
  const out: Slot[] = [];
  for (let r = 1; out.length < count; r++) {
    const ring: [number, number][] = [];
    for (let i = -r; i <= r; i++)
      for (let j = -r; j <= r; j++) if (Math.max(Math.abs(i), Math.abs(j)) === r) ring.push([i, j]);
    ring.sort((a, b) => b[0] + b[1] - (a[0] + a[1]) || a[0] - b[0]);
    for (const [i, j] of ring) out.push({ x: i - j, y: i + j });
  }
  return out.slice(0, count);
}

/** Whether a building can stand on a cell: the same rule the server applies (cell_unavailable, cell_occupied). */
export function fitsCell(building: string, cell: CellInfo, depositBuildings: Record<string, string>): boolean {
  if (cell.kind === "dead" || cell.building || cell.reserved) return false;
  const need = depositBuildings[building];
  return need ? cell.kind === "deposit" && cell.deposit === need : cell.kind === "plain";
}
