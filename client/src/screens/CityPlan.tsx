import { lazy, Suspense, useEffect, useState } from "react";
import { api, command } from "../api/client";
import type { BuildingView, CellView, VillageCellView, VillageView } from "../api/types";
import type { SceneCell, SceneInput } from "../game/city-scene";
import { canUseWebGL } from "../game/webgl";
import { cellArtKeys, cellHexGeometry, cityBackgroundArtKey, cityCellPosition, citySlots, GROUND_VIEW } from "../game/cell-plan";
import { cityPerimeter, cityWallCellCount, gateEdgeIndex } from "../game/city-perimeter";
import { useGame } from "../game/context";
import { tuneFor, WALL_SPRITE, wallPlacement, WALL_TUNE } from "../game/wall-tune";
import { villageCellPosition } from "../game/village-layout";
import { cellOffset, depositOffset, DOM_BOTTOM_OFFSET, groundTexture, layoutFor, placeOf, SPRITE_OFFSETS, SPRITE_SCALE, spriteOffset } from "../game/city-layout";
import { useCityViewPrefs } from "../game/hud-prefs";
import { Action, CostList, duration, Icon, Modal, Reqs } from "../ui/kit";
import "./city-plan.css";

// Pixi is loaded only when the board can use it.
const CityBoardCanvas = lazy(() => import("./CityBoardCanvas").then((m) => ({ default: m.CityBoardCanvas })));

const HEX_RADIUS_CQW = 3.5;
const OBJECT_LAYER = 200;

type BoardKey = "city" | number;
type PickedCell = { cityId: number; board: BoardKey; index: number };

