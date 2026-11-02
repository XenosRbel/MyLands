// The research tree of the original window (T-044). Positions are the centres of the nodes in a 1965 x 1876 design
// (the size of the customer screenshot). The structure follows the screenshot; the names are PROPOSED where the
// screenshot shows only a pictogram. The sciences themselves come later (T-037, ML-D05): until then every level is 0.
export const TREE_W = 1965;
export const TREE_H = 1876;
export const NODE = 118;
export const MEDAL = 214;

export type Route = "hv" | "vh" | "diag";
export interface ScienceNode {
  id: string;
  x: number;
  y: number;
  max: number;
  icon: string;
  /** Russian name from docs/reference/mylands/science-list.csv; empty when the screenshot does not tell. */
  name?: string;
  parents?: string[];
  routes?: Record<string, Route>;
}

const n = (id: string, x: number, y: number, max: number, icon: string, parents: string[] = [], name?: string, routes?: Record<string, Route>): ScienceNode => ({ id, x, y, max, icon, name, parents, routes });

export const SCIENCE_NODES: ScienceNode[] = [
  n("building", 977, 132, 5, "hammers", [], "Строительство"),
  n("tower", 392, 290, 1, "tower", ["fortification"], "Башни"),
  n("fortification", 567, 290, 1, "tower", ["building"], "Укрепления", { building: "hv" }),
  n("temple", 741, 290, 1, "bishop", ["fortification"], "Храм"),
  n("terraforming", 977, 290, 1, "shovel", ["building"], "Терраформирование"),
  n("t_bag", 1247, 290, 8, "coins", ["building"], undefined, { building: "hv" }),
  n("t_eye_a", 1515, 290, 8, "eye", ["building"], undefined, { building: "hv" }),
  n("t_pack", 1800, 290, 4, "people", ["building"], undefined, { building: "hv" }),
  n("t_hand", 392, 448, 8, "people", ["t_chest"]),
  n("t_chest", 567, 448, 8, "coins", ["fortification"]),
  n("t_vault", 741, 448, 8, "house", ["t_chest"]),
  n("repairing", 977, 448, 7, "mallet", ["terraforming"], "Ремонт"),
  n("t_cart", 1247, 448, 4, "cart", ["t_bag"]),
  n("t_eye_x", 1515, 448, 1, "eye", ["t_eye_a"]),
  n("t_helmet", 1800, 448, 4, "helmet", ["t_pack"]),
  n("t_hands", 392, 606, 1, "people", ["t_town"]),
  n("t_town", 567, 606, 1, "house", ["t_chest"]),
  n("t_light", 741, 606, 1, "cross", ["t_town"]),
  n("sectors", 1247, 606, 1, "house", ["t_cart"], "Исследование посёлков"),
  n("t_eye_b", 1515, 606, 8, "eye", ["t_eye_x"]),
  n("t_horse", 1800, 606, 4, "horseshoe", ["t_helmet"]),
  n("t_jaws", 392, 786, 6, "tower", ["t_hands"]),
  n("gate", 977, 786, 1, "key", ["t_town", "sectors"], "Ворота", { t_town: "vh", sectors: "vh" }),
  n("t_cube", 1515, 786, 1, "eye", ["t_eye_b"]),
  n("t_wings", 1800, 786, 4, "wing", ["t_horse"]),
  n("t_books", 771, 956, 8, "coins", ["t_scroll"]),
  n("t_scroll", 977, 956, 8, "eye", ["gate"]),
  n("t_arrows", 1184, 956, 9, "horseshoe", ["t_scroll"]),
  n("t_knights", 1341, 956, 4, "sword", ["t_arrows"]),
  n("t_ring", 1515, 956, 5, "crown", ["t_knights"]),
  n("t_bow", 1800, 956, 4, "bow", ["t_wings"]),
  n("t_house", 771, 1126, 1, "house", ["t_castle"]),
  n("t_castle", 977, 1126, 7, "tower", ["t_scroll"]),
  n("t_ore", 1184, 1126, 6, "cart", ["t_castle"]),
  n("t_rider", 1341, 1126, 3, "helmet", ["t_knights"]),
  n("t_tent", 1515, 1126, 4, "trowel", ["t_knights"], undefined, { t_knights: "diag" }),
  n("t_flask", 1800, 1126, 4, "cross", ["t_bow"]),
  n("t_crown", 771, 1296, 1, "crown", ["t_castle"], undefined, { t_castle: "diag" }),
  n("t_abacus", 977, 1296, 60, "coins", ["t_castle"]),
  n("t_hex", 1184, 1296, 1, "house", ["t_castle"], undefined, { t_castle: "diag" }),
  n("t_xp", 1341, 1296, 4, "sword", ["t_rider"]),
  n("t_fort", 1515, 1296, 1, "tower", ["t_tent"]),
  n("t_knuckles", 1800, 1296, 4, "mallet", ["t_flask"]),
  n("t_pick", 868, 1466, 60, "pickaxe", ["t_abacus"], undefined, { t_abacus: "diag" }),
  n("t_blade", 1100, 1466, 60, "sword", ["t_abacus"], undefined, { t_abacus: "diag" }),
  n("t_crystal", 1341, 1466, 7, "eye", ["t_soldier"]),
  n("t_soldier", 1515, 1466, 2, "people", ["t_fort"]),
  n("t_pent", 1800, 1466, 4, "bishop", ["t_knuckles"]),
];

