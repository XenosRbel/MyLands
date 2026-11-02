import { useState } from "react";
import { useGame, type Screen } from "../game/context";
import { ARMY_SLOTS, activeJobs, armySlots, hudResources, myLandsHudRoster, resourceGlyph, unitMatchups, type MyLandsHudUnit } from "../game/hud-model";
import { setCityViewPref, useCityViewPrefs } from "../game/hud-prefs";
import { Icon, fmt } from "../ui/kit";
import { DockItem, HudFrame, kicon } from "./HudFrame";
import "./hud.css";

// The HUD of the city window as in the original (T-040): a top bar, a bottom bar and an advisor card.
// No side menus and no queue panels. Buttons open modals or leave the city.
export function Hud({ navigate }: { navigate: (s: Screen) => void }) {
  const g = useGame();
  const { t, idx, city } = g;
  const [filterOpen, setFilterOpen] = useState(false);
  const [flipped, setFlipped] = useState<string | null>(null);
  const prefs = useCityViewPrefs();
  if (!city) return null;

  const resources = hudResources(idx.pack.resources);
  const jobs = activeJobs(city.queues);
  const myLandsRoster = city.units.length ? [] : myLandsHudRoster(idx.pack.unitDefs ?? [], idx.race);
  const armyRoster: { id: string; rosterDef?: MyLandsHudUnit }[] = city.units.length
    ? city.units.map((unit) => ({ id: unit.id }))
    : myLandsRoster.map((unit) => ({ id: unit.id, rosterDef: unit }));
  const slots = armySlots(armyRoster, (id) => city.city.units[id] ?? 0);

  const topCenter = (
    <>
      <div className="hud-resources" role="group" aria-label="Resources">
          {resources.map((r) => {
            const n = city.resources[r.id] ?? 0;
            const cap = city.rates.storage[r.id];
            const net = city.rates.net[r.id] ?? 0;
            const label = `${idx.name(r.id)}: ${fmt(n)}${cap !== undefined ? " / " + fmt(cap) : ""} (${net >= 0 ? "+" : ""}${fmt(net)}${t("perHour")})`;
            return (
              <span key={r.id} className={"hud-res" + (cap !== undefined && n >= cap ? " full" : "") + (net < 0 ? " neg" : "")}
                data-resource-id={r.id} title={label} aria-label={label}>
                <Icon name={resourceGlyph(r.id, idx.icon(r.id))} size={24} />
                <b>{fmt(n)}</b>
              </span>
            );
          })}
        </div>
      <div className="hud-people" title={t("population")}>
        <Icon name="people" size={24} /><b>{fmt(city.city.population)}</b><small>/{fmt(city.rates.housing)}</small>
      </div>
    </>
  );
  const filter = (
    <div className="hud-filter">
      <button type="button" className="hud-round" title={t("hudFilter")} aria-label={t("hudFilter")} aria-expanded={filterOpen} onClick={() => setFilterOpen(!filterOpen)}><Icon name="eye" size={26} /></button>
      {filterOpen && (
        <div className="hud-popover" role="group" aria-label={t("hudFilter")}>
          {(["levels", "grid", "numbers"] as const).map((k) => (
            <label key={k}><input type="checkbox" checked={prefs[k]} onChange={(e) => setCityViewPref(k, e.target.checked)} /> {t(k === "levels" ? "hudLevels" : k === "grid" ? "hudGrid" : "hudNumbers")}</label>
          ))}
        </div>
      )}
    </div>
  );


  const dock = () => (
    <>
      <DockItem x={780} b={144} w={440} h={64}><img className="hf-fill" src="/ui/kingdom/dock-center.webp" alt="" draggable={false} /></DockItem>
      <DockItem x={595} b={13} w={120} h={145}><div className="hf-crest" title={t("hudCrest")} aria-label={t("hudCrest")}><Icon name="shield" size={44} /></div></DockItem>
      <DockItem x={715} b={13} w={770} h={118}>
          <div className="hud-army hf-army" role="group" aria-label={t("army")} data-slots={ARMY_SLOTS}>
          {slots.map((u, i) => {
            const n = u ? city.city.units[u.id] ?? 0 : 0;
            if (!u) return <span key={"empty" + i} className="hud-slot empty" title={t("hudNoArmy")} />;
            const back = flipped === u.id;
            const def = idx.pack.units.find((p) => p.id === u.id);
            const rosterDef = u.rosterDef;
            const name = def ? idx.name(u.id) : rosterDef?.name ?? idx.name(u.id);
            const matchups = def
              ? unitMatchups(city.units.map((x) => idx.pack.units.find((p) => p.id === x.id)).filter((p): p is NonNullable<typeof p> => !!p), def)
              : { strongVs: [], weakVs: [] };
            return (
              <button type="button" key={u.id} className={"hud-slot" + (n === 0 ? " inactive" : "") + (back ? " flipped" : "")}
                title={`${name}: ${fmt(n)} — ${t("hudFlip")}`} aria-pressed={back} onClick={() => setFlipped(back ? null : u.id)}>
                {back && (def || rosterDef) ? (
                  <span className="hud-slot-back">
                    <b>{name}</b>
                    {def ? (
                      <>
                        <span>{t("attack")}: {fmt(def.attack)}</span>
                        <span>{t("defense")}: {fmt(def.defense)}</span>
                        <span>{t("hp")}: {fmt(def.hp)}</span>
                        <span>{t("carry")}: {fmt(def.carry)}</span>
                        {matchups.strongVs.length > 0 && <span>{t("hudStrong")}: {matchups.strongVs.join(", ")}</span>}
                        {matchups.weakVs.length > 0 && <span>{t("hudWeak")}: {matchups.weakVs.join(", ")}</span>}
                      </>
                    ) : (
                      <>
                        {rosterDef?.attackMin !== undefined && rosterDef.attackMax !== undefined && <span>{t("attack")}: {fmt(rosterDef.attackMin)}–{fmt(rosterDef.attackMax)}</span>}
                        <span>{t("defense")}: {fmt(0)}</span>
                        {rosterDef?.hp !== undefined && <span>{t("hp")}: {fmt(rosterDef.hp)}</span>}
                        {rosterDef?.upkeep !== undefined && <span>{t("upkeep")}: {fmt(rosterDef.upkeep)}</span>}
                      </>
                    )}
                  </span>
                ) : (
                  <>
                    {idx.art(u.id) ? <img src={idx.art(u.id)} alt="" loading="lazy" draggable={false} /> : <Icon name="shield" size={30} />}
                    <span>{fmt(n)}</span>
                  </>
                )}
              </button>
            );
          })}
        </div>
      </DockItem>
      <DockItem x={1490} b={79} w={50} h={47}><button type="button" className="hf-mini-btn" title={t("market")} aria-label={t("market")} onClick={() => navigate("market")}>{kicon("chest", 40)}</button></DockItem>
      <DockItem x={1490} b={19} w={50} h={47}><button type="button" className="hf-mini-btn" title={t("alliance")} aria-label={t("alliance")} onClick={() => navigate("alliance")}><Icon name="people" size={26} /></button></DockItem>
      <DockItem x={1555} b={11} w={110} h={110}><img className="hf-fill" src="/ui/kingdom/dock-socket.webp" alt="" draggable={false} /></DockItem>
    </>
  );

  return (
    <HudFrame active="city" navigate={navigate} testId="hud" overlay plateBelow topCenter={topCenter} toolRight={filter} dockHeight={210} dock={dock}>
      {(frame) => (
        <>
          <div className="hud-tools hf-tools">
            <button type="button" className="hud-round small" disabled title={`${t("hudWorkers")} (${t("hudSoon")})`} aria-label={t("hudWorkers")}><Icon name="gear" size={20} /></button>
            <button type="button" className="hud-round small" disabled title={`${t("hudBuilders")} (${t("hudSoon")})`} aria-label={t("hudBuilders")}><Icon name="castle" size={20} /></button>
          </div>
          <button type="button" className="hud-advisor hf-advisor" onClick={() => frame.openModal("queues")} title={t("hudAdvisor")} aria-label={`${t("hudAdvisor")}: ${jobs}`}>
            <Icon name="user" size={34} />
            <span className="hud-badge">{jobs}</span>
          </button>
        </>
      )}
    </HudFrame>
  );
}
