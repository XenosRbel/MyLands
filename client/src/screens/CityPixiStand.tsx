import { useEffect, useRef, useState } from "react";
import { Application, Assets, BlurFilter, Container, Graphics, Matrix, Sprite, Text, Texture } from "pixi.js";
import { cellHexVertices, cellSlots, cityCellPosition, citySlots, GROUND_VIEW, HALL_FOOTPRINT } from "../game/cell-plan";
import { tuneFor, WALL_SPRITE, wallPlacement, WALL_TUNE, type WallTune, type WallTuneTable } from "../game/wall-tune";
import { cityPerimeter, gateEdgeIndex } from "../game/city-perimeter";
import { boundaryEdges } from "../game/board-rim";
import { cellOffset, layoutFor, placeOf, SPRITE_OFFSETS, SPRITE_SCALE, spriteOffset } from "../game/city-layout";
import { villageCellPosition } from "../game/village-layout";

// Trial stand (?tool=city-pixi): the same city on a WebGL canvas. The layout code is shared with the DOM board;
// only drawing, picking and depth sorting differ. Mock data, no server needed.
const A = "/packs/mylands/assets/";
const BG: Record<string, number> = { mountains: 1, desert: 1, forest: 1, steppe: 1, underground: 1 };
const HEX = 3.5; // hex radius in percent of the scene width
const MOCK_BUILDINGS: Record<number, string> = { 2: "windmill", 5: "warehouse", 9: "market", 12: "mine", 15: "scavenger_camp", 20: "watch_tower", 24: "magic_tower" };
const MOCK_DEPOSITS: Record<number, string> = { 7: "stone", 16: "gold", 30: "grain", 41: "iron" };
// The ground tile may differ from the terrain name: the mountain plateaus of the background are grass, the cliffs are rock.
const GROUND: Record<string, string> = { mountains: "steppe" };
const GROUND_SCALE = 0.6; // scene pixels per texture pixel
const DEAD = new Set([3, 25, 38, 44]);

