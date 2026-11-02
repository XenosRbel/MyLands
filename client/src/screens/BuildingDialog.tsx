import { command } from "../api/client";
import type { BuildingView } from "../api/types";
import { effectRows } from "../game/building-model";
import { useGame } from "../game/context";
import { Action, CostList, duration, Icon, Modal, Reqs, Res, fmt } from "../ui/kit";
import { blockedLabel } from "./City";
import "./paper-window.css";

/** The upgrade window of the original: level N beside level N+1, cost, time and the buttons. */
export function BuildingDialog({ b, onClose }: { b: BuildingView; onClose: () => void }) {
  const { idx, t, city, refresh, toast } = useGame();
  const def = idx.building(b.id);
  const cur = effectRows(def?.effects ?? [], b.level);
  const nxt = b.next ? effectRows(def?.effects ?? [], b.next.level) : [];
  const label = (r: (typeof cur)[number]) => (r.kind === "housing" ? t("bdHousing") : r.kind === "storage" ? t("bdStorage") : "");
  const cell = (r: (typeof cur)[number]) => r.kind === "produce" ? <Res id={r.resource!} n={r.value} /> : <b>{fmt(r.value)}</b>;
  return (
    <Modal title={`${idx.name(b.id)} [${b.level} ${t("bdLevelShort")}]`} onClose={onClose} className="paper bd">
      <div className="pw bd-body" data-testid="building-dialog">
        <div className="bd-art">{idx.art(b.id, b.level) ? <img src={idx.art(b.id, b.level)} alt="" draggable={false} /> : <Icon name="castle" size={96} />}</div>
        {b.next ? (
          <>
            <div className="bd-compare">
              <div><h4>{t("level")} {b.level}</h4>{cur.map((r, i) => <p key={i}>{label(r)} {cell(r)}{r.kind === "produce" ? <small>{t("perHour")}</small> : null}</p>)}</div>
              <span className="bd-arrow" aria-hidden="true">➜</span>
              <div><h4>{t("level")} {b.next.level}</h4>{nxt.map((r, i) => <p key={i}>{label(r)} {cell(r)}{r.kind === "produce" ? <small>{t("perHour")}</small> : null}</p>)}</div>
            </div>
            <div className="bd-need">
              <h4>{t("bdNeed")}</h4>
              <CostList cost={b.next.cost} have={city?.resources} />
              <p><Icon name="clock" size={15} /> {duration(b.next.seconds)}</p>
              <Reqs reqs={b.next.unmet} />
              {b.next.blocked && b.next.blocked !== "resources" && <p className="bd-error" role="alert">{blockedLabel(b.next.blocked, t)}</p>}
            </div>
          </>
        ) : <p className="pw-empty">{t("maxLevel")}</p>}
        <footer className="bd-buttons">
          <Action className="pw-btn" disabled={!b.next || !!b.next.blocked} title={b.next?.blocked ? blockedLabel(b.next.blocked, t) : undefined}
            run={async () => {
              await command(`/api/v1/cities/${city!.city.id}/build`, { building: b.id });
              toast(`${idx.name(b.id)} → ${b.next!.level}`, "ok");
              await refresh();
              onClose();
            }}>{b.level === 0 ? t("build") : t("upgrade")}</Action>
          <button type="button" className="pw-btn" disabled title={t("mailNoApi")}>{t("bdQueue")}</button>
          <button type="button" className="pw-btn" onClick={onClose}>{t("cancel")}</button>
        </footer>
      </div>
    </Modal>
  );
}