/** The city board and the four village boards stand on one scene, as in the original. */
export function CityPlan({ onOpen }: { onOpen: (b: BuildingView) => void }) {
  const { city, cityId, idx, t } = useGame();
  const [picked, setPicked] = useState<PickedCell | null>(null);
  const [hover, setHover] = useState<string | null>(null);
  const { refresh } = useGame();
  // reload the city when the first build job is due, so the dark sprite becomes the finished one
  const nextDue = Math.min(Infinity, ...(city?.queues?.build ?? []).map((j) => Date.parse(j.finishesAt)));
  useEffect(() => {
    if (!Number.isFinite(nextDue)) return;
    const id = setTimeout(() => void refresh(), Math.max(500, nextDue - api.now() + 700));
    return () => clearTimeout(id);
  }, [nextDue, refresh]);
  useEffect(() => { setPicked(null); }, [cityId]);
  if (!city?.plan?.length) return null;

  const prefs = useCityViewPrefs();
  const layout = idx.pack.params.cityLayout ?? {};
  const place = layoutFor(city.terrain);
  const citadel = city.buildings.find((b) => b.id === layout.levelBuilding);
  const hexGeometry = cellHexGeometry();
  const walledCellCount = cityWallCellCount(city.plan.length, citadel?.level, layout.maxByLevel);
  const edges = cityPerimeter(walledCellCount);
  const gateIndex = gateEdgeIndex(edges);
  const boards: { key: BoardKey; cells: (CellView | VillageCellView)[] }[] = [
    { key: "city", cells: city.plan },
    ...(city.villages ?? []).map((v) => ({ key: v.index as BoardKey, cells: v.cells as (CellView | VillageCellView)[] })),
  ];
  const isPicked = (board: BoardKey, index: number) => picked?.cityId === city.city.id && picked.board === board && picked.index === index;
  const selected = picked?.cityId === city.city.id ? boards.find((b) => b.key === picked.board)?.cells.find((cell) => cell.index === picked.index) : undefined;
  const label = (c: CellView | VillageCellView): string => {
    if (c.building) return `${idx.name(c.building)}${"level" in c && c.level ? ` · ${t("level")} ${c.level}` : ""}`;
    if (c.reserved) return `${t("cellReserved")}: ${idx.name(c.reserved)}`;
    if ("kind" in c && c.kind === "dead") return c.terraformUntil ? t("cellTerraform") : t("cellDead");
    if (c.deposit) return `${t("cellDeposit")}: ${idx.name(c.deposit)}`;
    return t("cellFree");
  };
  const art = (c: CellView | VillageCellView) => {
    const kind = "kind" in c ? c.kind : c.deposit ? "deposit" : "plain";
    const keys = cellArtKeys(city.terrain ?? "", { kind, deposit: c.deposit });
    return { terrain: idx.art(keys.terrain), surface: idx.art(keys.surface) };
  };
  const pick = (board: BoardKey, index: number) => setPicked({ cityId: city.city.id, board, index });
  const at = (board: BoardKey) => placeOf(place, board);

  const modals = (
    <>
      {selected && picked?.board === "city" && "kind" in selected && <CellBuildModal key={`${city.city.id}:city:${selected.index}`} cell={selected} onClose={() => setPicked(null)} />}
      {selected && typeof picked?.board === "number" && <VillageCellModal key={`${city.city.id}:${picked.board}:${selected.index}`} village={city.villages!.find((v) => v.index === picked.board)!} cell={selected as VillageCellView} onClose={() => setPicked(null)} />}
    </>
  );

  if (canUseWebGL()) {
    // a cell that holds a reservation is being built; the jobs of one building go to its cells in order
    const jobs = new Map<string, string[]>();
    for (const j of [...(city.queues?.build ?? [])].sort((a, b) => Date.parse(a.finishesAt) - Date.parse(b.finishesAt))) jobs.set(j.item, [...(jobs.get(j.item) ?? []), j.finishesAt]);
    const used = new Map<string, number>();
    const finishOf = (id: string) => { const n = used.get(id) ?? 0; used.set(id, n + 1); return jobs.get(id)?.[n]; };
    const sceneCell = (board: BoardKey, c: CellView | VillageCellView): SceneCell => {
      const kind = "kind" in c ? c.kind : c.deposit ? "deposit" : "plain";
      const buildingId = c.building || c.reserved || undefined;
      const level = "level" in c ? c.level : city.buildings.find((x) => x.id === buildingId)?.level;
      return {
        board, index: c.index, kind, buildingId, reserved: !c.building && !!c.reserved, level, label: label(c),
        buildingArt: c.building ? idx.art(c.building, level) : c.reserved ? idx.buildArt(c.reserved) || idx.art(c.reserved, (level ?? 0) + 1) : undefined, // no construction-site art: the finished sprite, dimmed
        depositArt: kind === "deposit" ? art(c).surface : undefined,
        depositKind: c.deposit,
        free: !c.building && !c.reserved && !("kind" in c && c.kind === "dead"),
        constructing: !c.building && !!c.reserved,
        buildUntil: !c.building && c.reserved ? finishOf(c.reserved) : undefined,
      };
    };
    const cells = boards.flatMap(({ key, cells: list }) => list.map((c) => sceneCell(key, c)));
    const input: SceneInput = {
      terrain: city.terrain ?? "",
      backgroundUrl: idx.art(cityBackgroundArtKey(city.terrain ?? "")) || idx.art(cityBackgroundArtKey("")),
      groundUrl: `/ui/ground/${groundTexture(city.terrain)}.webp`,
      hallArt: citadel ? idx.art(citadel.id, citadel.level) : "",
      city: cells.filter((c) => c.board === "city"),
      villages: (city.villages ?? []).map((v) => ({ index: v.index, cells: cells.filter((c) => c.board === v.index) })),
      walledCells: walledCellCount,
      gate: city.gate?.state,
      picked: picked?.cityId === city.city.id ? { board: picked.board, index: picked.index } : undefined,
      prefs: { grid: prefs.grid, numbers: prefs.numbers, levels: prefs.levels },
      sprite: SPRITE_SCALE,
      offsets: SPRITE_OFFSETS,
      wallTune: WALL_TUNE,
    };
    const open = (c: SceneCell) => { const b = city.buildings.find((x) => x.id === c.buildingId); if (b) onOpen(b); };
    const choose = (c: SceneCell) => {
      if (c.board === "city" && c.buildingId && !c.reserved) open(c);
      else if (c.free || (c.board !== "city" && !c.reserved)) pick(c.board, c.index);
    };
    return (
      <div className="city-plan city-plan-pixi" role="group" aria-label={t("cityPlan")}>
        <p className="city-plan-hint">{hover ?? t("pickCell")}</p>
        <Suspense fallback={null}><CityBoardCanvas input={input} handlers={{ onCell: choose, onBuilding: (c) => (c.board === "city" ? open(c) : pick(c.board, c.index)), onHover: setHover }} /></Suspense>
        <ul className="sr-only" aria-label={t("cityPlan")}>
          {cells.map((c) => <li key={`${c.board}:${c.index}`}><button type="button" onClick={() => choose(c)}>{`${c.board === "city" ? "" : `${t("villageBoard")} ${(c.board as number) + 1} · `}${c.index + 1}. ${c.label}`}</button></li>)}
        </ul>
        {modals}
      </div>
    );
  }

  return (
    <div className={`city-plan${prefs.grid ? "" : " no-grid"}`} role="group" aria-label={t("cityPlan")}>
      <p className="city-plan-hint">{t("pickCell")}</p>
      <div className="city-plan-canvas">
      {citadel && (
        <button type="button" className="city-plan-citadel" style={{ zIndex: OBJECT_LAYER + 1, left: `${place.city.x}%`, top: `${place.city.y}%`, ["--bs" as string]: place.city.scale, ["--hall" as string]: SPRITE_SCALE.hall }} title={idx.name(citadel.id)} onClick={() => onOpen(citadel)}>
          {idx.art(citadel.id, citadel.level) ? <img src={idx.art(citadel.id, citadel.level)} alt="" draggable={false} /> : <Icon name="castle" size={44} />}
          <small>{idx.name(citadel.id)}{prefs.levels ? ` · ${citadel.level}` : ""}</small>
        </button>
      )}
      {edges.map((edge) => {
        const isGate = edge.index === gateIndex && !!city.gate;
        const piece = wallPlacement(edge, tuneFor(edge.side, isGate), { gate: isGate, depth: GROUND_VIEW.depth });
        const artPath = isGate ? WALL_SPRITE.gate[city.gate?.state === "open" ? "open" : "closed"] : piece.kind === "side" ? WALL_SPRITE.side : WALL_SPRITE.wall;
        const k = HEX_RADIUS_CQW * place.city.scale;
        // Shear the baseline while keeping towers upright. Rotating the whole
        // sprite used to turn roofs upside down on the reversed polygon edges.
        return <img key={`perimeter-${edge.index}`}
          className={`city-plan-perimeter${piece.kind === "side" ? " edge-on" : ""}${isGate ? ` gate ${city.gate?.state ?? "closed"}` : ""}`}
          data-edge-side={edge.side}
          data-state={isGate ? city.gate?.state ?? "closed" : undefined}
          src={artPath} alt="" aria-hidden="true" draggable={false}
          style={{
            left: `calc(${place.city.x}% + ${piece.x * k}cqw)`,
            top: `calc(${place.city.y}% + ${piece.y * k}cqw)`,
            width: `${piece.width * k}cqw`,
            height: `${piece.height * k}cqw`,
            zIndex: Math.round(OBJECT_LAYER + 2 + edge.midpoint.y * 10),
            transformOrigin: `50% ${piece.anchorY * 100}%`,
            transform: `translate(-50%, -${piece.anchorY * 100}%) skewY(${piece.skewDeg}deg)`,
          }} />;
      })}
      {boards.map(({ key: board, cells: boardCells }) => {
        const p = at(board);
        const slots = citySlots(Math.max(0, ...boardCells.map((cell) => cell.index + 1)));
        const k = HEX_RADIUS_CQW * p.scale;
        return boardCells.map((c) => {
        const s = slots[c.index];
        const base = board === "city" ? cityCellPosition(s) : villageCellPosition(board, c.index);
        const [ox, oy] = cellOffset(place, board, c.index);
        const position = { x: base.x + ox, y: base.y + oy };
        const free = !c.building && !c.reserved && !("kind" in c && c.kind === "dead");
        const cellKind = "kind" in c ? c.kind : c.deposit ? "deposit" : "plain";
        const cellArt = art(c);
        const buildingId = c.building || c.reserved;
        const building = buildingId ? city.buildings.find((x) => x.id === buildingId) : undefined;
        const buildingLevel = "level" in c ? c.level : building?.level;
        const buildingArt = c.building ? idx.art(c.building, buildingLevel) : c.reserved ? idx.buildArt(c.reserved) : "";
        const positionStyle = {
          left: `calc(${p.x}% + ${position.x * k}cqw)`,
          top: `calc(${p.y}% + ${position.y * k}cqw)`,
          ["--bs" as string]: p.scale,
          ["--sprite" as string]: SPRITE_SCALE.building,
        };
        const depth = Math.round(OBJECT_LAYER + position.y * 10);
        const on = isPicked(board, c.index);
        const [ox0, oy0] = spriteOffset(c.building || c.reserved || "");
        const [sx, sy] = [ox0 + DOM_BOTTOM_OFFSET[0], oy0 + DOM_BOTTOM_OFFSET[1]];
        const [dx, dy] = depositOffset(c.deposit ?? "");
        const depositStyle = { ...positionStyle, left: `calc(${p.x}% + ${(position.x + dx) * k}cqw)`, top: `calc(${p.y}% + ${(position.y + dy) * k}cqw)` };
        const spriteStyle = { ...positionStyle, left: `calc(${p.x}% + ${(position.x + sx) * k}cqw)`, top: `calc(${p.y}% + ${(position.y + sy) * k}cqw)` };
        return (
          <span key={`cell-layer-${board}-${c.index}`} className="city-plan-cell-layer">
          <button type="button"
            className={`plan-cell ${cellKind}${c.deposit ? ` deposit-${c.deposit}` : ""}${c.building ? " built" : ""}${c.reserved ? " reserved" : ""}${free ? " free" : ""}${on ? " picked" : ""}`}
            style={{
              ...positionStyle,
              width: `${hexGeometry.width * k}cqw`,
              height: `${hexGeometry.height * k}cqw`,
              clipPath: hexGeometry.clipPath,
              zIndex: 1,
            }}
            title={label(c)} aria-label={`${c.index + 1}. ${label(c)}`} aria-pressed={on}
            data-cell={c.index} data-board={board} data-terrain={city.terrain ?? ""} disabled={"kind" in c && c.kind === "dead" && !c.building}
            onClick={() => {
              if (board === "city" && c.building) {
                const b = city.buildings.find((x) => x.id === c.building);
                if (b) onOpen(b);
              } else if (free || (board !== "city" && !c.reserved)) pick(board, c.index);
            }}>
            {c.reserved ? <Icon name="clock" size={16} /> : null}
          </button>
          {cellKind === "deposit" && cellArt.surface && !buildingId ? <img className="plan-cell-resource"
            src={cellArt.surface} data-cell={c.index} alt="" aria-hidden="true" draggable={false}
            style={{ ...depositStyle, zIndex: depth + 1 }} /> : null}
          {buildingArt && c.building && building ? <button type="button" className="plan-cell-building-hit"
            style={{ ...spriteStyle, zIndex: depth + 1 }} title={label(c)} aria-label={label(c)}
            onClick={() => board === "city" ? onOpen(building) : pick(board, c.index)}><img className="plan-cell-building" src={buildingArt} alt="" draggable={false} /></button>
            : buildingArt ? <img className="plan-cell-building reserved" src={buildingArt} alt="" aria-hidden="true" draggable={false}
              style={{ ...spriteStyle, zIndex: depth + 1 }} /> : null}
          {prefs.numbers && !c.building ? <span className="plan-cell-no" aria-hidden="true"
            style={{ ...positionStyle, zIndex: depth + 3 }}>{c.index + 1}</span> : null}
          {prefs.levels && c.building && buildingLevel ? <span className="plan-cell-lvl" aria-hidden="true"
            style={{ ...positionStyle, zIndex: depth + 3 }}>{buildingLevel}</span> : null}
          </span>
        );
      });
      })}
      </div>
      {modals}
    </div>
  );
}

