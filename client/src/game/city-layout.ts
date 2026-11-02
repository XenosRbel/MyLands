// Where the cell boards stand on the scene background. The generator keeps the axial hex layout of cell-plan.ts;
// a place only moves and scales a whole board, and `cells` holds hand-made offsets from the layout tool
// (open the game with ?tool=city-layout to drag the boards and the single cells, then paste the export here).

/** The centre of a board in percent of the scene, and its size relative to the base hex. */
export interface BoardPlace { x: number; y: number; scale: number }
export interface TerrainLayout {
  city: BoardPlace;
  villages: BoardPlace[];
  /** Offsets from the generated position in hex-radius units, keyed "city:12" or "v0:3". */
  cells?: Record<string, [number, number]>;
  /** The playable zones painted with the tool: "city" and "v0".."v3", each a polygon in percent of the scene. */
  zones?: Record<string, [number, number][]>;
}

export const DEFAULT_LAYOUT: TerrainLayout = {
  city: { x: 50, y: 50, scale: 0.7 },
  villages: [{ x: 21.8, y: 19, scale: 0.7 }, { x: 76.2, y: 17.9, scale: 0.7 }, { x: 22.3, y: 57.7, scale: 0.7 }, { x: 76.5, y: 59.9, scale: 0.7 }],
};

/** Layouts made with the tool, by terrain id. Missing terrains use the default. */
export const CITY_LAYOUT: Record<string, TerrainLayout> = {
  mountains: {
    city: { x: 50, y: 50, scale: 0.7 },
    villages: DEFAULT_LAYOUT.villages,
    cells: {
      "city:50": [0.31, -0.63], "city:29": [0.35, -0.61], "city:28": [0.77, 0.22], "city:43": [0.15, -0.09], "city:42": [0.26, -0.07],
      "city:41": [0.5, -0.18], "city:40": [0.85, -0.5], "city:21": [0.24, -0.29], "city:39": [0.09, -0.11], "city:38": [0.02, -0.17], "city:36": [0.02, -0.17],
    },
  },
};

export function layoutFor(terrain: string | undefined, table: Record<string, TerrainLayout> = CITY_LAYOUT): TerrainLayout {
  const own = terrain ? table[terrain] : undefined;
  return own ? { ...DEFAULT_LAYOUT, ...own, villages: own.villages?.length ? own.villages : DEFAULT_LAYOUT.villages } : DEFAULT_LAYOUT;
}

/** The place of a board: "city" or a village index. */
export function placeOf(layout: TerrainLayout, board: "city" | number): BoardPlace {
  return board === "city" ? layout.city : layout.villages[board] ?? DEFAULT_LAYOUT.villages[board] ?? DEFAULT_LAYOUT.city;
}

export const cellKey = (board: "city" | number, index: number): string => (board === "city" ? `city:${index}` : `v${board}:${index}`);

/** Hex-radius offset of one cell from its generated position. */
export function cellOffset(layout: TerrainLayout, board: "city" | number, index: number): [number, number] {
  return layout.cells?.[cellKey(board, index)] ?? [0, 0];
}

/** Ray casting: is the point (x, y) inside the polygon? */
export function insidePolygon(x: number, y: number, poly: [number, number][]): boolean {
  let inside = false;
  for (let i = 0, j = poly.length - 1; i < poly.length; j = i++) {
    const [xi, yi] = poly[i], [xj, yj] = poly[j];
    if (yi > y !== yj > y && x < ((xj - xi) * (y - yi)) / (yj - yi) + xi) inside = !inside;
  }
  return inside;
}
