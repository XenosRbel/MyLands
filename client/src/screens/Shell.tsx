import { useEffect, useState, type ReactNode } from "react";
import { api, get } from "../api/client";
import type { HeroesView } from "../api/types";
import { useGame, type Screen } from "../game/context";
import { canUseWebGL } from "../game/webgl";
import { ResearchSprite } from "../game/ResearchSprite";
import { playGameCue, setGameAudioEnabled } from "../game/audio";
import { Icon, fmt, Loading, ErrorBox, Timer } from "../ui/kit";
import { CityScreen, QueuePanel } from "./City";
import { EconomyScreen } from "./Economy";
import { ResearchScreen } from "./Research";
import { ArmyScreen } from "./Army";
import { MapScreen } from "./Map";
import { MissionsScreen, ReportsScreen, QuestsScreen } from "./Missions";
import { HeroesScreen, MarketScreen, AllianceScreen, MailScreen } from "./Social";
import { ProfileScreen } from "./Profile";
import { Hud } from "./Hud";
import { KingdomMap } from "./KingdomMap";

const icons: Record<Screen, string> = {
  city: "castle", economy: "chart", research: "book", army: "sword", heroes: "star", map: "map", missions: "flag",
  reports: "scroll", market: "scale", alliance: "shield", quests: "star", mail: "mail", profile: "user", settings: "gear",
};
const primary: Screen[] = ["city", "map", "army", "missions"];
const illustratedNav: Partial<Record<Screen, string>> = {
  city: "keep", map: "forest", army: "knight", research: "academy",
  heroes: "marshal", economy: "mint", market: "market",
  alliance: "warhall", profile: "keep",
  missions: "watchtower", reports: "scriptorium",
};