function blockedText(b: string, t: (k: any) => string): string {
  return ({ resources: t("cost"), requirements: t("requires"), queue_full: t("queue"), race: t("locked"), premium: t("blockedPremium"), crystals: t("blockedCrystals"), village_tech_required: t("villageTechRequired"), village_hall_level: t("villageHallRequired"), gate_not_open: t("gateMustOpen"), max_level: t("maxLevel") } as Record<string, string>)[b] ?? b;
}

function CellBuildModal({ cell, onClose }: { cell: CellView; onClose: () => void }) {
  const { city, idx, t, refresh, toast } = useGame();
  const [selected, setSelected] = useState(cell.eligibleBuildings[0] ?? "");
  const [submitted, setSubmitted] = useState(false);
  const [refreshFailed, setRefreshFailed] = useState(false);
  const options = cell.eligibleBuildings.map((id) => city?.buildings.find((b) => b.id === id)).filter((b): b is BuildingView => !!b);
  const b = options.find((o) => o.id === selected) ?? options[0];
  const retryRefresh = async () => { if (await refresh()) onClose(); else setRefreshFailed(true); };
  return (
    <Modal title={`${t("buildHere")} · ${cell.index + 1}`} onClose={onClose} wide>
      {!b ? <p className="muted">{t("noBuildingForCell")}</p> : (
        <div className="building-catalog-layout">
          <div className="building-catalog-gallery" role="group" aria-label={t("build")}>
            {options.map((o) => (
              <button type="button" key={o.id} className={b.id === o.id ? "building-catalog-choice active" : "building-catalog-choice"} aria-pressed={b.id === o.id} title={idx.name(o.id)} onClick={() => setSelected(o.id)}>
                {idx.art(o.id) ? <img src={idx.art(o.id)} alt="" loading="lazy" /> : <Icon name="castle" size={38} />}<small>{idx.name(o.id)}</small>
              </button>
            ))}
          </div>
          <section className="building-catalog-detail">
            <h3>{idx.name(b.id)}</h3>
            <div className="building-catalog-detail-art">{idx.art(b.id) ? <img src={idx.art(b.id)} alt="" draggable={false} /> : <Icon name="castle" size={64} />}</div>
            <p>{idx.desc(b.id)}</p>
            {b.next && <div className="building-catalog-build">
              <div className="row wrap"><strong>{t("cost")}</strong><CostList cost={b.next.cost} have={city?.resources} /></div>
              {b.next.crystals && Object.keys(b.next.crystals).length > 0 && <div className="row wrap"><strong>{t("blockedCrystals")}</strong><CostList cost={b.next.crystals} /></div>}
              <div className="row"><Icon name="clock" size={15} /> {duration(b.next.seconds)}</div><Reqs reqs={b.next.unmet} />
              {refreshFailed && <p role="alert" className="muted">{t("refreshFailed")}</p>}
              {submitted ? <Action className="primary" run={retryRefresh}>{t("refreshRetry")}</Action> : <Action className="primary" disabled={!!b.next.blocked}
                title={b.next.blocked ? blockedText(b.next.blocked, t) : undefined}
                run={async () => {
                  await command(`/api/v1/cities/${city!.city.id}/build`, { building: b.id, cell: cell.index });
                  setSubmitted(true);
                  toast(`${idx.name(b.id)} → ${b.next!.level}`, "ok");
                  if (await refresh()) onClose(); else setRefreshFailed(true);
                }}>{t("buildHere")} → {b.next.level}</Action>}
            </div>}
          </section>
        </div>
      )}
    </Modal>
  );
}