export interface ScienceMedal { id: string; x: number; y: number; max: number; icon: string }
export const SCIENCE_MEDALS: ScienceMedal[] = [
  { id: "m_heal", x: 225, y: 1700, max: 3, icon: "cross" },
  { id: "m_people", x: 526, y: 1700, max: 3, icon: "people" },
  { id: "m_war", x: 828, y: 1700, max: 3, icon: "sword" },
  { id: "m_mine", x: 1129, y: 1700, max: 3, icon: "pickaxe" },
  { id: "m_gold", x: 1431, y: 1700, max: 3, icon: "coins" },
  { id: "m_build", x: 1733, y: 1700, max: 3, icon: "trowel" },
];

/** The info panel of the original: speed of study, the chosen science and four queue slots. */
export const INFO_PANEL = { x: 98, y: 898, w: 587, h: 528, slotsY: 1296, slotW: 117, slotXs: [130, 265, 401, 536] };

export interface Segment { x: number; y: number; w: number; h: number; angle?: number }
export interface Arrow { x: number; y: number; dir: "up" | "down" | "left" | "right" | "diag"; angle?: number }
export interface Edge { from: string; to: string; segments: Segment[]; arrow: Arrow }

const LINE = 3;
const half = NODE / 2;
const seg = (x1: number, y1: number, x2: number, y2: number): Segment => ({ x: Math.min(x1, x2) - (x1 === x2 ? LINE / 2 : 0), y: Math.min(y1, y2) - (y1 === y2 ? LINE / 2 : 0), w: x1 === x2 ? LINE : Math.abs(x2 - x1), h: y1 === y2 ? LINE : Math.abs(y2 - y1) });

/** The line from a parent to a child: straight when they share a row or a column, bent or diagonal as the route says. */
export function edgeBetween(parent: ScienceNode, child: ScienceNode, route?: Route): Edge {
  const dx = child.x - parent.x, dy = child.y - parent.y;
  const base = { from: parent.id, to: child.id };
  if (Math.abs(dx) < 4) {
    const down = dy > 0;
    const y1 = parent.y + (down ? half : -half), y2 = child.y + (down ? -half : half);
    return { ...base, segments: [seg(parent.x, y1, parent.x, y2)], arrow: { x: parent.x, y: y2, dir: down ? "down" : "up" } };
  }
  if (Math.abs(dy) < 4) {
    const right = dx > 0;
    const x1 = parent.x + (right ? half : -half), x2 = child.x + (right ? -half : half);
    return { ...base, segments: [seg(x1, parent.y, x2, parent.y)], arrow: { x: x2, y: parent.y, dir: right ? "right" : "left" } };
  }
  if (route === "diag") {
    const x1 = parent.x, y1 = parent.y + half, x2 = child.x, y2 = child.y - half;
    const len = Math.hypot(x2 - x1, y2 - y1), angle = (Math.atan2(y2 - y1, x2 - x1) * 180) / Math.PI;
    return { ...base, segments: [{ x: (x1 + x2) / 2 - len / 2, y: (y1 + y2) / 2 - LINE / 2, w: len, h: LINE, angle }], arrow: { x: x2, y: y2, dir: "diag", angle } };
  }
  if (route === "vh") { // down from the parent, then sideways into the child
    const right = dx > 0, ex = child.x + (right ? -half : half);
    return { ...base, segments: [seg(parent.x, parent.y + half, parent.x, child.y), seg(parent.x, child.y, ex, child.y)], arrow: { x: ex, y: child.y, dir: right ? "right" : "left" } };
  }
  // "hv": sideways along the row of the parent, then down into the child
  return { ...base, segments: [seg(parent.x, parent.y, child.x, parent.y), seg(child.x, parent.y, child.x, child.y - half)], arrow: { x: child.x, y: child.y - half, dir: "down" } };
}

export function treeEdges(nodes: ScienceNode[] = SCIENCE_NODES): Edge[] {
  const byId = new Map(nodes.map((x) => [x.id, x]));
  const out: Edge[] = [];
  for (const child of nodes) for (const pid of child.parents ?? []) {
    const parent = byId.get(pid);
    if (parent) out.push(edgeBetween(parent, child, child.routes?.[pid]));
  }
  return out;
}

/** A node is open when it is the root or one of its parents has at least one level. */
export function nodeState(node: ScienceNode, level: number, levels: (id: string) => number): "learned" | "open" | "closed" {
  if (level > 0) return "learned";
  return !node.parents?.length || node.parents.some((p) => levels(p) > 0) ? "open" : "closed";
}