export function Shell() {
  const g = useGame();
  const { t, idx, overview, city, screen, go } = g;
  const [more, setMore] = useState(false);
  const [queuesOpen, setQueuesOpen] = useState(false);
  const [heroClass, setHeroClass] = useState<string | null>(null);
  const [heroLevel, setHeroLevel] = useState<number | null>(null);
  const [clockTime, setClockTime] = useState(() => api.now());
  // fetch the city canvas (Pixi) while the player is still on another screen, so the city does not wait for it
  useEffect(() => { if (canUseWebGL()) void import("./CityBoardCanvas"); }, []);
  useEffect(() => {
    const timer = window.setInterval(() => setClockTime(api.now()), 1000);
    return () => window.clearInterval(timer);
  }, []);
  const clock = new Intl.DateTimeFormat(g.locale === "ru" ? "ru-RU" : "en-GB", {
    hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false,
  }).format(clockTime);
  useEffect(() => {
    let alive = true;
    get<HeroesView>(`/api/v1/worlds/${g.world.id}/heroes`)
      .then((data) => { if (alive) { setHeroClass(data.heroes[0]?.class ?? null); setHeroLevel(data.heroes[0]?.level ?? null); } })
      .catch(() => { if (alive) { setHeroClass(null); setHeroLevel(null); } });
    return () => { alive = false; };
  }, [g.world.id, screen]);

  const [sound, setSound] = useState(() => {
    try { return localStorage.getItem("rf.sound") === "on"; } catch { return false; }
  });
  setGameAudioEnabled(sound);
  const navigate = (s: Screen) => { playGameCue("navigate"); go(s); };
  const specialization = idx.pack.techs
    .filter((tech) => tech.exclusiveGroup === "calling")
    .find((tech) => (overview?.player.techs?.[tech.id] ?? 0) > 0);
  const specializationLevel = specialization ? overview?.player.techs?.[specialization.id] ?? 0 : 0;

  const specializationBonuses = specialization?.effects
    .filter((effect) => effect.type === "modifier" && effect.modifier)
    .map((effect) => {
      const modifier = effect.modifier!;
      return `${modifier.target}: ${modifier.value * specializationLevel > 0 ? "+" : ""}${modifier.value * specializationLevel}${modifier.op === "pct" ? "%" : ""}`;
    }).join("; ") ?? t("chooseSpecialization");
  const resourceItem = (r: (typeof idx.pack.resources)[number]) => {
    const n = city?.resources[r.id] ?? 0;
    const cap = city?.rates.storage[r.id];
    const net = city?.rates.net[r.id] ?? 0;
    const full = cap !== undefined && n >= cap;
    const resourceLabel = `${idx.name(r.id)}: ${fmt(n)}${cap !== undefined ? " / " + fmt(cap) : ""} (${net >= 0 ? "+" : ""}${fmt(net)}${t("perHour")})`;
    return (
      <div key={r.id} data-resource-id={r.id} data-resource-kind={r.kind} role="group"
        className={"resbar-item" + (r.kind === "premium" ? " premium" : "") + (r.kind === "crystal" ? " crystal" : "") + (full ? " full" : "") + (net < 0 ? " neg" : "")}
        title={resourceLabel} aria-label={resourceLabel}>
        <Icon name={idx.icon(r.id) || "star"} size={29} />
        <span className="amt">{fmt(n)}</span>
        <span className="rate">{net >= 0 ? "+" : ""}{fmt(net)}</span>
      </div>
    );
  };
  const regularResources = idx.pack.resources.filter((r) => r.kind !== "premium" && r.kind !== "crystal");
  const specialResources = idx.pack.resources.filter((r) => r.kind === "premium" || r.kind === "crystal");
  const enabled: Screen[] = (idx.pack.ui.screens as Screen[]).filter((s) => s !== "settings");
  const badge = (s: Screen) =>
    s === "reports" ? overview?.unreadReports : s === "quests" ? overview?.questsReady : s === "mail" ? overview?.unreadNotifications : 0;

  let body: ReactNode;
  if (!city) body = g.cityError ? <ErrorBox error={g.cityError} retry={g.refresh} /> : <Loading />;
  else
    body = {
      city: <CityScreen />, economy: <EconomyScreen />, research: <ResearchScreen />, army: <ArmyScreen />, heroes: <HeroesScreen />,
      map: <MapScreen />, missions: <MissionsScreen />, reports: <ReportsScreen />, market: <MarketScreen />, alliance: <AllianceScreen />,
      quests: <QuestsScreen />, mail: <MailScreen />, profile: <ProfileScreen />, settings: <ProfileScreen />,
    }[screen];

  const nextTutorial = overview && city ? <TutorialBar /> : null;

  return (
    <div className={"shell" + ((screen === "city" || screen === "map") && city ? " hud-mode" : "") + (screen === "map" ? " hud-map" : "")}>
      {screen === "city" && <Hud navigate={navigate} />}
      {screen === "map" && city && <KingdomMap navigate={navigate} />}
      <header className="topbar">
        <div className="game-clock" aria-label={t("gameTime")} role="timer">{clock}</div>
        <div className="title">
          <span className="game-title">{idx.title}</span>
          {overview && overview.cities.length > 1 ? (
            <select aria-label="City" value={g.cityId} onChange={(e) => g.setCityId(Number(e.target.value))}>
              {overview.cities.map((c) => (
                <option key={c.id} value={c.id}>{c.name} ({c.x}:{c.y})</option>
              ))}
            </select>
          ) : (
            <span className="city-name">{city?.city.name}</span>
          )}
        </div>
        {city && (
          <div className="resbar" role="group" aria-label="Resources">
            <div className="resbar-group resbar-regular" data-resource-group="regular">
              {regularResources.map(resourceItem)}
            </div>
            {specialResources.length > 0 && (
              <div className="resbar-group resbar-special" data-resource-group="special">
                {specialResources.map(resourceItem)}
              </div>
            )}
            <div className="resbar-item population-counter" title={t("population")}><Icon name="people" size={16} /><span className="amt">{fmt(city.city.population)}</span><span className="rate">/{fmt(city.rates.housing)}</span></div>
          </div>
        )}
        <div className="kingdom-shortcuts">
          <button type="button" className="kingdom-token" onClick={() => navigate("research")}
            title={specialization ? `${idx.name(specialization.id)} (${specializationLevel}): ${specializationBonuses}` : t("chooseSpecialization")}
            aria-label={specialization ? idx.name(specialization.id) : t("chooseSpecialization")}>
            {specialization ?
              <ResearchSprite tech={specialization.id} level={specializationLevel} size={44} className="kingdom-specialization-sprite" /> :
              <Icon name="shield" size={28} />}
            {specializationLevel > 0 && <span className="kingdom-token-level">{specializationLevel}</span>}
            <span className="token-label">{specialization ? idx.name(specialization.id) : t("chooseSpecialization")}</span>
          </button>
          <button type="button" className="kingdom-token hero-token" onClick={() => navigate("heroes")}
            title={t("heroes")} aria-label={t("heroes")}>
            {heroClass && idx.art(heroClass) ?
              <img src={idx.art(heroClass)} alt="" /> :
              <Icon name="user" size={28} />}
            {heroLevel !== null && <span className="kingdom-token-level hero-level">{heroLevel}</span>}
            <span className="token-label">{t("heroes")}</span>
          </button>
        </div>
        <div className="experience-controls">
          <button type="button" className="experience-sound" aria-label={sound ? t("soundOff") : t("soundOn")} title={sound ? t("soundOff") : t("soundOn")} aria-pressed={sound} onClick={() => {
            const next = !sound;
            setSound(next);
            setGameAudioEnabled(next);
            try { localStorage.setItem("rf.sound", next ? "on" : "off"); } catch { /* storage unavailable */ }
            if (next) playGameCue("confirm");
          }}>{sound ? "♫" : "♪"} <span>{sound ? t("soundOn") : t("soundOff")}</span></button>
        <button className="icon-btn bell" aria-label={t("notifications")} onClick={() => navigate("mail")}>
          <Icon name="bell" />
          {!!overview?.unreadNotifications && <span className="badge">{overview.unreadNotifications}</span>}
        </button>
        </div>
      </header>
      <nav className="sidenav" aria-label="Main">
        {enabled.map((s) => (
          <button key={s} className={screen === s ? "on" : ""} onClick={() => navigate(s)} aria-current={screen === s ? "page" : undefined}>
            {illustratedNav[s] && idx.art(illustratedNav[s]) ?
              <img className="sidenav-illustrated-icon" src={idx.art(illustratedNav[s])} alt="" loading="lazy" /> :
              <Icon name={icons[s]} />}
            <span>{t(s as Exclude<Screen, "settings">)}</span>
            {!!badge(s) && <span className="badge">{badge(s)}</span>}
          </button>
        ))}
      </nav>
      <main className="content" id="main">
        {nextTutorial}
        {body}
      </main>
      {city && (
        <aside className={"city-game-rail global-game-rail" + (queuesOpen ? " queues-expanded" : "")}>
          <button type="button" className="global-game-rail-toggle" aria-expanded={queuesOpen}
            aria-controls="global-game-rail-body"
            aria-label={`${t("constructionQueue")}: ${city.queues.build.length}, ${t("research")}: ${city.queues.research.length}, ${t("trainingQueue")}: ${city.queues.train.length}`}
            onClick={() => setQueuesOpen(!queuesOpen)}>
            <Icon name="clock" size={18} /> {t("constructionQueue")}
            <span aria-hidden="true">{city.queues.build.length} · {city.queues.research.length} · {city.queues.train.length}</span>
          </button>
          <div id="global-game-rail-body" className="global-game-rail-body">
            <div className="city-game-rail-title"><Icon name="castle" size={18} /> {t("constructionQueue")}</div>
            <QueuePanel jobs={city.queues.build} title={t("build")} />
            <div className="city-game-rail-title research"><Icon name="book" size={18} /> {t("research")}</div>
            <QueuePanel jobs={city.queues.research} title={t("research")} />
            <div className="city-game-rail-title training"><Icon name="sword" size={18} /> {t("trainingQueue")}</div>
            <QueuePanel jobs={city.queues.train} title={t("train")} />
            <div className="city-game-rail-links">
              <button className="btn small" onClick={() => navigate("economy")}><Icon name="chart" size={17} /> {t("economy")}</button>
              <button className="btn small" onClick={() => navigate("heroes")}><Icon name="user" size={17} /> {t("heroes")}</button>
            </div>
          </div>
        </aside>
      )}
      <nav className="game-dock" aria-label={t("army")}>
        <button type="button" className={"game-dock-globe" + (screen === "map" ? " active" : "")}
          onClick={() => navigate("map")} title={t("map")} aria-label={t("map")}>
          <img src="/ui/world-globe.webp" alt="" draggable={false} />
        </button>
        <div className="game-dock-actions">
          {(["city", "army", "alliance", "market", "reports", "profile"] as Screen[])
            .filter((destination) => enabled.includes(destination))
            .map((destination) => (
              <button key={destination} type="button" className={screen === destination ? "active" : ""}
                aria-current={screen === destination ? "page" : undefined}
                onClick={() => navigate(destination)} title={t(destination as Exclude<Screen, "settings">)}>
                {illustratedNav[destination] && idx.art(illustratedNav[destination]) ?
                  <img className="game-dock-navigation-art" src={idx.art(illustratedNav[destination])} alt="" loading="lazy" /> :
                  <Icon name={icons[destination]} size={23} />}
                <span>{t(destination as Exclude<Screen, "settings">)}</span>
              </button>
            ))}
        </div>
        <div className="game-dock-city">
          <strong>{city?.city.name}</strong>
          <small>{city ? `${city.city.x}:${city.city.y}` : ""}</small>
        </div>
        <div className="game-dock-army">
          {city?.units.slice().sort((a, b) =>
            (city.city.units[b.id] ?? 0) - (city.city.units[a.id] ?? 0)
          ).slice(0, 13).map((view) => (
            <button type="button" key={view.id}
              className={"game-dock-unit" + ((city.city.units[view.id] ?? 0) === 0 ? " inactive" : "")}
              title={`${idx.name(view.id)}: ${fmt(city.city.units[view.id] ?? 0)}`}
              onClick={() => navigate("army")}>
              {idx.art(view.id) ?
                <img src={idx.art(view.id)} alt="" loading="lazy" /> :
                <Icon name="shield" size={23} />}
              <span>{fmt(city.city.units[view.id] ?? 0)}</span>
            </button>
          ))}
        </div>
      </nav>
      <nav className="bottomnav" aria-label="Main">
        {primary.filter((s) => enabled.includes(s)).map((s) => (
          <button key={s} className={screen === s ? "on" : ""} onClick={() => navigate(s)}>
            <Icon name={icons[s]} /> <span>{t(s)}</span>
          </button>
        ))}
        <button className={more ? "on" : ""} onClick={() => setMore(!more)} aria-expanded={more}>
          <Icon name="menu" /> <span>{t("more")}</span>
          {!!(overview && overview.questsReady + overview.unreadReports) && <span className="badge dot" />}
        </button>
      </nav>
      {more && (
        <div className="sheet" onClick={() => setMore(false)}>
          <div className="sheet-body" onClick={(e) => e.stopPropagation()}>
            {enabled.filter((s) => !primary.includes(s)).map((s) => (
              <button key={s} onClick={() => { navigate(s); setMore(false); }}>
                <Icon name={icons[s]} size={22} /> <span>{t(s)}</span>
                {!!badge(s) && <span className="badge">{badge(s)}</span>}
              </button>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}

/** Shows the next tutorial step until the tutorial chain is finished. */
function TutorialBar() {
  const { overview, t, idx, go } = useGame();
  const [hidden, setHidden] = useState(false);
  const prot = overview?.player.protectedUntil;
  const q = idx.pack.quests.find((x: any) => x.tutorial && !(overview?.player.stats?.["tutorial_done." + x.id]));
  if (hidden) return null;
  return (
    <div className="tutorial-bar">
      {prot && Date.parse(prot) > api.now() && (
        <span className="pill"><Icon name="shield" size={14} /> {t("protection")} <Timer until={prot} /></span>
      )}
      {q && overview!.questsReady > 0 && (
        <button className="pill accent" onClick={() => go("quests")}><Icon name="star" size={14} /> {t("quests")}: {overview!.questsReady}</button>
      )}
      <button className="icon-btn small" aria-label={t("close")} onClick={() => setHidden(true)}><Icon name="close" size={14} /></button>
    </div>
  );
}
