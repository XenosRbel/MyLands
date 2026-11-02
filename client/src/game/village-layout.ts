// The compact patch of a village (original game): rows of 3, 2, 2 and 1 cells staggered like a honeycomb.
// Cell 1 stands in the lone row, cells 6 to 8 in the long row. Corners mirror the patch: 0 top left, 1 top right, 2 bottom left, 3 bottom right.
const COL = Math.sqrt(3); // distance between neighbours in one row of the projected board, in hex-radius units
const ROW = 1.08; // distance between two rows
// [column, row] of cells 1..8, row 0 is the long row.
const TOP_LEFT: [number, number][] = [[0.5, 3], [0, 2], [1, 2], [0.5, 1], [1.5, 1], [2, 0], [1, 0], [0, 0]];
const CENTRE: [number, number] = [TOP_LEFT.reduce((s, p) => s + p[0], 0) / 8, TOP_LEFT.reduce((s, p) => s + p[1], 0) / 8];

/** Position of village cell `index` (0-based) from the patch centre, in hex-radius units. */
export function villageCellPosition(village: number, index: number): { x: number; y: number } {
  const [c, r] = TOP_LEFT[index] ?? TOP_LEFT[0];
  const x = (c - CENTRE[0]) * COL;
  const y = (r - CENTRE[1]) * ROW;
  const right = village === 1 || village === 3;
  const bottom = village === 2 || village === 3;
  // the top corners show the long row on top; the bottom corners are the patch turned upside down
  return { x: right ? -x : x, y: bottom ? -y : y };
}
