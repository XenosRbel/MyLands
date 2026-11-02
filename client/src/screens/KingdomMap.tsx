import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { get } from "../api/client";
import type { KingdomOverview, MapTile } from "../api/types";
import { useGame, type Screen } from "../game/context";
import {
  clampKingdom, fieldActions, fieldTile, kingdomGeo, kingdomGrid, kingdomOf, moveKingdom,
  type Dir, type FieldAction,
} from "../game/kingdom-model";
import { Icon } from "../ui/kit";
import { ActionWheel, type WheelPos } from "./ActionWheel";
import { MissionDialog } from "./Map";
import { Compose } from "./Social";
import { DockItem, HudFrame, kicon } from "./HudFrame";
import "./kingdom-map.css";

const NUMBERS_KEY = "rf.mapNumbers";
function useStoredFlag(key: string, initial: boolean): [boolean, (v: boolean) => void] {
  const [v, setV] = useState(() => { try { const s = localStorage.getItem(key); return s === null ? initial : s === "1"; } catch { return initial; } });
  return [v, (n) => { setV(n); try { localStorage.setItem(key, n ? "1" : "0"); } catch { /* storage unavailable */ } }];
}

const WHEEL_POS: Record<FieldAction, WheelPos> = { enter: "top", reinforce: "ul", transport: "ur", attack: "top", scout: "ul", watch: "ur", letter: "lr", settle: "top", occupy: "ur" };
const WHEEL_ICON: Record<FieldAction, string> = { enter: "icon-castle.webp", reinforce: "sci-people.webp", transport: "sci-cart.webp", attack: "sci-sword.webp", scout: "sci-eye.webp", watch: "icon-spyglass.webp", letter: "icon-mail.webp", settle: "sci-house.webp", occupy: "sci-crown.webp" };
const MINI_CELL = 8; // canvas pixels per kingdom: 73 x 22 kingdoms give 584 x 176, the 3.2 : 1 of the original

/** The world as one cell per kingdom: dominant terrain colour, cities as dots, a frame on the kingdom in view. */
function WorldMiniMap({ cols, rows, kx, ky, onPick }: { cols: number; rows: number; kx: number; ky: number; onPick: (kx: number, ky: number) => void }) {
  const { idx, world, t, overview } = useGame();
  const canvas = useRef<HTMLCanvasElement>(null);
  const [ov, setOv] = useState<KingdomOverview>();
  useEffect(() => {
    let alive = true;
    get<KingdomOverview>(`/api/v1/worlds/${world.id}/kingdoms`).then((d) => { if (alive) setOv(d); }, () => undefined);
    return () => { alive = false; };
  }, [world.id]);
  useEffect(() => {
    const c = canvas.current;
    if (!c || !ov) return;
    const ctx = c.getContext("2d")!;
    ctx.clearRect(0, 0, c.width, c.height);
    for (const cell of ov.cells) {
      ctx.fillStyle = idx.terrain(cell.terrain)?.color ?? "#556";
      ctx.fillRect(cell.kx * MINI_CELL, cell.ky * MINI_CELL, MINI_CELL, MINI_CELL);
      if (cell.cities?.length) {
        ctx.fillStyle = cell.cities.some((x) => x.ownerId === overview?.player.id) ? "#fff36b" : "#e24b3b";
        ctx.fillRect(cell.kx * MINI_CELL + 2, cell.ky * MINI_CELL + 2, MINI_CELL - 4, MINI_CELL - 4);
      }
    }
  }, [ov, idx, overview?.player.id]);
  const click = (e: React.MouseEvent) => {
    const r = canvas.current!.getBoundingClientRect();
    onPick(Math.floor(((e.clientX - r.left) / r.width) * cols), Math.floor(((e.clientY - r.top) / r.height) * rows));
  };
  return (
    <div className="km-mini" role="group" aria-label={t("kmMiniMap")}>
      <canvas ref={canvas} width={cols * MINI_CELL} height={rows * MINI_CELL} onClick={click} />
      <span className="km-mini-view" style={{ left: `${(kx / cols) * 100}%`, top: `${(ky / rows) * 100}%`, width: `${100 / cols}%`, height: `${100 / rows}%` }} />
    </div>
  );
}

