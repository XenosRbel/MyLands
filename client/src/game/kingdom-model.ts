// Kingdom window of the map (T-042). The world is cut into kingdoms of kw × kh fields. A field is one map tile.
// Kingdom coordinates and field numbers count from 1 on screen, so a city reads "37-12-6" like in the original.
export interface KingdomGeo { kw: number; kh: number; w: number; h: number }
export type Dir = "N" | "S" | "E" | "W";

export const DEFAULT_KINGDOM = { kw: 9, kh: 7 };

/** Kingdom size from the pack geometry (fallback: 9 × 7 fields as in the original) and the world size. */
export function kingdomGeo(pack: { geometry?: { kingdomWidth?: number; kingdomHeight?: number }; params: { mapWidth?: unknown; mapHeight?: unknown } }): KingdomGeo {
  const num = (v: unknown, d: number) => (typeof v === "number" && v >= 1 ? Math.floor(v) : d);
  return {
    kw: num(pack.geometry?.kingdomWidth, DEFAULT_KINGDOM.kw), kh: num(pack.geometry?.kingdomHeight, DEFAULT_KINGDOM.kh),
    w: num(pack.params.mapWidth, 64), h: num(pack.params.mapHeight, 64),
  };
}

export const kingdomGrid = (g: KingdomGeo) => ({ cols: Math.ceil(g.w / g.kw), rows: Math.ceil(g.h / g.kh) });
export const kingdomOf = (x: number, y: number, g: KingdomGeo) => ({ kx: Math.floor(x / g.kw), ky: Math.floor(y / g.kh) });
export const fieldNumber = (x: number, y: number, g: KingdomGeo) => (y % g.kh) * g.kw + (x % g.kw) + 1;
export const inWorld = (x: number, y: number, g: KingdomGeo) => x >= 0 && y >= 0 && x < g.w && y < g.h;

/** The tile of field n (1-based) in kingdom (kx, ky), or null when the field lies outside the world. */
export function fieldTile(kx: number, ky: number, n: number, g: KingdomGeo): { x: number; y: number } | null {
  if (n < 1 || n > g.kw * g.kh) return null;
  const x = kx * g.kw + ((n - 1) % g.kw), y = ky * g.kh + Math.floor((n - 1) / g.kw);
  return inWorld(x, y, g) ? { x, y } : null;
}

export function clampKingdom(kx: number, ky: number, g: KingdomGeo) {
  const { cols, rows } = kingdomGrid(g);
  return { kx: Math.max(0, Math.min(cols - 1, kx)), ky: Math.max(0, Math.min(rows - 1, ky)) };
}

export function moveKingdom(kx: number, ky: number, dir: Dir, g: KingdomGeo) {
  const d = { N: [0, -1], S: [0, 1], E: [1, 0], W: [-1, 0] }[dir];
  return clampKingdom(kx + d[0], ky + d[1], g);
}

/** "37-12-6": kingdom column, kingdom row, field number. */
export const formatCoords = (x: number, y: number, g: KingdomGeo) => {
  const { kx, ky } = kingdomOf(x, y, g);
  return `${kx + 1}-${ky + 1}-${fieldNumber(x, y, g)}`;
};

export type FieldAction = "enter" | "reinforce" | "transport" | "scout" | "watch" | "attack" | "letter" | "settle" | "occupy";
interface FieldTile { cityId?: number; neutral?: string; cleared?: boolean; ownerId?: number }

/** The actions of the small menu of a field (customer HC-30). Empty field: found a city, explore, occupy. City of another player: spy, watch the missions, attack, write. */
export function fieldActions(tile: FieldTile, passable: boolean, mine: boolean): FieldAction[] {
  if (tile.cityId) return mine ? ["enter", "reinforce", "transport"] : ["scout", "watch", "attack", "letter"];
  if (!passable) return [];
  if (tile.neutral && !tile.cleared) return ["attack", "scout"];
  if (tile.ownerId && !mine) return ["attack", "scout"];
  return ["settle", "scout", "occupy"];
}