function VillageCellModal({ village, cell, onClose }: { village: VillageView; cell: VillageCellView; onClose: () => void }) {
  const { city, idx, t, refresh, toast } = useGame();
  const [selected, setSelected] = useState(cell.options?.[0]?.id ?? "");
  const [submitted, setSubmitted] = useState(false);
  const [refreshFailed, setRefreshFailed] = useState(false);
  const options = cell.options ?? [];
  const option = options.find((x) => x.id === selected) ?? options[0];
  const retryRefresh = async () => { if (await refresh()) onClose(); else setRefreshFailed(true); };
  return <Modal title={`${t("villageBoard")} ${village.index + 1} · ${cell.index + 1}`} onClose={onClose} wide>
    {!option || !option.next ? <p className="muted">{!option ? t("noBuildingForCell") : option.blocked ? blockedText(option.blocked, t) : t("maxLevel")}</p> : <div className="building-catalog-layout">
      <div className="building-catalog-gallery" role="group" aria-label={t("build")}>
        {options.map((o) => <button type="button" key={o.id} className={option.id === o.id ? "building-catalog-choice active" : "building-catalog-choice"} aria-pressed={option.id === o.id} onClick={() => setSelected(o.id)}>
          {idx.art(o.id) ? <img src={idx.art(o.id)} alt="" loading="lazy" /> : <Icon name="castle" size={38} />}<small>{idx.name(o.id)}</small>
        </button>)}
      </div>
      <section className="building-catalog-detail"><h3>{idx.name(option.id)} · {t("level")} {cell.level ?? 0}</h3>
        <div className="building-catalog-detail-art">{idx.art(option.id, cell.level ?? 0) ? <img src={idx.art(option.id, cell.level ?? 0)} alt="" draggable={false} /> : <Icon name="castle" size={64} />}</div>
        <p>{idx.desc(option.id)}</p>
        <div className="building-catalog-build"><div className="row wrap"><strong>{t("cost")}</strong><CostList cost={option.next.cost} have={city?.resources} /></div>
          <div className="row"><Icon name="clock" size={15} /> {duration(option.next.seconds)}</div><Reqs reqs={option.next.unmet} />
          {option.blocked && <p className="muted">{blockedText(option.blocked, t)}</p>}
          {refreshFailed && <p role="alert" className="muted">{t("refreshFailed")}</p>}
          {submitted ? <Action className="primary" run={retryRefresh}>{t("refreshRetry")}</Action> : <Action className="primary" disabled={!!option.blocked || !!option.next.blocked}
            title={option.blocked ? blockedText(option.blocked, t) : option.next.blocked ? blockedText(option.next.blocked, t) : undefined}
            run={async () => {
              await command(`/api/v1/cities/${city!.city.id}/villages/build`, { village: village.index, cell: cell.index, building: option.id });
              setSubmitted(true);
              toast(`${idx.name(option.id)} → ${option.next!.level}`, "ok");
              if (await refresh()) onClose(); else setRefreshFailed(true);
            }}>{t("buildHere")} → {option.next.level}</Action>}
        </div>
      </section>
    </div>}
  </Modal>;
}
