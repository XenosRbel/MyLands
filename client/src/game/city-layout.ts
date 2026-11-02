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

/** Size of the sprites on the board: buildings and the city hall relative to the base size, and the lift of the hall in hex radii. Tune it in ?tool=city-pixi. */
export const SPRITE_SCALE = { building: 0.8, hall: 0.8, hallDy: 0 };

/**
 * Offset of a sprite from the middle of its cell in hex radii. The Pixi board centres a building by the box of its
 * visible pixels, so the default is zero; a single building can get its own value in SPRITE_OFFSETS (drag it in ?tool=city-pixi).
 */
export const DEFAULT_SPRITE_OFFSET: [number, number] = [0, 0];
/** What the DOM board needs on top, because it stands a building on its bottom edge: the mean of the seven values measured for that anchor. */
export const MEASURED_OFFSETS: Record<string, [number, number]> = {
  market: [0.19, 0.39], watch_tower: [0.18, 0.39], scavenger_camp: [0.14, 0.4], mine: [0.14, 0.43], warehouse: [0.16, 0.4], windmill: [0.26, 0.34], magic_tower: [0.29, 0.4],
};
const mean = (i: 0 | 1) => Math.round((Object.values(MEASURED_OFFSETS).reduce((s, o) => s + o[i], 0) / Object.keys(MEASURED_OFFSETS).length) * 100) / 100;
export const DOM_BOTTOM_OFFSET: [number, number] = [mean(0), mean(1)];
/** A resource sprite is centred on its cell; drag it in ?tool=city-pixi to move one kind ("deposit:gold") or all of them ("deposit"). */
export const depositOffset = (kind: string, table: Record<string, [number, number]> = SPRITE_OFFSETS): [number, number] => table[`deposit:${kind}`] ?? table["deposit"] ?? [0, 0];
export const SPRITE_OFFSETS: Record<string, [number, number]> = {};
export const spriteOffset = (id: string, table: Record<string, [number, number]> = SPRITE_OFFSETS): [number, number] => table[id] ?? DEFAULT_SPRITE_OFFSET;

/** Layouts made with the tool, by terrain id. Missing terrains use the default. */
export const CITY_LAYOUT: Record<string, TerrainLayout> = {
  mountains: {
    city: { x: 50, y: 50, scale: 0.7 },
    villages: DEFAULT_LAYOUT.villages,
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

/** The ground texture of a terrain: the mountain plateaus of the background are grass, the cliffs are rock. */
export const groundTexture = (terrain: string | undefined): string => (!terrain || terrain === "mountains" ? "steppe" : terrain);
