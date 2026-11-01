import { useState } from "react";
import { command } from "../api/client";
import type { BuildingView, CellView } from "../api/types";
import { cellSlots, fitsCell } from "../game/cell-plan";
import { useGame } from "../game/context";
import { Action, CostList, duration, Icon, Modal, Reqs } from "../ui/kit";
import "./city-plan.css";

// Isometric spacing of the slots, in percent of the stage.
const DX = 5.2;
const DY = 3.3;

/** The walled plan of the city: every cell with its kind. The player picks a free cell and builds on it. */
export function CityPlan({ onOpen }: { onOpen: (b: BuildingView) => void }) {
  const { city, idx, t } = useGame();
  const [picked, setPicked] = useState<number | null>(null);
  if (!city?.plan?.length) return null;
  const layout = idx.pack.params.cityLayout ?? {};
  const citadel = city.buildings.find((b) => b.id === layout.levelBuilding);
  const slots = cellSlots(city.plan.length);
  const cell = picked === null ? null : city.plan[picked];

  const label = (c: CellView): string => {
    if (c.building) return `${idx.name(c.building)}`;
    if (c.reserved) return `${t("cellReserved")}: ${idx.name(c.reserved)}`;
    if (c.kind === "dead") return c.terraformUntil ? t("cellTerraform") : t("cellDead");
    if (c.kind === "deposit") return `${t("cellDeposit")}: ${idx.name(c.deposit ?? "")}`;
    return t("cellFree");
  };
  const onClick = (c: CellView) => {
    if (c.building) {
      const b = city.buildings.find((x) => x.id === c.building);
      if (b) onOpen(b);
    } else if (c.kind !== "dead" && !c.reserved) setPicked(c.index);
  };

  // A building under construction shows its construction stage; a built one shows the tier of its level.
  const cellArt = (c: CellView) =>
    c.building ? idx.art(c.building, city.buildings.find((x) => x.id === c.building)?.level) : c.reserved ? idx.buildArt(c.reserved) : "";

  return (
    <div className="city-plan" role="group" aria-label={t("cityPlan")}>
      <p className="city-plan-hint">{t("pickCell")}</p>
      {citadel && (
        <button type="button" className="city-plan-citadel" title={idx.name(citadel.id)} onClick={() => onOpen(citadel)}>
          {idx.art(citadel.id, citadel.level) ? <img src={idx.art(citadel.id, citadel.level)} alt="" draggable={false} /> : <Icon name="castle" size={44} />}
          <small>{idx.name(citadel.id)}</small>
        </button>
      )}
      {city.plan.map((c, i) => {
        const s = slots[i];
        const free = !c.building && !c.reserved && c.kind !== "dead";
        return (
          <button key={c.index} type="button"
            className={`plan-cell ${c.kind}${c.deposit ? ` deposit-${c.deposit}` : ""}${c.building ? " built" : ""}${c.reserved ? " reserved" : ""}${free ? " free" : ""}${picked === c.index ? " picked" : ""}`}
            style={{ left: `${50 + s.x * DX}%`, top: `${55 + s.y * DY}%` }}
            title={label(c)} aria-label={`${c.index + 1}. ${label(c)}`} aria-pressed={picked === c.index}
            data-cell={c.index} disabled={c.kind === "dead" && !c.building}
            onClick={() => onClick(c)}>
            {cellArt(c) ? <img src={cellArt(c)} alt="" draggable={false} /> : null}
            {c.reserved ? <Icon name="clock" size={16} /> : null}
            {c.kind === "deposit" && !c.building && !c.reserved ? <span className="plan-cell-mark">{idx.name(c.deposit ?? "").slice(0, 2)}</span> : null}
            {c.kind === "dead" && !c.building ? <Icon name="close" size={14} /> : null}
          </button>
        );
      })}
      {cell && <CellBuildModal cell={cell} onClose={() => setPicked(null)} />}
    </div>
  );
}

function blockedText(b: string, t: (k: any) => string): string {
  return ({ resources: t("cost"), requirements: t("requires"), queue_full: t("queue"), race: t("locked"), premium: t("blockedPremium"), crystals: t("blockedCrystals") } as Record<string, string>)[b] ?? b;
}

/** The buildings that fit the picked cell, with the cost and the build button. */
function CellBuildModal({ cell, onClose }: { cell: CellView; onClose: () => void }) {
  const { city, idx, t, refresh, toast } = useGame();
  const layout = idx.pack.params.cityLayout ?? {};
  const options = (city?.buildings ?? []).filter(
    (b) => b.level === 0 && b.targetLevel === 0 && b.id !== layout.levelBuilding && b.next?.blocked !== "race" && fitsCell(b.id, cell, layout.depositBuildings ?? {}));
  const [selected, setSelected] = useState(options[0]?.id ?? "");
  const b = options.find((o) => o.id === selected) ?? options[0];
  return (
    <Modal title={`${t("buildHere")} · ${cell.index + 1}`} onClose={onClose} wide>
      {!b ? <p className="muted">{t("noBuildingForCell")}</p> : (
        <div className="building-catalog-layout">
          <div className="building-catalog-gallery" role="group" aria-label={t("build")}>
            {options.map((o) => (
              <button type="button" key={o.id} className={"building-catalog-choice" + (b.id === o.id ? " active" : "")}
                aria-pressed={b.id === o.id} title={idx.name(o.id)} onClick={() => setSelected(o.id)}>
                {idx.art(o.id) ? <img src={idx.art(o.id)} alt="" loading="lazy" /> : <Icon name="castle" size={38} />}
                <small>{idx.name(o.id)}</small>
              </button>
            ))}
          </div>
          <section className="building-catalog-detail">
            <div className="building-catalog-detail-title"><h3>{idx.name(b.id)}</h3></div>
            <div className="building-catalog-detail-art">
              {idx.art(b.id) ? <img src={idx.art(b.id)} alt="" draggable={false} /> : <Icon name="castle" size={64} />}
            </div>
            <p>{idx.desc(b.id)}</p>
            {b.next && (
              <div className="building-catalog-build">
                <div className="row wrap"><strong>{t("cost")}</strong><CostList cost={b.next.cost} have={city?.resources} /></div>
                {b.next.crystals && Object.keys(b.next.crystals).length > 0 && (
                  <div className="row wrap"><strong>{t("blockedCrystals")}</strong><CostList cost={b.next.crystals} /></div>
                )}
                <div className="row"><Icon name="clock" size={15} /> {duration(b.next.seconds)}</div>
                <Reqs reqs={b.next.unmet} />
                <Action className="primary" disabled={!!b.next.blocked}
                  title={b.next.blocked ? blockedText(b.next.blocked, t) : undefined}
                  run={async () => {
                    await command(`/api/v1/cities/${city!.city.id}/build`, { building: b.id, cell: cell.index });
                    toast(`${idx.name(b.id)} → ${b.next!.level}`, "ok");
                    await refresh();
                    onClose();
                  }}>
                  {t("buildHere")} → {b.next.level}
                </Action>
              </div>
            )}
          </section>
        </div>
      )}
    </Modal>
  );
}
