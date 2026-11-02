import { useState } from "react";
import { useGame, type Screen } from "../game/context";
import { ARMY_SLOTS, armySlots, categoryMatchups, hudResources, myLandsHudRoster, populationStats, resourceGlyph, type MyLandsHudUnit } from "../game/hud-model";
import { setCityViewPref, useCityViewPrefs } from "../game/hud-prefs";
import { Icon, fmt } from "../ui/kit";
import { DockItem, HudFrame, kicon, type HudFrameApi } from "./HudFrame";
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
  const myLandsRoster = city.units.length ? [] : myLandsHudRoster(idx.pack.unitDefs ?? [], idx.race);
  const armyRoster: { id: string; rosterDef?: MyLandsHudUnit }[] = city.units.length
    ? city.units.map((unit) => ({ id: unit.id }))
    : myLandsRoster.map((unit) => ({ id: unit.id, rosterDef: unit }));
  const slots = armySlots(armyRoster, (id) => city.city.units[id] ?? 0);

  const pop = populationStats(city.city.population, city.rates);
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
      <div className="hud-pop" role="group" aria-label={t("population")}>
        {([
          ["total", "sci-people", pop.total, t("population"), `${t("housing")}: ${fmt(pop.housing)}`],
          ["idle", "sci-house", pop.idle, t("idle"), `${t("popIdleHint")}: ${fmt(pop.idle)}`],
          ["busy", "sci-shovel", pop.employed, t("popBusy"), `${t("popFreeJobs")}: ${fmt(pop.freeJobs)}`],
        ] as const).map(([k, icon, n, title, hint]) => (
          <span key={k} className={"hud-pop-item " + k} tabIndex={0} aria-label={`${title}: ${fmt(n)}. ${hint}`}>
            <img src={`/ui/kingdom/${icon}.webp`} alt="" draggable={false} /><b>{fmt(n)}</b>
            <span className="hud-pop-tip" role="tooltip"><strong>{title}</strong><span>{hint}</span></span>
          </span>
        ))}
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


  const dock = (frame: HudFrameApi) => (
    <>
      <DockItem x={595} b={13} w={120} h={145}><button type="button" className="hf-crest" title={t("heroes")} aria-label={t("heroes")} onClick={() => navigate("heroes")}><Icon name="user" size={44} /><small>{t("hudEmptyHero")}</small></button></DockItem>
      <DockItem x={715} b={13} w={770} h={118}>
          <div className="hud-army hf-army" role="group" aria-label={t("army")} data-slots={ARMY_SLOTS}>
            {slots.map((u) => {
              const n = city.city.units[u.id] ?? 0;
              const flippedNow = flipped === u.id;
              const def = idx.pack.units.find((p) => p.id === u.id);
              const rosterDef = u.rosterDef;
              const name = def ? idx.name(u.id) : rosterDef?.name ?? idx.name(u.id);
              const category = rosterDef?.category ?? def?.class ?? "";
              const rules = categoryMatchups(category);
              const catName = (c: string) => t(("cat_" + c) as never);
              return (
                <button type="button" key={u.id} className={"hud-slot" + (n === 0 ? " inactive" : "") + (flippedNow ? " flipped" : "")}
                  title={`${name}: ${fmt(n)} — ${t("hudFlip")}`} aria-pressed={flippedNow} onClick={() => setFlipped(flippedNow ? null : u.id)}>
                  <span className="hud-slot-inner">
                    <span className="hud-slot-face front">
                      {idx.art(u.id) ? <img src={idx.art(u.id)} alt="" loading="lazy" draggable={false} /> : <Icon name="shield" size={30} />}
                      <span className="hud-slot-count">{fmt(n)}</span>
                    </span>
                    <span className="hud-slot-face back">
                      <b>{name}</b>
                      {category && <em>{catName(category)}</em>}
                      <span>{t("hp")}: {fmt(def?.hp ?? rosterDef?.hp ?? 0)}</span>
                      <span>{t("attack")}: {def ? fmt(def.attack) : rosterDef?.attackMin !== undefined ? `${fmt(rosterDef.attackMin)}–${fmt(rosterDef.attackMax ?? rosterDef.attackMin)}` : "—"}</span>
                      {def && <span>{t("defense")}: {fmt(def.defense)}</span>}
                      {(def?.carry ?? 0) > 0 && <span>{t("carry")}: {fmt(def!.carry)}</span>}
                      {(def?.upkeep ?? rosterDef?.upkeep) !== undefined && <span>{t("upkeep")}: {(def?.upkeep ?? rosterDef?.upkeep) as number}</span>}
                      {rules.strong.length > 0 && <span className="good">{t("hudStrong")}: {rules.strong.map(catName).join(", ")}</span>}
                      {rules.weak.length > 0 && <span className="bad">{t("hudWeak")}: {rules.weak.map(catName).join(", ")}</span>}
                      {rules.note && <span className="note">{t(("note_" + rules.note) as never)}</span>}
                    </span>
                  </span>
                </button>
              );
            })}
          </div>
      </DockItem>
      <DockItem x={1490} b={79} w={50} h={47}><button type="button" className="hf-mini-btn" title={t("market")} aria-label={t("market")} onClick={() => frame.openModal("market")}>{kicon("chest", 40)}</button></DockItem>
      <DockItem x={1490} b={19} w={50} h={47}><button type="button" className="hf-mini-btn" title={t("alliance")} aria-label={t("alliance")} onClick={() => navigate("alliance")}><Icon name="people" size={26} /></button></DockItem>
      <DockItem x={1555} b={11} w={110} h={110}><img className="hf-fill" src="/ui/kingdom/dock-socket.webp" alt="" draggable={false} /></DockItem>
    </>
  );

  return (
    <HudFrame active="city" navigate={navigate} testId="hud" overlay plateBelow topCenter={topCenter} toolRight={filter} dockHeight={210} dock={dock}>
      {() => (
        <>
          <div className="hud-tools hf-tools">
            <button type="button" className="hud-round small" disabled title={`${t("hudWorkers")} (${t("hudSoon")})`} aria-label={t("hudWorkers")}><Icon name="gear" size={20} /></button>
            <button type="button" className="hud-round small" disabled title={`${t("hudBuilders")} (${t("hudSoon")})`} aria-label={t("hudBuilders")}><Icon name="castle" size={20} /></button>
          </div>
        </>
      )}
    </HudFrame>
  );
}
