import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { api, get } from "../api/client";
import type { KingdomOverview, MapTile } from "../api/types";
import { useGame, type Screen } from "../game/context";
import { HUD_BUTTONS, resourceGlyph, type HudModal } from "../game/hud-model";
import {
  clampKingdom, fieldActions, fieldNumber, fieldTile, formatCoords, kingdomGeo, kingdomGrid, kingdomOf, moveKingdom,
  type Dir, type FieldAction,
} from "../game/kingdom-model";
import { Icon, Modal, fmt } from "../ui/kit";
import { MissionDialog } from "./Map";
import { MissionsScreen } from "./Missions";
import { ResearchScreen } from "./Research";
import { Compose, MailScreen, RankingsTable } from "./Social";
import "./hud-tokens.css";
import "./kingdom-map.css";

const NUMBERS_KEY = "rf.mapNumbers";
const kicon = (name: string, size = 30) => <img className="km-icon" src={`/ui/kingdom/icon-${name}.webp`} width={size} height={size} alt="" draggable={false} />;
const ACTION_ICON: Record<string, string> = { shop: "chest", science: "flask", map: "castle", mail: "mail", missions: "spyglass" };
function useStoredFlag(key: string, initial: boolean): [boolean, (v: boolean) => void] {
  const [v, setV] = useState(() => { try { const s = localStorage.getItem(key); return s === null ? initial : s === "1"; } catch { return initial; } });
  return [v, (n) => { setV(n); try { localStorage.setItem(key, n ? "1" : "0"); } catch { /* storage unavailable */ } }];
}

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
  const [mission, setMission] = useState<FieldAction | null>(null);
  const [modal, setModal] = useState<HudModal | "letter" | null>(null);
  const [goX, setGoX] = useState(k.kx + 1);
  const [goY, setGoY] = useState(k.ky + 1);
  const grid = kingdomGrid(geo);
  // The window keeps the proportions of the original (2000 x 1080): one design unit is `scale` pixels.
  const [scale, setScale] = useState(() => Math.min(window.innerWidth / 2000, window.innerHeight / 1080));
  useEffect(() => {
    const fit = () => setScale(Math.min(window.innerWidth / 2000, window.innerHeight / 1080));
    window.addEventListener("resize", fit);
    return () => window.removeEventListener("resize", fit);
  }, []);

  const load = useCallback(() => {
    get<MapTile[]>(`/api/v1/worlds/${world.id}/map?x=${k.kx * geo.kw}&y=${k.ky * geo.kh}&w=${geo.kw}&h=${geo.kh}`).then(setTiles, () => undefined);
  }, [world.id, k.kx, k.ky, geo.kw, geo.kh]);
  useEffect(load, [load]);
  useEffect(() => { setGoX(k.kx + 1); setGoY(k.ky + 1); }, [k.kx, k.ky]);

  const byXY = useMemo(() => new Map(tiles.map((tile) => [tile.x + "," + tile.y, tile])), [tiles]);
  const jump = (kx: number, ky: number) => setK(clampKingdom(kx, ky, geo));
  const toMyCity = () => city && jump(kingdomOf(city.city.x, city.city.y, geo).kx, kingdomOf(city.city.x, city.city.y, geo).ky);
  const move = (d: Dir) => setK((c) => moveKingdom(c.kx, c.ky, d, geo));
  const cities = overview?.cities ?? [];
  const nextCity = () => {
    if (!city || cities.length < 2) return;
    const n = cities[(cities.findIndex((c) => c.id === g.cityId) + 1) % cities.length];
    g.setCityId(n.id);
    jump(kingdomOf(n.x, n.y, geo).kx, kingdomOf(n.x, n.y, geo).ky);
  };

  const cityArt = (tile: MapTile) => {
    const rel = tile.race ? idx.pack.theme.raceArt?.[tile.race]?.city_hall?.t1 : undefined;
    return rel ? idx.assetUrl(rel) : idx.art("keep");
  };
  const act = (a: FieldAction) => {
    if (!picked) return;
    if (a === "enter") { navigate("city"); setPicked(null); }
    else if (a === "watch") { setPicked(null); setModal("missions"); }
    else if (a === "letter") setModal("letter");
    else setMission(a);
  };
  const amber = idx.pack.resources.find((r) => r.kind === "premium");
  const clock = new Intl.DateTimeFormat(g.locale === "ru" ? "ru-RU" : "en-GB", { day: "2-digit", month: "short", hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false }).format(api.now());
  const unread = overview?.unreadNotifications ?? 0;
  const labelOf = (id: string) => ({ shop: t("hudShop"), science: t("research"), map: t("city"), mail: t("mail"), missions: t("missions") }[id] ?? id);
  const forumUrl = import.meta.env.VITE_FORUM_URL as string | undefined;
  const wikiUrl = import.meta.env.VITE_WIKI_URL as string | undefined;
  const picks = picked ? idx.terrain(picked.terrain) : undefined;
  const pickedActions = picked ? fieldActions(picked, !!picks?.passable, picked.ownerId === overview?.player.id) : [];

  return (
    <div className="km" data-testid="kingdom-map" style={{ ["--s" as string]: scale }}>
      <header className="hud-top km-top">
        <div className="hud-top-left">
          {[[forumUrl, t("hudForum"), "quill"], [wikiUrl, t("hudWiki"), "book"]].map(([url, label, icon]) => url
            ? <a key={label} className="hud-round" href={url} target="_blank" rel="noopener noreferrer" title={label} aria-label={label}>{kicon(icon!)}</a>
            : <button key={label} type="button" className="hud-round" disabled title={`${label}: ${t("hudNoLink")}`} aria-label={label}>{kicon(icon!)}</button>)}
          <button type="button" className="hud-round" title={t("hudRankings")} aria-label={t("hudRankings")} onClick={() => setModal("rankings")}>{kicon("trophy")}</button>
          <time className="hud-clock" role="timer" aria-label={t("gameTime")}>{clock}</time>
        </div>
        {city && (
          <div className="km-plate" title={`${city.city.name} [${formatCoords(city.city.x, city.city.y, geo)}]`}>
            <strong>{city.city.name}</strong><small>[{formatCoords(city.city.x, city.city.y, geo)}]</small>
            <button type="button" className="km-next" aria-label={t("kmNext")} title={t("kmNext")} disabled={cities.length < 2} onClick={nextCity}>▶</button>
          </div>
        )}
        <div className="hud-top-right">
          {amber && city && <div className="hud-medal" title={idx.name(amber.id)}><Icon name={resourceGlyph(amber.id, idx.icon(amber.id))} size={26} /><b>{fmt(city.resources[amber.id] ?? 0)}</b></div>}
          <button type="button" className={"hud-round" + (numbers ? " on" : "")} aria-pressed={numbers} title={t("kmNumbers")} aria-label={t("kmNumbers")} onClick={() => setNumbers(!numbers)}>{kicon("hash")}</button>
          <button type="button" className="hud-round" title={t("hudSettings")} aria-label={t("hudSettings")} onClick={() => navigate("profile")}><Icon name="gear" size={26} /></button>
          <button type="button" className="hud-round" title={t("hudExit")} aria-label={t("hudExit")} onClick={() => g.leaveWorld()}><Icon name="close" size={26} /></button>
        </div>
      </header>

      <div className="km-stage">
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
                data-field={n} onClick={() => setPicked(tile)}>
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

      <footer className="km-bottom">
        <div className="hud-actions km-actions">
          {HUD_BUTTONS.map((b) => (
            <button key={b.id} type="button" className={"hud-action hud-action-" + b.id} title={labelOf(b.id)} aria-label={labelOf(b.id)}
              onClick={() => (b.action.kind === "modal" ? setModal(b.action.modal) : navigate(b.id === "map" ? "city" : b.action.screen))}>
              {kicon(ACTION_ICON[b.id] ?? "castle", 52)}
              {b.id === "mail" && unread > 0 && <span className="hud-badge">{unread}</span>}
            </button>
          ))}
        </div>
        <WorldMiniMap cols={grid.cols} rows={grid.rows} kx={k.kx} ky={k.ky} onPick={jump} />
        <div className="km-nav">
          <span className="km-nav-title">{t("kmKingdom")}</span>
          <label>X <input type="number" min={1} max={grid.cols} value={goX} onChange={(e) => setGoX(Number(e.target.value))} aria-label="X" /></label>
          <label>Y <input type="number" min={1} max={grid.rows} value={goY} onChange={(e) => setGoY(Number(e.target.value))} aria-label="Y" /></label>
          <button type="button" className="hud-round small" title={t("kmGo")} aria-label={t("kmGo")} onClick={() => jump(goX - 1, goY - 1)}>↵</button>
          <button type="button" className="hud-round small" title={t("kmCenter")} aria-label={t("kmCenter")} onClick={toMyCity}><Icon name="castle" size={18} /></button>
          <div className="km-compass" role="group" aria-label="N S E W">
            {(["N", "W", "E", "S"] as Dir[]).map((d) => <button key={d} type="button" className={"km-dir km-dir-" + d} aria-label={d} onClick={() => move(d)}>{d}</button>)}
          </div>
        </div>
        <button type="button" className="hud-hero" title={t("heroes")} aria-label={t("heroes")} onClick={() => navigate("heroes")}>
          <Icon name="user" size={44} /><small>{t("hudEmptyHero")}</small>
        </button>
      </footer>
      </div>

      {picked && !mission && !modal && (
        <Modal title={picked.cityName ?? `${t("kmField")} ${fieldNumber(picked.x, picked.y, geo)} · ${formatCoords(picked.x, picked.y, geo)}`} onClose={() => setPicked(null)}>
          <div className="km-menu">
            {picked.owner && <p className="muted">{picked.owner}{picked.alliance ? ` [${picked.alliance}]` : ""}{picked.race ? ` · ${idx.name(picked.race)}` : ""}</p>}
            {pickedActions.length === 0 && <p className="muted">{t("impassable")}</p>}
            {pickedActions.map((a) => (
              <button key={a} type="button" className={"btn" + (a === "attack" ? " danger" : " primary")} onClick={() => act(a)}>
                {{ enter: t("kmEnter"), watch: t("kmWatch"), letter: t("kmLetter") }[a as string] ?? (a === "scout" ? (picked.cityId ? t("kmSpy") : t("kmExplore")) : t(("kind_" + a) as never))}
              </button>
            ))}
          </div>
        </Modal>
      )}
      {picked && mission && <MissionDialog kind={mission} tile={picked} onClose={() => setMission(null)} onSent={() => { setMission(null); setPicked(null); load(); }} />}
      {picked && modal === "letter" && picked.owner && <Compose init={{ to: picked.owner, alliance: false }} onClose={() => { setModal(null); setPicked(null); }} />}
      {modal && modal !== "letter" && (
        <Modal title={modal === "rankings" ? t("hudRankings") : modal === "queues" ? t("hudAdvisor") : t(modal)} wide onClose={() => setModal(null)}>
          {modal === "research" && <ResearchScreen />}
          {modal === "mail" && <MailScreen />}
          {modal === "missions" && <MissionsScreen />}
          {modal === "rankings" && <RankingsTable />}
        </Modal>
      )}
    </div>
  );
}
