import { Application, Assets, BlurFilter, Container, Graphics, Matrix, Sprite, Text, Texture } from "pixi.js";
import { api } from "../api/client";
import { formatRemaining } from "./queue-time";
import { boundaryEdges } from "./board-rim";
import { cellHexVertices, cityCellPosition, citySlots, GROUND_VIEW, HALL_FOOTPRINT } from "./cell-plan";
import { cellOffset, depositOffset, layoutFor, placeOf, spriteOffset, type SPRITE_SCALE } from "./city-layout";
import { cityPerimeter, gateEdgeIndex } from "./city-perimeter";
import { tuneFor, WALL_SPRITE, wallPlacement, type WallTuneTable } from "./wall-tune";
import { villageCellPosition } from "./village-layout";

// The city on a WebGL canvas: ground cut from one seamless texture, a rim of cliffs, buildings, the wall and the gate.
// The scene is drawn in the pixels of the background image; `fit` scales it to the canvas. The game and the stand
// (?tool=city-pixi) both draw it with this function, so there is one place for the geometry.

export type BoardKey = "city" | number;
export interface SceneCell {
  board: BoardKey;
  index: number;
  kind: "plain" | "deposit" | "dead";
  /** URL of the building on the cell, or of the one that is being built. */
  buildingArt?: string;
  buildingId?: string;
  reserved?: boolean;
  /** The building is being built: its sprite is dimmed and a timer shows the time left. */
  constructing?: boolean;
  /** ISO time the build job finishes. */
  buildUntil?: string;
  level?: number;
  depositArt?: string;
  depositKind?: string;
  label: string;
  /** A free cell can be picked for a new building. */
  free: boolean;
}
export interface SceneInput {
  terrain: string;
  backgroundUrl: string;
  groundUrl: string;
  hallArt: string;
  city: SceneCell[];
  villages: { index: number; cells: SceneCell[] }[];
  walledCells: number;
  gate?: string;
  picked?: { board: BoardKey; index: number };
  prefs: { grid: boolean; numbers: boolean; levels: boolean };
  sprite: typeof SPRITE_SCALE;
  offsets: Record<string, [number, number]>;
  wallTune: WallTuneTable;
  /** Camera of the board; the stand changes it live, the game keeps the default. */
  view?: { rotationDeg: number; depth: number };
}
export interface SceneHandlers {
  onCell: (cell: SceneCell) => void;
  onBuilding: (cell: SceneCell) => void;
  onHover?: (label: string | null) => void;
  /** When set, buildings can be dragged and report their new offset. */
  onOffset?: (id: string, offset: [number, number]) => void;
}
export interface SceneDebug { centres?: boolean; hall?: boolean; wallTarget?: "wall" | "gate" | number }
export interface CityScene { world: Container; width: number; height: number; fit: (mode: "cover" | "contain") => void; destroy: () => void }

const HEX = 3.5; // hex radius in percent of the scene width
const GROUND_SCALE = 0.6; // scene pixels per texture pixel

const load = (url: string, mip = true) => Assets.load<Texture>(url).then((t) => {
  if (mip) {
    // textures drawn much smaller than their file shimmer without mipmaps
    t.source.autoGenerateMipmaps = true;
    t.source.style.scaleMode = "linear";
    t.source.style.mipmapFilter = "linear";
  }
  return t;
}).catch(() => Texture.EMPTY);

const anchors = new WeakMap<Texture, { x: number; y: number }>();
/** The centre of the visible pixels of a sprite as a share of its size, so that sprites with different padding stand alike on a cell. */
function contentAnchor(tex: Texture): { x: number; y: number } {
  const known = anchors.get(tex);
  if (known) return known;
  let a = { x: 0.5, y: 0.5 };
  try {
    const src = tex.source.resource as CanvasImageSource & { width: number; height: number };
    const c = document.createElement("canvas");
    c.width = src.width; c.height = src.height;
    const ctx = c.getContext("2d");
    if (ctx && c.width && c.height) {
      ctx.drawImage(src, 0, 0);
      const d = ctx.getImageData(0, 0, c.width, c.height).data;
      let x0 = c.width, x1 = -1, y0 = c.height, y1 = -1;
      for (let y = 0; y < c.height; y++) for (let x = 0; x < c.width; x++) if (d[(y * c.width + x) * 4 + 3] > 24) { if (x < x0) x0 = x; if (x > x1) x1 = x; if (y < y0) y0 = y; if (y > y1) y1 = y; }
      if (x1 >= 0) a = { x: (x0 + x1 + 1) / 2 / c.width, y: (y0 + y1 + 1) / 2 / c.height };
    }
  } catch { /* an unreadable texture keeps the middle of the picture */ }
  anchors.set(tex, a);
  return a;
}

