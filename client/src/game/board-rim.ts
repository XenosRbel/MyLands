// The rim of a board of hex cells: the edges that belong to one cell only. Built from the cell centres alone,
// so the border follows the cells and can never leave the playable area.
export interface RimEdge { a: { x: number; y: number }; b: { x: number; y: number }; normal: { x: number; y: number } }

const key = (x: number, y: number) => `${Math.round(x * 100)},${Math.round(y * 100)}`;

/** Boundary edges of cells with the given centres; `vertices` are the six corners of one cell round its centre. */
export function boundaryEdges(centres: { x: number; y: number }[], vertices: { x: number; y: number }[]): RimEdge[] {
  const all = centres.flatMap((c) => vertices.map((v, i) => {
    const w = vertices[(i + 1) % vertices.length];
    const a = { x: c.x + v.x, y: c.y + v.y }, b = { x: c.x + w.x, y: c.y + w.y };
    const mx = (a.x + b.x) / 2, my = (a.y + b.y) / 2;
    const len = Math.hypot(mx - c.x, my - c.y) || 1;
    return { a, b, normal: { x: (mx - c.x) / len, y: (my - c.y) / len }, id: key(mx, my) };
  }));
  const count = new Map<string, number>();
  for (const e of all) count.set(e.id, (count.get(e.id) ?? 0) + 1);
  return all.filter((e) => count.get(e.id) === 1).map(({ a, b, normal }) => ({ a, b, normal }));
}