export function KingdomMap({ navigate }: { navigate: (s: Screen) => void }) {
  const g = useGame();
  const { idx, t, world, city, overview, mapFocus } = g;
  const geo = useMemo(() => kingdomGeo(idx.pack as never), [idx.pack]);
  const start = kingdomOf(mapFocus?.x ?? city?.city.x ?? 0, mapFocus?.y ?? city?.city.y ?? 0, geo);
  const [k, setK] = useState(() => clampKingdom(start.kx, start.ky, geo));
  const [tiles, setTiles] = useState<MapTile[]>([]);
  const [numbers, setNumbers] = useStoredFlag(NUMBERS_KEY, true);
  const [picked, setPicked] = useState<MapTile | null>(null);
  const [pickAt, setPickAt] = useState({ x: 0, y: 0 });
  const [mission, setMission] = useState<FieldAction | null>(null);
  const [letter, setLetter] = useState(false);
  const [goX, setGoX] = useState(k.kx + 1);
  const [goY, setGoY] = useState(k.ky + 1);
  const grid = kingdomGrid(geo);

  const load = useCallback(() => {
    get<MapTile[]>(`/api/v1/worlds/${world.id}/map?x=${k.kx * geo.kw}&y=${k.ky * geo.kh}&w=${geo.kw}&h=${geo.kh}`).then(setTiles, () => undefined);
  }, [world.id, k.kx, k.ky, geo.kw, geo.kh]);
  useEffect(load, [load]);
  useEffect(() => { setGoX(k.kx + 1); setGoY(k.ky + 1); }, [k.kx, k.ky]);

  const byXY = useMemo(() => new Map(tiles.map((tile) => [tile.x + "," + tile.y, tile])), [tiles]);
  const jump = (kx: number, ky: number) => setK(clampKingdom(kx, ky, geo));
  const jumpToTile = (x: number, y: number) => { const c = kingdomOf(x, y, geo); jump(c.kx, c.ky); };
  const move = (d: Dir) => setK((c) => moveKingdom(c.kx, c.ky, d, geo));

  const cityArt = (tile: MapTile) => {
    const rel = tile.race ? idx.pack.theme.raceArt?.[tile.race]?.city_hall?.t1 : undefined;
    return rel ? idx.assetUrl(rel) : idx.art("keep");
  };
  const picks = picked ? idx.terrain(picked.terrain) : undefined;
  const pickedActions = picked ? fieldActions(picked, !!picks?.passable, picked.ownerId === overview?.player.id) : [];

  const dock = () => (
    <>
      <DockItem x={555} b={14} w={890} h={268}>
        <WorldMiniMap cols={grid.cols} rows={grid.rows} kx={k.kx} ky={k.ky} onPick={jump} />
      </DockItem>
      <DockItem x={1460} b={14} w={205} h={268}>
        <div className="km-nav">
          <span className="km-nav-title">{t("kmKingdom")}</span>
          <div className="km-nav-fields">
            <label>X <input type="number" min={1} max={grid.cols} value={goX} onChange={(e) => setGoX(Number(e.target.value))} aria-label="X" /></label>
            <label>Y <input type="number" min={1} max={grid.rows} value={goY} onChange={(e) => setGoY(Number(e.target.value))} aria-label="Y" /></label>
          </div>
          <div className="km-nav-buttons">
            <button type="button" className="hud-round small" title={t("kmGo")} aria-label={t("kmGo")} onClick={() => jump(goX - 1, goY - 1)}>↵</button>
            <button type="button" className="hud-round small" title={t("kmCenter")} aria-label={t("kmCenter")} onClick={() => city && jumpToTile(city.city.x, city.city.y)}><Icon name="castle" size={18} /></button>
          </div>
          <div className="km-compass-box">
            <div className="km-compass" role="group" aria-label="N S E W">
              {(["N", "W", "E", "S"] as Dir[]).map((d) => <button key={d} type="button" className={"km-dir km-dir-" + d} aria-label={d} onClick={() => move(d)}>{d}</button>)}
            </div>
          </div>
        </div>
      </DockItem>
    </>
  );

  return (
    <HudFrame active="map" navigate={navigate} testId="kingdom-map" dockHeight={300} dock={dock} onCityChange={(c) => jumpToTile(c.x, c.y)}
      toolRight={<button type="button" className={"hud-round" + (numbers ? " on" : "")} aria-pressed={numbers} title={t("kmNumbers")} aria-label={t("kmNumbers")} onClick={() => setNumbers(!numbers)}>{kicon("hash")}</button>}>
      {(frame) => {
        const act = (a: FieldAction) => {
          if (!picked) return;
          if (a === "enter") { navigate("city"); setPicked(null); }
          else if (a === "watch") { setPicked(null); frame.openModal("missions"); }
          else if (a === "letter") setLetter(true);
          else setMission(a);
        };
        return (
          <>
            <section className="km-scroll" aria-label={`${t("kmKingdom")} ${k.kx + 1}-${k.ky + 1}`}>
              <div className="km-grid" style={{ ["--kw" as string]: geo.kw, ["--kh" as string]: geo.kh }}>
                {Array.from({ length: geo.kw * geo.kh }, (_, i) => {
                  const n = i + 1;
                  const xy = fieldTile(k.kx, k.ky, n, geo);
                  const tile = xy ? byXY.get(xy.x + "," + xy.y) : undefined;
                  if (!xy || !tile) return <span key={n} className="km-field void" aria-hidden="true" />;
                  const art = idx.art(tile.neutral ?? tile.terrain) || idx.art(tile.terrain);
                  const own = tile.ownerId === overview?.player.id;
                  const ter = idx.terrain(tile.terrain);
                  return (
                    <button key={n} type="button" className={"km-field" + (own ? " own" : "") + (picked?.x === tile.x && picked.y === tile.y ? " picked" : "")}
                      style={{ background: art ? `center / cover url("${idx.art(tile.terrain)}")` : ter?.color }}
                      title={`${t("kmField")} ${n} · ${xy.x}:${xy.y}`} aria-label={`${t("kmField")} ${n}${tile.cityName ? ": " + tile.cityName : ""}`}
                      data-field={n} onClick={(e) => { setPickAt({ x: e.clientX, y: e.clientY }); setPicked(tile); }}>
                      {numbers && <i className="km-no">{n}</i>}
                      {tile.cityId ? (
                        <span className="km-city">
                          <img src={cityArt(tile)} alt="" draggable={false} />
                          <em>{tile.cityName}{tile.cityLevel ? ` [${tile.cityLevel}]` : ""}</em>
                          {tile.owner && tile.owner !== tile.cityName ? <small>{tile.owner}</small> : null}
                        </span>
                      ) : tile.neutral ? (
                        <span className={"km-neutral" + (tile.cleared ? " cleared" : "")}>{idx.art(tile.neutral) ? <img src={idx.art(tile.neutral)} alt="" draggable={false} /> : <b>{tile.neutralLevel}</b>}</span>
                      ) : null}
                    </button>
                  );
                })}
              </div>
            </section>

            {picked && !mission && !letter && (
              <ActionWheel x={pickAt.x} y={pickAt.y} closeLabel={t("close")} onClose={() => setPicked(null)}
                slots={pickedActions.map((a) => ({ pos: WHEEL_POS[a], icon: "/ui/kingdom/" + WHEEL_ICON[a], onClick: () => act(a),
                  label: a === "enter" ? t("kmEnter") : a === "watch" ? t("kmWatch") : a === "letter" ? t("kmLetter") : a === "scout" ? (picked.cityId ? t("kmSpy") : t("kmExplore")) : t(("kind_" + a) as never) }))} />
            )}
            {picked && mission && <MissionDialog kind={mission} tile={picked} onClose={() => setMission(null)} onSent={() => { setMission(null); setPicked(null); load(); }} />}
            {picked && letter && picked.owner && <Compose init={{ to: picked.owner, alliance: false }} onClose={() => { setLetter(false); setPicked(null); }} />}
          </>
        );
      }}
    </HudFrame>
  );
}
