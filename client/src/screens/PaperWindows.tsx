import { useState } from "react";
import { command, get } from "../api/client";
import type { Mission, Quest } from "../api/types";
import { useGame } from "../game/context";
import { Action, ErrorBox, Loading, Res, Timer, useLoad } from "../ui/kit";
import { QueuePanel } from "./City";
import "./paper-window.css";

/** The missions window of the original: one table, the filter and the counter below. */
export function MissionsWindow({ onClose }: { onClose: () => void }) {
  const { world, t, refresh, go, overview, city } = useGame();
  const [mine, setMine] = useState(true);
  const [cityId, setCityId] = useState(0);
  const ms = useLoad((s) => get<Mission[]>(`/api/v1/worlds/${world.id}/missions`, s), [world.id]);
  if (ms.error) return <ErrorBox error={ms.error} retry={ms.reload} />;
  if (!ms.data) return <Loading />;
  const done = async () => { ms.reload(); await refresh(); };
  const own = ms.data.filter((m) => m.direction === "own");
  const rows = ms.data.filter((m) => (cityId === 0 || m.fromCityId === cityId) && (mine || m.direction !== "own"));
  const cities = overview?.cities ?? (city ? [city.city] : []);
  return (
    <div className="pw" data-testid="missions-window">
      <table className="pw-table">
        <thead><tr><th>{t("mnLeft")}</th><th>{t("mnTarget")}</th><th>{t("mnState")}</th><th>{t("mnArrive")}</th><th>{t("mnReturn")}</th><th>{t("mnFrom")}</th><th>{t("mnTo")}</th></tr></thead>
        <tbody>
          {rows.map((m) => (
            <tr key={m.id} className={m.direction}>
              <td>{m.status === "outbound" ? <Timer until={m.arriveAt} onDone={done} /> : m.status === "returning" && m.returnAt ? <Timer until={m.returnAt} onDone={done} /> : "—"}</td>
              <td>{t(("kind_" + m.kind) as never)}{m.direction !== "own" ? ` · ${m.owner}` : ""}</td>
              <td>{t(m.status === "outbound" ? "outbound" : m.status === "returning" ? "returning" : "stationed")}{m.cargo && Object.keys(m.cargo).length ? <> {Object.entries(m.cargo).map(([r, n]) => <Res key={r} id={r} n={n} />)}</> : null}</td>
              <td>{new Date(m.arriveAt).toLocaleTimeString()}</td>
              <td>{m.returnAt ? new Date(m.returnAt).toLocaleTimeString() : "—"}</td>
              <td>{cities.find((c) => c.id === m.fromCityId)?.name ?? m.fromCityId}</td>
              <td>
                <button type="button" className="pw-link" onClick={() => { go("map", { x: m.targetX, y: m.targetY }); onClose(); }}>{m.targetX}:{m.targetY}</button>
                {m.direction === "own" && (m.status === "outbound" || m.status === "stationed") && (
                  <Action className="small ghost" run={async () => { await command(`/api/v1/worlds/${world.id}/missions/${m.id}/recall`); await done(); }}>{t("recall")}</Action>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {!rows.length && <p className="pw-empty">{t("mnNone")}</p>}
      <footer className="pw-bottom">
        <select value={cityId} onChange={(e) => setCityId(Number(e.target.value))} aria-label={t("mnAllCities")}>
          <option value={0}>{t("mnAllCities")}</option>
          {cities.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
        </select>
        <label><input type="checkbox" checked={mine} onChange={(e) => setMine(e.target.checked)} /> {t("mnShowOwn")}</label>
        <button type="button" className="pw-btn" onClick={onClose}>{t("close")}</button>
        <span className="pw-count">{t("mnTotal")} {own.length} / 10</span>
      </footer>
    </div>
  );
}

/** The advisor window: current and finished tasks, with the work queues beside them. */
export function AdvisorWindow() {
  const { world, t, idx, city, refresh, toast, go } = useGame();
  const [tab, setTab] = useState<"active" | "done" | "queues">("active");
  const qs = useLoad((s) => get<Quest[]>(`/api/v1/worlds/${world.id}/quests`, s), [world.id, city?.serverTime]);
  const list = (qs.data ?? []).filter((q) => (tab === "done" ? q.status === "claimed" : q.status !== "claimed" && q.status !== "locked"));
  return (
    <div className="pw pw-tabbed" data-testid="advisor-window">
      <div className="pw-tabs" role="tablist">
        {([["active", t("advCurrent")], ["done", t("advDone")], ["queues", t("hudAdvisor")]] as const).map(([k, label]) => (
          <button key={k} type="button" role="tab" aria-selected={tab === k} className={tab === k ? "on" : ""} onClick={() => setTab(k)}>{label}</button>
        ))}
      </div>
      <div className="pw-sheet">
        {tab === "queues" ? city && (
          <div className="hud-queues">
            <h3>{t("constructionQueue")}</h3><QueuePanel jobs={city.queues.build} title={t("build")} />
            <h3>{t("research")}</h3><QueuePanel jobs={city.queues.research} title={t("research")} />
            <h3>{t("trainingQueue")}</h3><QueuePanel jobs={city.queues.train} title={t("train")} />
          </div>
        ) : qs.error ? <ErrorBox error={qs.error} retry={qs.reload} /> : !qs.data ? <Loading /> : !list.length ? <p className="pw-empty">{t("advNone")}</p> : list.map((q) => (
          <div key={q.id} className={"pw-quest " + q.status}>
            <div><strong>{idx.name(q.id)}</strong><small>{idx.text(idx.pack.quests.find((x) => x.id === q.id)?.desc)} · {q.progress}/{q.goal}</small></div>
            <span className="pw-rewards">{Object.entries(q.rewards).map(([r, n]) => <Res key={r} id={r} n={n} />)}</span>
            {q.status === "complete" ? (
              <Action className="pw-btn" run={async () => {
                await command(`/api/v1/worlds/${world.id}/quests/${q.id}/claim`, { cityId: city?.city.id ?? 0 });
                toast(t("claimed") + " ✓", "ok");
                qs.reload();
                await refresh();
              }}>{t("advReward")}</Action>
            ) : q.status === "active" && q.screen ? (
              <button type="button" className="pw-btn" onClick={() => go(q.screen as never)}>{t("goTo")}</button>
            ) : null}
          </div>
        ))}
      </div>
    </div>
  );
}
