import { useState } from "react";
import { api } from "../api/client";
import { useGame, type Screen } from "../game/context";
import { ARMY_SLOTS, HUD_BUTTONS, activeJobs, armySlots, hudButtonVisible, hudResources, myLandsHudRoster, resourceGlyph, unitMatchups, type HudAction, type HudModal, type MyLandsHudUnit } from "../game/hud-model";
import { setCityViewPref, useCityViewPrefs } from "../game/hud-prefs";
import { Icon, Modal, fmt } from "../ui/kit";
import { QueuePanel } from "./City";
import { ResearchScreen } from "./Research";
import { MissionsScreen } from "./Missions";
import { MailScreen, RankingsTable } from "./Social";
import "./hud.css";

// The HUD of the city window as in the original (T-040): a top bar, a bottom bar and an advisor card.
// No side menus and no queue panels. Buttons open modals or leave the city.
export function Hud({ navigate }: { navigate: (s: Screen) => void }) {
  const g = useGame();
  const { t, idx, overview, city } = g;
  const [modal, setModal] = useState<HudModal | null>(null);
  const [filterOpen, setFilterOpen] = useState(false);
  const [flipped, setFlipped] = useState<string | null>(null);
  const prefs = useCityViewPrefs();
  const enabled = idx.pack.ui.screens as Screen[];
  const run = (a: HudAction) => (a.kind === "screen" ? navigate(a.screen) : setModal(a.modal));
  if (!city) return null;

  const resources = hudResources(idx.pack.resources);
  const amber = idx.pack.resources.find((r) => r.kind === "premium");
  const forumUrl = import.meta.env.VITE_FORUM_URL as string | undefined;
  const wikiUrl = import.meta.env.VITE_WIKI_URL as string | undefined;
  const jobs = activeJobs(city.queues);
  const myLandsRoster = city.units.length ? [] : myLandsHudRoster(idx.pack.unitDefs ?? [], idx.race);
  const armyRoster: { id: string; rosterDef?: MyLandsHudUnit }[] = city.units.length
    ? city.units.map((unit) => ({ id: unit.id }))
    : myLandsRoster.map((unit) => ({ id: unit.id, rosterDef: unit }));
  const slots = armySlots(armyRoster, (id) => city.city.units[id] ?? 0);
  const clock = new Intl.DateTimeFormat(g.locale === "ru" ? "ru-RU" : "en-GB", {
    day: "2-digit", month: "short", hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false,
  }).format(api.now());
  const unread = overview?.unreadNotifications ?? 0;
  const badgeOf = (id: string) => (id === "mail" ? unread : 0);
  const labelOf = (id: string) => ({ shop: t("hudShop"), science: t("research"), map: t("map"), mail: t("mail"), missions: t("missions") }[id] ?? id);
  const modalTitle = modal === "queues" ? t("hudAdvisor") : modal === "rankings" ? t("hudRankings") : modal ? t(modal) : "";

  return (
    <div className="hud" data-testid="hud">
      <header className="hud-top">
        <div className="hud-top-left">
          <LinkButton url={forumUrl} label={t("hudForum")} noLink={t("hudNoLink")} icon="scroll" />
          <LinkButton url={wikiUrl} label={t("hudWiki")} noLink={t("hudNoLink")} icon="book" />
          <button type="button" className="hud-round" title={t("hudRankings")} aria-label={t("hudRankings")} onClick={() => setModal("rankings")}><Icon name="star" size={26} /></button>
          <time className="hud-clock" role="timer" aria-label={t("gameTime")}>{clock}</time>
        </div>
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
        {amber && (
          <div className="hud-medal" data-resource-id={amber.id} title={idx.name(amber.id)}>
            <Icon name={resourceGlyph(amber.id, idx.icon(amber.id))} size={26} /><b>{fmt(city.resources[amber.id] ?? 0)}</b>
          </div>
        )}
        <div className="hud-top-right">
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
          <button type="button" className="hud-round" title={t("hudSettings")} aria-label={t("hudSettings")} onClick={() => navigate("profile")}><Icon name="gear" size={26} /></button>
          <button type="button" className="hud-round" title={t("hudExit")} aria-label={t("hudExit")} onClick={() => g.leaveWorld()}><Icon name="close" size={26} /></button>
        </div>
      </header>

      <div className="hud-city-plate" title={`${city.city.name} [${city.city.x}:${city.city.y}]`}>
        <strong>{city.city.name}</strong>
        <small>[{city.city.x}:{city.city.y}]</small>
        {overview && overview.cities.length > 1 && (
          <select aria-label="City" value={g.cityId} onChange={(e) => g.setCityId(Number(e.target.value))}>
            {overview.cities.map((c) => <option key={c.id} value={c.id}>{c.name} ({c.x}:{c.y})</option>)}
          </select>
        )}
      </div>

      <div className="hud-tools">
        <button type="button" className="hud-round small" disabled title={`${t("hudWorkers")} (${t("hudSoon")})`} aria-label={t("hudWorkers")}><Icon name="gear" size={20} /></button>
        <button type="button" className="hud-round small" disabled title={`${t("hudBuilders")} (${t("hudSoon")})`} aria-label={t("hudBuilders")}><Icon name="castle" size={20} /></button>
      </div>

      <button type="button" className="hud-advisor" onClick={() => setModal("queues")} title={t("hudAdvisor")} aria-label={`${t("hudAdvisor")}: ${jobs}`}>
        <Icon name="user" size={34} />
        <span className="hud-badge">{jobs}</span>
      </button>

      <footer className="hud-bottom">
        <div className="hud-actions">
          {HUD_BUTTONS.filter((b) => hudButtonVisible(b, enabled)).map((b) => (
            <button key={b.id} type="button" className={"hud-action hud-action-" + b.id} title={labelOf(b.id)} aria-label={labelOf(b.id)} onClick={() => run(b.action)}>
              <Icon name={b.icon} size={38} />
              {badgeOf(b.id) > 0 && <span className="hud-badge">{badgeOf(b.id)}</span>}
            </button>
          ))}
        </div>
        <div className="hud-army" role="group" aria-label={t("army")} data-slots={ARMY_SLOTS}>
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
        <button type="button" className="hud-hero" title={t("heroes")} aria-label={t("heroes")} onClick={() => navigate("heroes")}>
          <Icon name="user" size={44} />
          <small>{t("hudEmptyHero")}</small>
        </button>
      </footer>

      {modal && (
        <Modal title={modalTitle} wide onClose={() => setModal(null)}>
          {modal === "research" && <ResearchScreen />}
          {modal === "mail" && <MailScreen />}
          {modal === "missions" && <MissionsScreen />}
          {modal === "rankings" && <RankingsTable />}
          {modal === "queues" && (
            <div className="hud-queues">
              <h3>{t("constructionQueue")}</h3>
              <QueuePanel jobs={city.queues.build} title={t("build")} />
              <h3>{t("research")}</h3>
              <QueuePanel jobs={city.queues.research} title={t("research")} />
              <h3>{t("trainingQueue")}</h3>
              <QueuePanel jobs={city.queues.train} title={t("train")} />
            </div>
          )}
        </Modal>
      )}
    </div>
  );
}

function LinkButton({ url, label, noLink, icon }: { url?: string; label: string; noLink: string; icon: string }) {
  if (!url) return <button type="button" className="hud-round" disabled title={`${label}: ${noLink}`} aria-label={label}><Icon name={icon} size={26} /></button>;
  return <a className="hud-round" href={url} target="_blank" rel="noopener noreferrer" title={label} aria-label={label}><Icon name={icon} size={26} /></a>;
}