function insideHex(poly: number[], x: number, y: number): boolean {
  let inside = false;
  for (let i = 0, j = poly.length - 2; i < poly.length; j = i, i += 2) {
    const xi = poly[i], yi = poly[i + 1], xj = poly[j], yj = poly[j + 1];
    if (yi > y !== yj > y && x < ((xj - xi) * (y - yi)) / (yj - yi) + xi) inside = !inside;
  }
  return inside;
}

export async function drawCityScene(app: Application, input: SceneInput, handlers: SceneHandlers, debug: SceneDebug = {}): Promise<CityScene> {
  if (input.view) Object.assign(GROUND_VIEW, input.view);
  const bg = await load(input.backgroundUrl, false);
  const W = bg.width || 1672, H = bg.height || 941;
  const world = new Container();
  world.sortableChildren = true;
  app.stage.addChild(world);
  const back = new Sprite(bg);
  back.width = W; back.height = H;
  back.filters = [new BlurFilter({ strength: 6 })]; // the far field: nothing has to line up with it
  back.tint = 0x8a8f86;
  back.zIndex = -10; // under the rim (-5) and the ground (0)
  world.addChild(back);

  const layout = layoutFor(input.terrain);
  const k = (board: BoardKey) => ((HEX * placeOf(layout, board).scale) / 100) * W;
  const px = (board: BoardKey, p: { x: number; y: number }) => {
    const pl = placeOf(layout, board);
    return { x: (pl.x / 100) * W + p.x * k(board), y: (pl.y / 100) * H + p.y * k(board) };
  };
  const verts = cellHexVertices();
  const ground = await load(input.groundUrl, false);
  ground.source.addressMode = "repeat";
  ground.source.autoGenerateMipmaps = true;
  ground.source.style.mipmapFilter = "linear";
  const groundFill = { texture: ground, textureSpace: "global" as const, matrix: new Matrix().scale(GROUND_SCALE, GROUND_SCALE) };
  const hexPoly = (c: { x: number; y: number }, board: BoardKey, grow = 1) => verts.flatMap((v) => [c.x + v.x * k(board) * grow, c.y + v.y * k(board) * grow]);

  const boards: { key: BoardKey; cells: SceneCell[]; count: number }[] = [
    { key: "city", cells: input.city, count: Math.max(0, ...input.city.map((c) => c.index + 1)) },
    ...input.villages.map((v) => ({ key: v.index as BoardKey, cells: v.cells, count: Math.max(0, ...v.cells.map((c) => c.index + 1)) })),
  ];
  const centreOf = (key: BoardKey, index: number) => {
    const base = key === "city" ? cityCellPosition(citySlots(index + 1)[index]) : villageCellPosition(key, index);
    const [ox, oy] = cellOffset(layout, key, index);
    return { x: base.x + ox, y: base.y + oy };
  };

  const timers: { text: Text; until: number; last: string }[] = [];
  type Hex = Graphics & { userData: { poly: number[]; cell: SceneCell } };
  const hexes = new Map<string, Hex>();
  const rest = () => (input.prefs.grid ? 0.22 : 0);
  const paint = (g: Hex, state: "rest" | "hover" | "picked") => {
    g.clear();
    const a = state === "rest" ? rest() : state === "hover" ? 0.95 : 1;
    g.poly(g.userData.poly).fill({ color: state === "picked" ? 0xffe27a : 0xffffff, alpha: state === "rest" ? 0 : 0.18 }).stroke({ width: 1.5, color: state === "picked" ? 0xffe27a : 0xfff4d6, alpha: a });
  };
  const key = (c: { board: BoardKey; index: number }) => `${c.board}:${c.index}`;
  let hover: Hex | null = null;

  // stand only: drag a sprite to set its offset from the cell middle; every sprite of this kind follows
  const draggable = (s: Sprite, id: string, centre: { x: number; y: number }, board: BoardKey, o0: [number, number]) => {
    s.eventMode = "static";
    s.cursor = "move";
    s.on("pointerdown", (e) => {
      e.stopPropagation();
      const start = world.toLocal(e.global);
      let cur: [number, number] = o0;
      const move = (m: { global: { x: number; y: number } }) => {
        const p = world.toLocal(m.global);
        cur = [o0[0] + (p.x - start.x) / k(board), o0[1] + (p.y - start.y) / k(board)];
        s.position.set(centre.x + cur[0] * k(board), centre.y + cur[1] * k(board));
      };
      const up = () => {
        app.stage.off("globalpointermove", move);
        handlers.onOffset?.(id, [Math.round(cur[0] * 100) / 100, Math.round(cur[1] * 100) / 100]);
      };
      app.stage.on("globalpointermove", move);
      app.stage.once("pointerup", up);
      app.stage.once("pointerupoutside", up);
    });
  };

  for (const { key: board, cells } of boards) {
    for (const c of cells) {
      const centre = px(board, centreOf(board, c.index));
      const poly = hexPoly(centre, board);
      const t = new Graphics().poly(hexPoly(centre, board, 1.012)).fill(groundFill); // a hair of overscan hides the seam
      t.zIndex = 0;
      world.addChild(t);
      const g = new Graphics() as Hex;
      g.userData = { poly, cell: c };
      hexes.set(key(c), g);
      paint(g, input.picked && key(input.picked) === key(c) ? "picked" : "rest");
      g.zIndex = 1;
      g.eventMode = "static";
      g.cursor = c.kind === "dead" ? "not-allowed" : "pointer";
      g.hitArea = { contains: (x: number, y: number) => insideHex(poly, x, y) };
      g.on("pointerover", () => { hover = g; if (!(input.picked && key(input.picked) === key(c))) paint(g, "hover"); handlers.onHover?.(c.label); });
      g.on("pointerout", () => { if (hover === g) hover = null; paint(g, input.picked && key(input.picked) === key(c) ? "picked" : "rest"); handlers.onHover?.(null); });
      g.on("pointertap", () => { if (c.kind !== "dead" || c.buildingArt) handlers.onCell(c); });
      world.addChild(g);
      if (c.kind === "dead" && !c.buildingId) {
        const red = new Graphics().poly(poly).fill({ color: 0xc02626, alpha: 0.5 }); // needs terraforming: plain red
        red.zIndex = 2;
        world.addChild(red);
      }
      const scale = placeOf(layout, board).scale;
      if (c.depositArt && !c.buildingId) {
        const tex = await load(c.depositArt);
        const id = `deposit:${c.depositKind ?? ""}`;
        const o0 = depositOffset(c.depositKind ?? "", input.offsets);
        const s = new Sprite(tex);
        s.anchor.set(0.5); // the middle of the picture stands on the middle of the cell
        s.position.set(centre.x + o0[0] * k(board), centre.y + o0[1] * k(board));
        s.width = 6 * (W / 100) * scale * input.sprite.building;
        s.scale.y = s.scale.x;
        s.zIndex = 100 + centre.y;
        if (handlers.onOffset) draggable(s, id, centre, board, o0);
        world.addChild(s);
      }
      if (c.buildingArt) {
        const tex = await load(c.buildingArt);
        const id = c.buildingId ?? "";
        const o0 = spriteOffset(id, input.offsets);
        const s = new Sprite(tex);
        const anchor = contentAnchor(tex);
        s.anchor.set(anchor.x, anchor.y); // the middle of the visible pixels stands on the middle of the cell
        s.position.set(centre.x + o0[0] * k(board), centre.y + o0[1] * k(board));
        s.scale.set((8 * (W / 100) * scale * input.sprite.building) / (tex.width || 1));
        s.zIndex = 100 + centre.y;
        if (c.constructing || c.reserved) { s.tint = 0x666666; s.alpha = 0.92; } // under construction: dark
        s.eventMode = "static";
        s.cursor = handlers.onOffset ? "move" : "pointer";
        s.on("pointertap", () => { if (!handlers.onOffset) handlers.onBuilding(c); });
        if (handlers.onOffset) draggable(s, id, centre, board, o0);
        world.addChild(s);
        if (c.buildUntil) {
          const until = Date.parse(c.buildUntil);
          const text = new Text({ text: formatRemaining(until - api.now()), style: { fontSize: 12, fontWeight: "700", fill: 0xffffff } });
          text.anchor.set(0.5);
          const plate = new Graphics().roundRect(-24, -10, 48, 20, 10).fill({ color: 0x1b140c, alpha: 0.85 }).stroke({ width: 1.2, color: 0xe6c36a });
          const box = new Container();
          box.addChild(plate, text);
          box.position.set(s.x, s.y - s.height * 0.6);
          box.zIndex = 9800 + centre.y;
          world.addChild(box);
          timers.push({ text, until, last: text.text });
        }
        if (input.prefs.levels && c.level) {
          const badge = new Text({ text: String(c.level), style: { fontSize: 11, fontWeight: "700", fill: 0x2a1b10 } });
          badge.anchor.set(0.5);
          badge.position.set(centre.x + 0.55 * k(board), centre.y + 0.25 * k(board));
          badge.zIndex = 9500 + centre.y;
          const plate = new Graphics().roundRect(badge.x - 9, badge.y - 8, 18, 16, 8).fill(0xf1d27a).stroke({ width: 1, color: 0x7a5a2c });
          plate.zIndex = 9499 + centre.y;
          world.addChild(plate, badge);
        }
      } else if (input.prefs.numbers && c.kind !== "dead") {
        const n = new Text({ text: String(c.index + 1), style: { fontSize: 10, fontWeight: "700", fill: 0xffffff, stroke: { color: 0x000000, width: 3 } } });
        n.anchor.set(0.5);
        n.position.set(centre.x, centre.y);
        n.zIndex = 9000 + centre.y;
        world.addChild(n);
      }
    }
  }

  // the rim: a cliff face under every boundary edge that looks to the viewer, built from the cell set alone
  const rim = new Container();
  rim.zIndex = -5;
  for (const { key: board, cells } of boards) {
    const plain = cells.map((c) => (board === "city" ? cityCellPosition(citySlots(c.index + 1)[c.index]) : villageCellPosition(board, c.index)));
    const polys = plain.map((c) => verts.flatMap((v) => { const q = px(board, { x: c.x + v.x, y: c.y + v.y }); return [q.x, q.y]; }));
    const around = board === "city" ? [...plain, ...HALL_FOOTPRINT.map(cityCellPosition)] : plain;
    for (const e of boundaryEdges(around, verts)) {
      if (e.normal.y < -0.35) continue;
      const a = px(board, e.a), b = px(board, e.b);
      const depth = (0.5 + 0.3 * Math.max(0, e.normal.y)) * k(board);
      const mx = (a.x + b.x) / 2, my = (a.y + b.y) / 2 + depth * 0.6;
      if (polys.some((poly) => insideHex(poly, mx, my))) continue; // hidden under a neighbouring cell
      const face = new Graphics();
      face.poly([a.x, a.y, b.x, b.y, b.x, b.y + depth, a.x, a.y + depth]).fill({ color: 0x5a5144 });
      face.poly([a.x, a.y + depth * 0.5, b.x, b.y + depth * 0.5, b.x, b.y + depth, a.x, a.y + depth]).fill({ color: 0x2c261e });
      face.moveTo(a.x, a.y).lineTo(b.x, b.y).stroke({ width: 1.2, color: 0xe7e0cc, alpha: 0.55 });
      rim.addChild(face);
    }
  }
  world.addChild(rim);

  // the ground of the city hall: four tiles under the sprite
  for (const slot of HALL_FOOTPRINT) {
    const c = px("city", cityCellPosition(slot));
    const t = new Graphics().poly(hexPoly(c, "city", 1.012)).fill(groundFill);
    t.zIndex = 0;
    world.addChild(t);
  }

  // the city hall and the wall: depth by the baseline, so a tower in front covers the cell behind it
  const cp = px("city", { x: 0, y: 0 });
  if (input.hallArt) {
    const tex = await load(input.hallArt);
    const hall = new Sprite(tex);
    hall.anchor.set(0.5, 0.62);
    hall.position.set(cp.x, cp.y + input.sprite.hallDy * k("city"));
    hall.scale.set(((11 / 100) * W * placeOf(layout, "city").scale * input.sprite.hall) / (tex.width || 1));
    hall.zIndex = 100 + cp.y;
    world.addChild(hall);
  }
  const edges = cityPerimeter(input.walledCells);
  const gate = gateEdgeIndex(edges);
  const wallTex = await load(WALL_SPRITE.wall, false);
  const sideTex = await load(WALL_SPRITE.side, false);
  const gateTex = await load(WALL_SPRITE.gate[input.gate === "open" ? "open" : "closed"], false);
  for (const e of edges) {
    const isGate = e.index === gate && !!input.gate;
    const piece = wallPlacement(e, tuneFor(e.side, isGate, input.wallTune), { gate: isGate, depth: GROUND_VIEW.depth });
    const m = px("city", piece);
    const art = isGate ? gateTex : piece.kind === "side" ? sideTex : wallTex;
    const s = new Sprite(art);
    s.anchor.set(0.5, piece.anchorY);
    s.position.set(m.x, m.y);
    s.scale.set((piece.width * k("city")) / art.width, (piece.height * k("city")) / art.height);
    s.skew.y = (piece.skewDeg * Math.PI) / 180;
    s.zIndex = 100 + m.y;
    const t = debug.wallTarget;
    if (t === e.side || (t === "gate" && isGate)) s.tint = 0xff9a9a;
    world.addChild(s);
  }

  if (debug.centres) {
    for (const { key: board, cells } of boards) {
      for (const c of cells) {
        const p = px(board, centreOf(board, c.index));
        world.addChild(Object.assign(new Graphics().circle(p.x, p.y, 2.5).fill(0xff3b30), { zIndex: 9000 }));
        const label = new Text({ text: `${board === "city" ? "" : "v" + (board + 1) + ":"}${c.index + 1}`, style: { fontSize: 10, fill: 0xffffff, stroke: { color: 0x000000, width: 3 } } });
        label.anchor.set(0.5, -0.4);
        label.position.set(p.x, p.y);
        label.zIndex = 9000;
        world.addChild(label);
      }
    }
  }
  if (debug.hall) {
    for (const slot of HALL_FOOTPRINT) {
      const c = px("city", cityCellPosition(slot));
      const h = new Graphics().poly(hexPoly(c, "city")).fill({ color: 0xffd23a, alpha: 0.32 }).stroke({ width: 3, color: 0xffd23a });
      h.zIndex = 9000;
      world.addChild(h);
    }
    world.addChild(Object.assign(new Graphics().circle(cp.x, cp.y, 5).fill(0xff3b30).stroke({ width: 2, color: 0xffffff }), { zIndex: 9001 }));
  }

  // the countdowns tick with the server clock; the game reloads the city when a job is due
  const tick = () => {
    for (const t of timers) {
      const next = formatRemaining(t.until - api.now());
      if (next !== t.last) { t.text.text = next; t.last = next; }
    }
  };
  if (timers.length) app.ticker.add(tick);
  const fit = (mode: "cover" | "contain") => {
    const f = (mode === "cover" ? Math.max : Math.min)(app.screen.width / W, app.screen.height / H);
    world.scale.set(f);
    world.position.set((app.screen.width - W * f) / 2, (app.screen.height - H * f) / 2);
  };
  fit("cover");
  return { world, width: W, height: H, fit, destroy: () => { app.ticker.remove(tick); world.destroy({ children: true }); } };
}
