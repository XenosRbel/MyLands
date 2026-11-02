import { useEffect, useMemo, useRef, useState } from "react";
import { cellHexGeometry, cellSlots, cityCellPosition, citySlots } from "../game/cell-plan";
import { cellKey, DEFAULT_LAYOUT, insidePolygon, layoutFor, placeOf, type TerrainLayout } from "../game/city-layout";
import { villageCellPosition } from "../game/village-layout";

const TERRAINS = ["steppe", "forest", "mountains", "desert", "underground"];
const BOARDS: { key: "city" | number; count: number }[] = [{ key: "city", count: 51 }, { key: 0, count: 8 }, { key: 1, count: 8 }, { key: 2, count: 8 }, { key: 3, count: 8 }];
const HEX_RADIUS_CQW = 3.5;
const STORE = "rf.cityLayoutTool";

type All = Record<string, TerrainLayout>;
const load = (): All => { try { return JSON.parse(localStorage.getItem(STORE) ?? "{}"); } catch { return {}; } };

/** Developer tool: drag whole boards (Shift) or single cells over the scene background, then copy the export into game/city-layout.ts. */
export function CityLayoutTool() {
  const [terrain, setTerrain] = useState("steppe");
  const [all, setAll] = useState<All>(load);
  const [numbers, setNumbers] = useState(true);
  const [text, setText] = useState("");
  const [mode, setMode] = useState<"cells" | "zones">("cells");
  const [zone, setZone] = useState("city");
  const canvas = useRef<HTMLCanvasElement>(null);
  const stage = useRef<HTMLDivElement>(null);
  const layout = layoutFor(terrain, all);
  const geo = useMemo(cellHexGeometry, []);
  const save = (next: TerrainLayout) => {
    const merged = { ...all, [terrain]: next };
    setAll(merged);
    try { localStorage.setItem(STORE, JSON.stringify(merged)); } catch { /* storage unavailable */ }
  };
  const setPlace = (board: "city" | number, patch: Partial<{ x: number; y: number; scale: number }>) => {
    const villages = [...layout.villages];
    if (board === "city") save({ ...layout, city: { ...layout.city, ...patch } });
    else { villages[board] = { ...placeOf(layout, board), ...patch }; save({ ...layout, villages }); }
  };

  const zones = layout.zones ?? {};
  const setZonePoly = (key: string, poly: [number, number][]) => save({ ...layout, zones: { ...zones, [key]: poly } });
  const pct = (e: { clientX: number; clientY: number }): [number, number] => {
    const w = stage.current!.getBoundingClientRect();
    return [round(((e.clientX - w.left) / w.width) * 100), round(((e.clientY - w.top) / w.height) * 100)];
  };
  useEffect(() => {
    const c = canvas.current, st = stage.current;
    if (!c || !st) return;
    c.width = st.clientWidth; c.height = st.clientHeight;
    const g = c.getContext("2d")!;
    g.clearRect(0, 0, c.width, c.height);
    for (const [key, poly] of Object.entries(zones)) {
      if (poly.length < 2) continue;
      g.beginPath();
      poly.forEach(([x, y], i) => (i ? g.lineTo((x / 100) * c.width, (y / 100) * c.height) : g.moveTo((x / 100) * c.width, (y / 100) * c.height)));
      g.closePath();
      g.fillStyle = key === zone ? "#00ff8833" : "#00aaff22";
      g.fill();
      g.strokeStyle = key === zone ? "#00ff88" : "#00aaff";
      g.lineWidth = 2;
      g.stroke();
    }
  });
  const outside = (key: "city" | number, x: number, y: number): boolean => {
    const poly = zones[key === "city" ? "city" : `v${key}`];
    return !!poly && poly.length > 2 && !insidePolygon(x, y, poly);
  };

  const stageRatio = (stage.current?.clientWidth ?? 1) / (stage.current?.clientHeight ?? 1);
  const drag = (e: React.PointerEvent, board: "city" | number, index: number, base: { x: number; y: number }) => {
    e.preventDefault();
    const w = stage.current!.getBoundingClientRect();
    const p = placeOf(layout, board);
    const k = (HEX_RADIUS_CQW * p.scale * w.width) / 100;
    const startX = e.clientX, startY = e.clientY;
    const off = layout.cells?.[cellKey(board, index)] ?? [0, 0];
    const whole = e.shiftKey;
    const move = (m: PointerEvent) => {
      const dx = m.clientX - startX, dy = m.clientY - startY;
      if (whole) setPlace(board, { x: round(p.x + (dx / w.width) * 100), y: round(p.y + (dy / w.height) * 100) });
      else save({ ...layout, cells: { ...layout.cells, [cellKey(board, index)]: [round(off[0] + dx / k), round(off[1] + dy / k)] } });
    };
    const up = () => { window.removeEventListener("pointermove", move); window.removeEventListener("pointerup", up); };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", up);
    void base;
  };
  const exported = JSON.stringify({ [terrain]: layout }, null, 1);

  return (
    <div style={{ padding: 12, color: "#eee", background: "#181410", minHeight: "100vh", fontFamily: "system-ui" }}>
      <div style={{ display: "flex", gap: 12, flexWrap: "wrap", alignItems: "center", marginBottom: 8 }}>
        <strong>Раскладка клеток города</strong>
        <select value={terrain} onChange={(e) => setTerrain(e.target.value)}>{TERRAINS.map((t) => <option key={t}>{t}</option>)}</select>
        <label><input type="checkbox" checked={numbers} onChange={(e) => setNumbers(e.target.checked)} /> номера</label>
        {BOARDS.map(({ key }) => (
          <label key={String(key)}>{key === "city" ? "город" : `посёлок ${(key as number) + 1}`} ×
            <input type="number" step={0.05} style={{ width: 60 }} value={placeOf(layout, key).scale} onChange={(e) => setPlace(key, { scale: Number(e.target.value) || 1 })} />
          </label>
        ))}
        <select value={mode} onChange={(e) => setMode(e.target.value as "cells" | "zones")}><option value="cells">режим: клетки</option><option value="zones">режим: зоны</option></select>
        {mode === "zones" && <select value={zone} onChange={(e) => setZone(e.target.value)}>{["city", "v0", "v1", "v2", "v3"].map((z) => <option key={z}>{z}</option>)}</select>}
        <button onClick={() => save({ ...DEFAULT_LAYOUT })}>сбросить</button>
        <span style={{ opacity: 0.7 }}>клетки: тащить · Shift+тащить — вся плита. Зоны: клик — добавить точку, красные клетки вне зоны</span>
      </div>
      <div ref={stage} style={{ position: "relative", width: "min(100%, 1700px)", containerType: "inline-size", userSelect: "none" }}
        onClick={(e) => { if (mode === "zones" && e.target === e.currentTarget || (mode === "zones" && (e.target as HTMLElement).tagName === "CANVAS")) setZonePoly(zone, [...(zones[zone] ?? []), pct(e)]); }}>
        <img src={`/packs/mylands/assets/terrain/city-backgrounds/${terrain}.webp`} alt="" draggable={false} style={{ width: "100%", display: "block" }} />
        <canvas ref={canvas} style={{ position: "absolute", inset: 0, width: "100%", height: "100%", pointerEvents: mode === "zones" ? "auto" : "none" }} />
        {mode === "zones" && (zones[zone] ?? []).map(([x, y], i) => (
          <div key={i} title="тащить, двойной клик — удалить" style={{ position: "absolute", left: `${x}%`, top: `${y}%`, width: 14, height: 14, margin: -7, borderRadius: 7, background: "#00ff88", border: "2px solid #000", cursor: "move" }}
            onDoubleClick={() => setZonePoly(zone, (zones[zone] ?? []).filter((_, j) => j !== i))}
            onPointerDown={(e) => { e.stopPropagation(); const move = (m: PointerEvent) => setZonePoly(zone, (zones[zone] ?? []).map((q, j) => (j === i ? pct(m) : q))); const up = () => { window.removeEventListener("pointermove", move); window.removeEventListener("pointerup", up); }; window.addEventListener("pointermove", move); window.addEventListener("pointerup", up); }} />
        ))}
        {BOARDS.map(({ key, count }) => {
          const p = placeOf(layout, key);
          const k = HEX_RADIUS_CQW * p.scale;
          return (key === "city" ? citySlots(count) : cellSlots(count)).map((slot, index) => {
            const base = key === "city" ? cityCellPosition(slot) : villageCellPosition(key, index);
            const [ox, oy] = layout.cells?.[cellKey(key, index)] ?? [0, 0];
            return (
              <div key={`${key}:${index}`} onPointerDown={(e) => drag(e, key, index, base)}
                style={{
                  position: "absolute", transform: "translate(-50%, -50%)", cursor: "grab", display: "grid", placeItems: "center",
                  left: `calc(${p.x}% + ${(base.x + ox) * k}cqw)`, top: `calc(${p.y}% + ${(base.y + oy) * k}cqw)`,
                  width: `${geo.width * k}cqw`, height: `${geo.height * k}cqw`, clipPath: geo.clipPath,
                  background: outside(key, p.x + ((base.x + ox) * k * 1), p.y + ((base.y + oy) * k * stageRatio)) ? "#ff333388" : key === "city" ? "#ffe9a455" : "#a4e9ff55", outline: "1px solid #fff", pointerEvents: mode === "cells" ? "auto" : "none", fontSize: 11, fontWeight: 700, color: "#fff", textShadow: "0 0 3px #000",
                }}>{numbers ? index + 1 : ""}</div>
            );
          });
        })}
      </div>
      <p>Экспорт для <code>CITY_LAYOUT</code> в <code>game/city-layout.ts</code>:</p>
      <textarea readOnly value={text || exported} rows={14} style={{ width: "100%", fontFamily: "monospace" }} onFocus={(e) => e.currentTarget.select()} />
      <button onClick={() => setText(JSON.stringify(all, null, 1))}>экспорт всех местностей</button>
    </div>
  );
}

const round = (n: number) => Math.round(n * 100) / 100;
