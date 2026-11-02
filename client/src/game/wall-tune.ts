// How a wall piece or the gate stands on the hex side it covers. The pieces are cropped sprites; these values place them.
// Tune them in ?tool=city-pixi (wall panel) and paste the export into WALL_TUNE.
export interface WallTune {
  /** Shift of the sprite from the middle of the side, in hex radii. */
  dx: number;
  dy: number;
  /** Degrees added to the shear that lays the sprite along the side. */
  skew: number;
  /** Width relative to the side, height relative to the natural proportions of the sprite. */
  width: number;
  height: number;
}

/** The stand-in wall drawn with scripts/paint_city_wall.py: flat pieces (no slope of their own) and a gate in the same style. The race sprites are not used. */
export const WALL_SPRITE = {
  slopeDeg: 0,
  anchorY: 0.93,
  wall: "/ui/city/wall.webp",
  gate: { closed: "/ui/city/gate_closed.webp", open: "/ui/city/gate_open.webp" } as Record<string, string>,
};

export const BASE_WALL: WallTune = { dx: 0, dy: 0, skew: 0, width: 1.12, height: 1.7 };
export const BASE_GATE: WallTune = { dx: 0, dy: 0, skew: 0, width: 1.5, height: 1.5 };
/** Made values: `sides` override the base for one of the six hex sides (0..5), `gate` replaces the base of the gate. */
export const WALL_TUNE: { wall: Partial<WallTune>; sides: Record<number, Partial<WallTune>>; gate: Partial<WallTune> } = { wall: {}, sides: {}, gate: {} };

export type WallTuneTable = typeof WALL_TUNE;

export function tuneFor(side: number, isGate: boolean, table: WallTuneTable = WALL_TUNE): WallTune {
  return isGate ? { ...BASE_GATE, ...table.gate } : { ...BASE_WALL, ...table.wall, ...table.sides[side] };
}

/** Where a piece goes: centre in hex-radius units, width in hex radii, the shear in degrees (the sprite slope is `slopeDeg`). */
export function wallPlacement(edge: { start: { x: number; y: number }; end: { x: number; y: number }; midpoint: { x: number; y: number } }, tune: WallTune, slopeDeg = WALL_SPRITE.slopeDeg) {
  const dx = edge.end.x - edge.start.x;
  const dy = edge.end.y - edge.start.y;
  const edgeOn = Math.abs(dx) < 0.001;
  return {
    x: edge.midpoint.x + tune.dx,
    y: edge.midpoint.y + tune.dy,
    width: edgeOn ? 0.3 : Math.abs(dx) * tune.width,
    edgeOn,
    skewDeg: edgeOn ? 0 : (Math.atan(dy / dx - Math.tan((slopeDeg * Math.PI) / 180)) * 180) / Math.PI + tune.skew,
  };
}
