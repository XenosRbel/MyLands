import { cellScreenPosition } from "./cell-plan";

// The compact patch of a village (original game): rows of 3, 2, 2 and 1 cells staggered like a honeycomb.
// Cell 1 stands in the lone row, cells 6 to 8 in the long row. Corners mirror the patch: 0 top left, 1 top right, 2 bottom left, 3 bottom right.
// [column, row] of cells 1..8, row 0 is the long row. A column step is one cell along the row, a row step half a column across.
const TOP_LEFT: [number, number][] = [[0.5, 3], [0, 2], [1, 2], [0.5, 1], [1.5, 1], [2, 0], [1, 0], [0, 0]];

// The patch in axial coordinates, so it follows the camera of the board: along a row is (1, -1), one row down is (0.5, 0.5).
const place = ([c, r]: [number, number]) => cellScreenPosition({ q: c + r * 0.5, r: -c + r * 0.5 });

/** Position of village cell `index` (0-based) from the patch centre, in hex-radius units. */
export function villageCellPosition(village: number, index: number): { x: number; y: number } {
  const all = TOP_LEFT.map(place);
  const cx = all.reduce((s, p) => s + p.x, 0) / all.length;
  const cy = all.reduce((s, p) => s + p.y, 0) / all.length;
  const p = all[index] ?? all[0];
  const x = p.x - cx, y = p.y - cy;
  const right = village === 1 || village === 3;
  const bottom = village === 2 || village === 3;
  // the top corners show the long row on top; the bottom corners are the patch turned upside down
  return { x: right ? -x : x, y: bottom ? -y : y };
}