export function CityPixiStand() {
  const host = useRef<HTMLDivElement>(null);
  const [terrain, setTerrain] = useState("mountains");
  const [mode, setMode] = useState<"image" | "tiles">("tiles");
  const [sp, setSp] = useState({ ...SPRITE_SCALE });
  const [showHall, setShowHall] = useState(false);
  const [showCentres, setShowCentres] = useState(false);
  const [view, setView] = useState({ ...GROUND_VIEW });
  const [target, setTarget] = useState<"wall" | "gate" | number>("wall");
  const [wt, setWt] = useState<WallTuneTable>(() => {
    try { return { ...WALL_TUNE, ...JSON.parse(localStorage.getItem("rf.wallTune") ?? "{}") }; } catch { return { ...WALL_TUNE }; }
  });
  const [off, setOff] = useState<Record<string, [number, number]>>(() => {
    try { return { ...SPRITE_OFFSETS, ...JSON.parse(localStorage.getItem("rf.spriteOffsets") ?? "{}") }; } catch { return { ...SPRITE_OFFSETS }; }
  });
  const [info, setInfo] = useState("");
  const [stats, setStats] = useState("");

  useEffect(() => { try { localStorage.setItem("rf.spriteOffsets", JSON.stringify(off)); } catch { /* storage unavailable */ } }, [off]);
  useEffect(() => { try { localStorage.setItem("rf.wallTune", JSON.stringify(wt)); } catch { /* storage unavailable */ } }, [wt]);
  useEffect(() => {
    let gone = false;
    const app = new Application();
    const run = async () => {
      await app.init({ resizeTo: host.current!, background: "#0d0b09", antialias: true, resolution: window.devicePixelRatio || 1, autoDensity: true });
      if (gone) { app.destroy(true); return; }
      host.current!.appendChild(app.canvas);
      const bg = await Assets.load<Texture>(`${A}terrain/city-backgrounds/${terrain}.webp`);
      const W = bg.width, H = bg.height;
      const world = new Container();
      world.sortableChildren = true;
      app.stage.addChild(world);
      const back = new Sprite(bg);
      if (mode === "tiles") {
        // far field only: blurred and dimmed, nothing has to line up with it
        back.filters = [new BlurFilter({ strength: 6 })];
        back.tint = 0x8a8f86;
      }
      world.addChild(back);

      Object.assign(GROUND_VIEW, view);
      const layout = layoutFor(terrain);
      const k = (board: "city" | number) => ((HEX * placeOf(layout, board).scale) / 100) * W;
      const px = (board: "city" | number, p: { x: number; y: number }) => {
        const pl = placeOf(layout, board);
        return { x: (pl.x / 100) * W + p.x * k(board), y: (pl.y / 100) * H + p.y * k(board) };
      };
      const verts = cellHexVertices();
      // Textures drawn much smaller than their file shimmer and look jagged without mipmaps.
      const sprite = async (rel: string) => Assets.load<Texture>(`${A}${rel}`).then((t) => {
        t.source.autoGenerateMipmaps = true;
        t.source.style.scaleMode = "linear";
        t.source.style.mipmapFilter = "linear";
        return t;
      }).catch(() => Texture.EMPTY);
      const [wall, citadel, gold, stone, grain, iron] = await Promise.all([
        Assets.load<Texture>(WALL_SPRITE.wall), sprite("buildings/common/city_hall.png"),
        sprite("terrain/cells_hex/cell_deposit_gold.webp"), sprite("terrain/cells_hex/cell_deposit_stone.webp"),
        sprite("terrain/cells_hex/cell_deposit_grain.webp"), sprite("terrain/cells_hex/cell_deposit_iron.webp"),
      ]);
      const deposit: Record<string, Texture> = { gold, stone, grain, iron };
      void stone;
      // one seamless ground texture for the whole board, mapped in scene space: the hexes only cut it out, so there are no seams
      let tile: Texture = Texture.EMPTY;
      if (mode === "tiles") {
        tile = await Assets.load<Texture>(`/ui/ground/${GROUND[terrain] ?? terrain}.webp`);
        tile.source.addressMode = "repeat";
        tile.source.autoGenerateMipmaps = true;
        tile.source.style.mipmapFilter = "linear";
      }
      const groundFill = { texture: tile, textureSpace: "global" as const, matrix: new Matrix().scale(GROUND_SCALE, GROUND_SCALE) };
      const bld = async (id: string) => sprite(`buildings/common/${id}.png`);

      let hover: Hex | null = null;
      let picked: Hex | null = null;
      type Hex = Graphics & { userData: { poly: number[]; label: string } };
      const paint = (g: Hex, a: number, color = 0xffffff) => { g.clear(); g.poly(g.userData.poly).fill({ color, alpha: a > 0.3 ? 0.18 : 0 }).stroke({ width: 1.5, color: 0xfff4d6, alpha: a }); };

      const boards: { key: "city" | number; count: number }[] = [{ key: "city", count: 51 }, { key: 0, count: 8 }, { key: 1, count: 8 }, { key: 2, count: 8 }, { key: 3, count: 8 }];
      for (const { key, count } of boards) {
        for (const [index, slot] of (key === "city" ? citySlots(count) : cellSlots(count)).entries()) {
          const base = key === "city" ? cityCellPosition(slot) : villageCellPosition(key, index);
          const [ox, oy] = cellOffset(layout, key, index);
          const c = px(key, { x: base.x + ox, y: base.y + oy });
          const poly = verts.flatMap((v) => [c.x + v.x * k(key), c.y + v.y * k(key)]);
          const g = new Graphics() as Hex;
          g.userData = { poly, label: `${key === "city" ? "город" : "посёлок " + (key + 1)} · клетка ${index + 1}` };
          paint(g, mode === "tiles" ? 0.18 : 0.35);
          if (mode === "tiles") {
            // fill the exact hex polygon with the tile, so neighbours meet without gaps; a hair of overscan hides the seam
            const t = new Graphics();
            const grow = 1.012;
            t.poly(verts.flatMap((v) => [c.x + v.x * k(key) * grow, c.y + v.y * k(key) * grow])).fill(groundFill);
            t.zIndex = 0;
            world.addChild(t);
          }
          g.eventMode = "static"; g.cursor = "pointer"; g.zIndex = 1;
          g.hitArea = { contains: (x: number, y: number) => insideHex(poly, x, y) };
          g.on("pointerover", () => { if (g !== picked) paint(g, 0.95); hover = g; setInfo(g.userData.label); });
          g.on("pointerout", () => { if (g !== picked) paint(g, mode === "tiles" ? 0.18 : 0.35); if (hover === g) hover = null; });
          g.on("pointertap", () => { if (picked) paint(picked, mode === "tiles" ? 0.18 : 0.35); picked = g; paint(g, 1, 0xffe27a); });
          world.addChild(g);
          if (key === "city" && DEAD.has(index)) { const r = new Graphics().poly(poly).fill({ color: 0xc02626, alpha: 0.5 }); r.zIndex = 2; world.addChild(r); } // needs terraforming: plain red
          const dep = key === "city" ? MOCK_DEPOSITS[index] : undefined;
          if (dep) { const s = new Sprite(deposit[dep]); s.anchor.set(0.5, 0.75); s.position.set(c.x + spriteOffset("deposit", off)[0] * k(key), c.y + spriteOffset("deposit", off)[1] * k(key)); s.width = 6 * (W / 100) * 0.7 * sp.building; s.scale.y = s.scale.x; s.zIndex = 100 + c.y; world.addChild(s); }
          const id = key === "city" ? MOCK_BUILDINGS[index] : undefined;
          if (id) {
            const t = await bld(id);
            const s = new Sprite(t);
            const o0 = spriteOffset(id, off);
            s.anchor.set(0.5, 1);
            s.position.set(c.x + o0[0] * k(key), c.y + o0[1] * k(key));
            s.scale.set((8 * (W / 100) * 0.7 * sp.building) / t.width);
            s.zIndex = 100 + c.y;
            s.eventMode = "static"; s.cursor = "move";
            // drag a building to set its offset from the cell middle; every cell with this building follows
            s.on("pointerdown", (e) => {
              e.stopPropagation();
              const start = world.toLocal(e.global);
              let cur: [number, number] = o0;
              const move = (m: { global: { x: number; y: number } }) => {
                const p = world.toLocal(m.global);
                cur = [o0[0] + (p.x - start.x) / k(key), o0[1] + (p.y - start.y) / k(key)];
                s.position.set(c.x + cur[0] * k(key), c.y + cur[1] * k(key));
              };
              const up = () => {
                app.stage.off("globalpointermove", move);
                setOff((prev) => ({ ...prev, [id]: [Math.round(cur[0] * 100) / 100, Math.round(cur[1] * 100) / 100] }));
              };
              app.stage.on("globalpointermove", move);
              app.stage.once("pointerup", up);
              app.stage.once("pointerupoutside", up);
            });
            world.addChild(s);
          }
        }
      }
      if (mode === "tiles") {
        // the rim: a cliff face under every boundary edge that looks to the viewer, built from the cell set alone
        const rimLayer = new Container();
        rimLayer.zIndex = -5;
        for (const { key, count } of boards) {
          const centres = (key === "city" ? citySlots(count) : cellSlots(count)).map((slot, i) => (key === "city" ? cityCellPosition(slot) : villageCellPosition(key, i)));
          const cells = centres.map((c) => verts.flatMap((v) => { const q = px(key, { x: c.x + v.x, y: c.y + v.y }); return [q.x, q.y]; }));
          for (const e of boundaryEdges(centres, verts)) {
            if (e.normal.y < -0.35) continue;
            const a = px(key, e.a), b = px(key, e.b);
            const depth = (0.5 + 0.3 * Math.max(0, e.normal.y)) * k(key);
            // a face that would stand under a neighbouring cell (a notch of the patch) is hidden anyway: leave it out
            const mx = (a.x + b.x) / 2, my = (a.y + b.y) / 2 + depth * 0.6;
            if (cells.some((poly) => insideHex(poly, mx, my))) continue;
            const face = new Graphics();
            face.poly([a.x, a.y, b.x, b.y, b.x, b.y + depth, a.x, a.y + depth]).fill({ color: 0x5a5144 });
            face.poly([a.x, a.y + depth * 0.5, b.x, b.y + depth * 0.5, b.x, b.y + depth, a.x, a.y + depth]).fill({ color: 0x2c261e });
            face.moveTo(a.x, a.y).lineTo(b.x, b.y).stroke({ width: 1.2, color: 0xe7e0cc, alpha: 0.55 });
            rimLayer.addChild(face);
          }
        }
        const shadow = new Container();
        shadow.addChild(rimLayer);
        world.addChild(shadow);
      }
      if (mode === "tiles") {
        // the ground of the city hall: four tiles under the sprite, not pickable
        for (const slot of HALL_FOOTPRINT) {
          const c = px("city", cityCellPosition(slot));
          const t = new Graphics();
          t.poly(verts.flatMap((v) => [c.x + v.x * k("city") * 1.012, c.y + v.y * k("city") * 1.012])).fill(groundFill);
          t.zIndex = 0;
          world.addChild(t);
        }
      }
      if (showCentres) {
        for (const { key, count } of boards) {
          for (const [index, slot] of (key === "city" ? citySlots(count) : cellSlots(count)).entries()) {
            const base = key === "city" ? cityCellPosition(slot) : villageCellPosition(key, index);
            const c = px(key, base);
            world.addChild(Object.assign(new Graphics().circle(c.x, c.y, 2.5).fill(0xff3b30), { zIndex: 9000 }));
            const label = new Text({ text: `${key === "city" ? "" : "v" + (key + 1) + ":"}${index + 1}`, style: { fontSize: 10, fill: 0xffffff, stroke: { color: 0x000000, width: 3 } } });
            label.anchor.set(0.5, -0.4); label.position.set(c.x, c.y); label.zIndex = 9000;
            world.addChild(label);
          }
        }
      }
      if (showHall) {
        // the four ground cells of the city hall and the point the sprite is centred on
        for (const slot of HALL_FOOTPRINT) {
          const c = px("city", cityCellPosition(slot));
          const h = new Graphics();
          h.poly(verts.flatMap((v) => [c.x + v.x * k("city"), c.y + v.y * k("city")])).fill({ color: 0xffd23a, alpha: 0.32 }).stroke({ width: 3, color: 0xffd23a });
          h.zIndex = 9000;
          world.addChild(h);
        }
        const o = px("city", { x: 0, y: 0 });
        const dot = new Graphics().circle(o.x, o.y, 5).fill(0xff3b30).stroke({ width: 2, color: 0xffffff });
        dot.zIndex = 9001;
        world.addChild(dot);
      }
      // citadel and wall: depth by the baseline, so a tower in front covers the cell behind it
      const cp = px("city", { x: 0, y: 0 });
      const ct = new Sprite(citadel); ct.anchor.set(0.5, 0.62); ct.position.set(cp.x, cp.y + sp.hallDy * k("city")); ct.scale.set(((11 / 100) * W * 0.7 * sp.hall) / citadel.width); ct.zIndex = 100 + cp.y; world.addChild(ct);
      const edges = cityPerimeter(22);
      const gate = gateEdgeIndex(edges);
      for (const e of edges) {
        const isGate = e.index === gate;
        const tune = tuneFor(e.side, isGate, wt);
        const piece = wallPlacement(e, tune, { gate: isGate, depth: GROUND_VIEW.depth });
        const m = px("city", piece);
        const art = isGate ? await Assets.load<Texture>(WALL_SPRITE.gate.closed) : wall;
        const s = new Sprite(art);
        s.anchor.set(0.5, WALL_SPRITE.anchorY);
        s.position.set(m.x, m.y);
        s.scale.set((piece.width * k("city")) / art.width, (piece.height * k("city")) / art.height);
        s.skew.y = (piece.skewDeg * Math.PI) / 180;
        s.zIndex = 100 + m.y;
        s.tint = isGate ? 0xffffff : (target === e.side || (target === "gate" && isGate)) ? 0xff9a9a : 0xffffff;
        world.addChild(s);
      }

      // camera: drag pans, wheel zooms about the pointer
      const fit = Math.min(app.screen.width / W, app.screen.height / H);
      world.scale.set(fit); world.position.set((app.screen.width - W * fit) / 2, (app.screen.height - H * fit) / 2);
      let drag: { x: number; y: number } | null = null;
      app.stage.eventMode = "static"; app.stage.hitArea = app.screen;
      app.stage.on("pointerdown", (e) => { drag = { x: e.global.x - world.x, y: e.global.y - world.y }; });
      app.stage.on("pointerup", () => { drag = null; });
      app.stage.on("pointerupoutside", () => { drag = null; });
      app.stage.on("pointermove", (e) => { if (drag) world.position.set(e.global.x - drag.x, e.global.y - drag.y); });
      app.canvas.addEventListener("wheel", (e) => {
        e.preventDefault();
        const r = app.canvas.getBoundingClientRect();
        const mx = e.clientX - r.left, my = e.clientY - r.top;
        const f = Math.exp(-e.deltaY * 0.0012);
        const next = Math.min(4, Math.max(fit * 0.5, world.scale.x * f));
        const wx = (mx - world.x) / world.scale.x, wy = (my - world.y) / world.scale.y;
        world.scale.set(next); world.position.set(mx - wx * next, my - wy * next);
      }, { passive: false });
      app.ticker.add(() => setStatsThrottled(app.ticker.FPS, world.children.length));
    };
    let last = 0;
    const setStatsThrottled = (fps: number, n: number) => { const t = performance.now(); if (t - last > 500) { last = t; setStats(`${fps.toFixed(0)} fps · ${n} объектов`); } };
    void run();
    return () => { gone = true; try { app.destroy(true, { children: true }); } catch { /* not initialised yet */ } };
  }, [terrain, mode, sp, showHall, showCentres, off, view, wt, target]);

  return (
    <div style={{ position: "fixed", inset: 0, background: "#0d0b09", color: "#eee", fontFamily: "system-ui" }}>
      <div ref={host} style={{ position: "absolute", inset: 0 }} />
      <div style={{ position: "absolute", left: 12, top: 12, display: "flex", flexWrap: "wrap", maxWidth: "70vw", gap: 10, alignItems: "center", padding: "6px 10px", background: "#000a", borderRadius: 6 }}>
        <strong>Pixi-стенд города</strong>
        <select value={terrain} onChange={(e) => setTerrain(e.target.value)}>{Object.keys(BG).map((t) => <option key={t}>{t}</option>)}</select>
        <select value={mode} onChange={(e) => setMode(e.target.value as "image" | "tiles")}><option value="tiles">земля из плиток</option><option value="image">фон-картинка</option></select>
        {(["building", "hall", "hallDy"] as const).map((key) => (
          <label key={key} style={{ display: "flex", gap: 4, alignItems: "center" }}>{{ building: "здания", hall: "ратуша", hallDy: "ратуша ↕" }[key]}
            <input type="range" min={key === "hallDy" ? -2 : 0.4} max={key === "hallDy" ? 2 : 1.6} step={0.05} value={sp[key]} onChange={(e) => setSp({ ...sp, [key]: Number(e.target.value) })} />
            <code>{sp[key]}</code>
          </label>
        ))}
        <label><input type="checkbox" checked={showCentres} onChange={(e) => setShowCentres(e.target.checked)} /> дебаг клеток</label>
        <label><input type="checkbox" checked={showHall} onChange={(e) => setShowHall(e.target.checked)} /> ячейки ратуши</label>
        <span>{info || "наведите на клетку"}</span><span style={{ opacity: 0.7 }}>{stats}</span>
        <span style={{ opacity: 0.7 }}>колесо — зум, тащить — панорама, клик — выбор; здание тащить — сдвиг от центра клетки</span>
        <code style={{ flexBasis: "100%", userSelect: "all", fontSize: 11 }}>SPRITE_OFFSETS = {JSON.stringify(off)}</code>
      </div>
  
      <div style={{ position: "absolute", left: 12, bottom: 12, display: "grid", gap: 6, padding: "8px 10px", background: "#000b", borderRadius: 6, fontSize: 12, width: 330 }}>
        <strong>Наклон поля</strong>
        {([["rotationDeg", "поворот °", 0, 60, 0.5], ["depth", "сжатие по высоте", 0.4, 1, 0.01]] as const).map(([key, name, min, max, step]) => (
          <label key={key} style={{ display: "grid", gridTemplateColumns: "110px 1fr 44px", gap: 6, alignItems: "center" }}>{name}
            <input type="range" min={min} max={max} step={step} value={view[key]} onChange={(e) => setView({ ...view, [key]: Number(e.target.value) })} /><code>{view[key]}</code></label>
        ))}
        <strong>Забор</strong>
        <select value={String(target)} onChange={(e) => setTarget(e.target.value === "wall" || e.target.value === "gate" ? e.target.value : Number(e.target.value))}>
          <option value="wall">все секции</option><option value="gate">ворота</option>
          {[0, 1, 2, 3, 4, 5].map((n) => <option key={n} value={n}>сторона {n} (красным)</option>)}
        </select>
        {([["dx", "сдвиг →", -1, 1, 0.01], ["dy", "сдвиг ↓", -1, 1, 0.01], ["skew", "наклон °", -25, 25, 0.5], ["width", "ширина ×", 0.5, 2, 0.01], ["height", "высота ×", 0.4, 2, 0.01]] as const).map(([key, name, min, max, step]) => {
          const cur = tuneFor(typeof target === "number" ? target : 0, target === "gate", target === "wall" || typeof target === "number" ? wt : wt)[key as keyof WallTune];
          const shown = target === "wall" ? tuneFor(0, false, { ...wt, sides: {} })[key] : cur;
          const set = (v: number) => setWt(target === "gate" ? { ...wt, gate: { ...wt.gate, [key]: v } } : target === "wall" ? { ...wt, wall: { ...wt.wall, [key]: v } } : { ...wt, sides: { ...wt.sides, [target]: { ...wt.sides[target], [key]: v } } });
          return <label key={key} style={{ display: "grid", gridTemplateColumns: "110px 1fr 44px", gap: 6, alignItems: "center" }}>{name}
            <input type="range" min={min} max={max} step={step} value={shown} onChange={(e) => set(Number(e.target.value))} /><code>{shown}</code></label>;
        })}
        <button onClick={() => setWt({ wall: {}, sides: {}, gate: {} })}>сбросить забор</button>
        <code style={{ fontSize: 10, userSelect: "all", wordBreak: "break-all" }}>WALL_TUNE = {JSON.stringify(wt)}; GROUND_VIEW = {JSON.stringify(view)}</code>
      </div>
    </div>
  );
}

function insideHex(poly: number[], x: number, y: number): boolean {
  let inside = false;
  for (let i = 0, j = poly.length - 2; i < poly.length; j = i, i += 2) {
    const xi = poly[i], yi = poly[i + 1], xj = poly[j], yj = poly[j + 1];
    if (yi > y !== yj > y && x < ((xj - xi) * (y - yi)) / (yj - yi) + xi) inside = !inside;
  }
  return inside;
}
