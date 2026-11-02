import { useEffect, useMemo, useState } from "react";
import { GROUND_VIEW } from "../game/cell-plan";
import { groundTexture, SPRITE_OFFSETS, SPRITE_SCALE } from "../game/city-layout";
import type { SceneCell, SceneInput } from "../game/city-scene";
import { tuneFor, WALL_TUNE, type WallTune, type WallTuneTable } from "../game/wall-tune";
import { CityBoardCanvas } from "./CityBoardCanvas";

// Developer stand (?tool=city-pixi): the game board on mock data, with panels for the sprite sizes, the wall and the camera.
// It draws the same scene as the game (CityBoardCanvas), so what is tuned here is what the game shows.
const A = "/packs/mylands/assets/";
const BG = ["mountains", "desert", "forest", "steppe", "underground"];
const MOCK_BUILDINGS: Record<number, string> = { 2: "windmill", 5: "warehouse", 9: "market", 12: "mine", 15: "scavenger_camp", 20: "watch_tower", 24: "magic_tower" };
const MOCK_DEPOSITS: Record<number, string> = { 7: "stone", 16: "gold", 30: "grain", 41: "iron" };
const DEAD = new Set([3, 25, 38, 44]);

const cell = (board: SceneCell["board"], index: number): SceneCell => {
  const id = board === "city" ? MOCK_BUILDINGS[index] : undefined;
  const dep = board === "city" ? MOCK_DEPOSITS[index] : undefined;
  const dead = board === "city" && DEAD.has(index);
  return {
    board, index, kind: dead ? "dead" : dep ? "deposit" : "plain", free: !id && !dead,
    buildingId: id, buildingArt: id ? `${A}buildings/common/${id}.png` : undefined,
    depositKind: dep,
    depositArt: dep ? `${A}terrain/cells_hex/cell_deposit_${dep}.webp` : undefined,
    label: `${board === "city" ? "город" : "посёлок " + (board + 1)} · клетка ${index + 1}`,
  };
};

export function CityPixiStand() {
  const [terrain, setTerrain] = useState("mountains");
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
  const [picked, setPicked] = useState<SceneCell | null>(null);

  useEffect(() => { try { localStorage.setItem("rf.spriteOffsets", JSON.stringify(off)); } catch { /* storage unavailable */ } }, [off]);
  useEffect(() => { try { localStorage.setItem("rf.wallTune", JSON.stringify(wt)); } catch { /* storage unavailable */ } }, [wt]);

  const input = useMemo<SceneInput>(() => ({
    terrain, backgroundUrl: `${A}terrain/city-backgrounds/${terrain}.webp`, groundUrl: `/ui/ground/${groundTexture(terrain)}.webp`,
    hallArt: `${A}buildings/common/city_hall.png`,
    city: Array.from({ length: 51 }, (_, i) => cell("city", i)),
    villages: [0, 1, 2, 3].map((v) => ({ index: v, cells: Array.from({ length: 8 }, (_, i) => cell(v, i)) })),
    walledCells: 22, gate: "closed", picked: picked ? { board: picked.board, index: picked.index } : undefined,
    prefs: { grid: true, numbers: false, levels: false }, sprite: sp, offsets: off, wallTune: wt, view,
  }), [terrain, sp, off, wt, view, picked]);

  return (
    <div style={{ position: "fixed", inset: 0, background: "#0d0b09", color: "#eee", fontFamily: "system-ui" }}>
      <CityBoardCanvas input={input} handlers={{ onCell: setPicked, onBuilding: setPicked, onHover: (l) => setInfo(l ?? ""), onOffset: (id, o) => setOff((prev) => ({ ...prev, [id]: o })) }} debug={{ centres: showCentres, hall: showHall, wallTarget: target }} />
      <div style={{ position: "absolute", left: 12, top: 12, display: "flex", flexWrap: "wrap", maxWidth: "70vw", gap: 10, alignItems: "center", padding: "6px 10px", background: "#000a", borderRadius: 6 }}>
        <strong>Pixi-стенд города</strong>
        <select value={terrain} onChange={(e) => setTerrain(e.target.value)}>{BG.map((t) => <option key={t}>{t}</option>)}</select>
        {(["building", "hall", "hallDy"] as const).map((key) => (
          <label key={key} style={{ display: "flex", gap: 4, alignItems: "center" }}>{{ building: "здания", hall: "ратуша", hallDy: "ратуша ↕" }[key]}
            <input type="range" min={key === "hallDy" ? -2 : 0.4} max={key === "hallDy" ? 2 : 1.6} step={0.05} value={sp[key]} onChange={(e) => setSp({ ...sp, [key]: Number(e.target.value) })} />
            <code>{sp[key]}</code>
          </label>
        ))}
        <label><input type="checkbox" checked={showCentres} onChange={(e) => setShowCentres(e.target.checked)} /> дебаг клеток</label>
        <label><input type="checkbox" checked={showHall} onChange={(e) => setShowHall(e.target.checked)} /> ячейки ратуши</label>
        <span>{info || "наведите на клетку"}</span>
        <span style={{ opacity: 0.7 }}>клик — выбор, здание тащить — сдвиг от центра клетки</span>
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
