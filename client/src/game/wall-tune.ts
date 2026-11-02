// How a wall piece or the gate stands on the hex side it covers. The pieces are cropped sprites; these values place them.
// Tune them in ?tool=city-pixi (wall panel) and paste the export into WALL_TUNE.
export interface WallTune {
  /** Shift of the sprite from the middle of the side, in hex radii. */
  dx: number;
  dy: number;
  /** Degrees added to the shear that lays the sprite along the side. */
  skew: number;
  /** Width and height relative to the computed size. */
  width: number;
  height: number;
}

/**
 * The stand-in wall drawn with scripts/paint_city_wall.py: flat pieces (no slope of their own) and a gate in the same style.
 * Everything below follows from the geometry of the board, nothing is fitted by eye:
 *  - width: the horizontal extent of the hex side, widened so that the centres of the end towers stand on the corners;
 *  - skew: the slope of the side on the screen, so the base of the wall lies on the cell border;
 *  - height: a fixed height in hex radii times the vertical scale of the camera, sqrt(1 - depth^2).
 */
export const WALL_SPRITE = {
  slopeDeg: 0,
  anchorY: 0.93,
  wall: "/ui/city/wall.webp",
  /** The wall seen end-on, for sides that run along the line of sight (almost vertical on the screen). */
  side: "/ui/city/wall_side.webp",
  sideAnchorY: 0.95,
  /** Thickness of the wall in hex radii, the width of the end-on piece. */
  thickness: 0.24,
  /** A side steeper than this on the screen (|dy| / |dx|) is drawn end-on; a front piece would shear to a sliver. */
  steep: 1.7,
  gate: { closed: "/ui/city/gate_closed.webp", open: "/ui/city/gate_open.webp" } as Record<string, string>,
  /** Share of the sprite width taken by one end tower (46 / 512 and 78 / 512 in the art script). */
  towerFrac: 46 / 512,
  gateTowerFrac: 78 / 512,
  /** Height of the wall and of the gate towers in hex radii. */
  heightWorld: 0.7,
  gateHeightWorld: 0.9,
};

/** Tuning on top of the computed values: shifts in hex radii, a skew correction, and multipliers (1 = as computed). */
export const BASE_WALL: WallTune = { dx: 0, dy: 0, skew: 0, width: 1, height: 1 };
export const BASE_GATE: WallTune = { dx: 0, dy: 0, skew: 0, width: 1, height: 1 };
/** Made values: `sides` override the base for one of the six hex sides (0..5), `gate` replaces the base of the gate. */
export const WALL_TUNE: { wall: Partial<WallTune>; sides: Record<number, Partial<WallTune>>; gate: Partial<WallTune> } = { wall: {}, sides: {}, gate: {} };

export type WallTuneTable = typeof WALL_TUNE;

export function tuneFor(side: number, isGate: boolean, table: WallTuneTable = WALL_TUNE): WallTune {
  return isGate ? { ...BASE_GATE, ...table.gate } : { ...BASE_WALL, ...table.wall, ...table.sides[side] };
}

/** Where a piece goes: centre in hex-radius units, width and height in hex radii, the shear in degrees. */
export function wallPlacement(
  edge: { start: { x: number; y: number }; end: { x: number; y: number }; midpoint: { x: number; y: number } },
  tune: WallTune,
  opts: { gate?: boolean; depth: number; slopeDeg?: number },
) {
  const dx = edge.end.x - edge.start.x;
  const dy = edge.end.y - edge.start.y;
  const frac = opts.gate ? WALL_SPRITE.gateTowerFrac : WALL_SPRITE.towerFrac;
  const slope = opts.slopeDeg ?? WALL_SPRITE.slopeDeg;
  const vertical = Math.sqrt(Math.max(0, 1 - opts.depth * opts.depth));
  const high = (opts.gate ? WALL_SPRITE.gateHeightWorld : WALL_SPRITE.heightWorld) * vertical * tune.height;
  if (!opts.gate && Math.abs(dy) > WALL_SPRITE.steep * Math.abs(dx)) {
    // end-on: a column as wide as the wall is thick, from the wall top at the upper corner to the base at the lower corner
    return { kind: "side" as const, x: edge.midpoint.x + tune.dx, y: Math.max(edge.start.y, edge.end.y) + tune.dy, width: WALL_SPRITE.thickness * tune.width, height: Math.abs(dy) + high, skewDeg: 0, anchorY: WALL_SPRITE.sideAnchorY };
  }
  return {
    kind: "front" as const,
    x: edge.midpoint.x + tune.dx,
    y: edge.midpoint.y + tune.dy,
    width: (Math.abs(dx) < 0.001 ? 0.3 : Math.abs(dx) / (1 - frac)) * tune.width,
    height: high,
    skewDeg: Math.abs(dx) < 0.001 ? 0 : (Math.atan(dy / dx - Math.tan((slope * Math.PI) / 180)) * 180) / Math.PI + tune.skew,
    anchorY: WALL_SPRITE.anchorY,
  };
}
