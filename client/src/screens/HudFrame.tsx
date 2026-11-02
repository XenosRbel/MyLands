import { useEffect, useState, type ReactNode } from "react";
import { api } from "../api/client";
import type { CitySummary } from "../api/types";
import { useGame, type Screen } from "../game/context";
import { HUD_BUTTONS, activeJobs, hudButtonVisible, resourceGlyph, type HudModal } from "../game/hud-model";
import { formatCoords, kingdomGeo } from "../game/kingdom-model";
import { Icon, Modal, fmt } from "../ui/kit";
import { ResearchScreen } from "./Research";
import { MailWindow } from "./MailWindow";
import { MarketWindow } from "./MarketWindow";
import { AdvisorWindow, MissionsWindow } from "./PaperWindows";
import { RankingsTable } from "./Social";
import { ScienceTree } from "./ScienceTree";
import "./hud-tokens.css";
import "./hud-frame.css";

export const kicon = (name: string, size = 30) => <img className="hf-icon" src={`/ui/kingdom/icon-${name}.webp`} width={size} height={size} alt="" draggable={false} />;
const ACTION_ICON: Record<string, string> = { shop: "chest", science: "flask", map: "castle", mail: "mail", missions: "spyglass" };

export interface HudFrameApi { openModal: (modal: HudModal) => void }

interface Props {
  /** The window that wears the frame. On the map the map button leads back to the city. */
  active: "city" | "map";
  navigate: (s: Screen) => void;
  /** Buttons of the window itself, placed before settings and exit (the filter of the city, the numbers of the map). */
  toolRight?: ReactNode;
  /** Called when the arrow of the plate selects another city. */
  onCityChange?: (city: CitySummary) => void;
  testId?: string;
  /** The frame floats over the window below it instead of being the window (the city board). */
  overlay?: boolean;
  /** The plate hangs under the top bar instead of from the top edge. */
  plateBelow?: boolean;
  /** Content of the top bar between the buttons on the left and on the right: resources and population in the city. */
  topCenter?: ReactNode;
  /** Height of the dock above the bottom edge, in design units (the original: 210 in the city, 300 on the map). */
  dockHeight?: number;
  /** The window part of the dock: items positioned with DockItem. */
  dock?: (frame: HudFrameApi) => ReactNode;
  /** The window content in the 2000 x 1080 stage. It gets the way to open the shared modals. */
  children: (frame: HudFrameApi) => ReactNode;
}

/** One item of the dock. x is from the left of the 2000-wide design, b from the bottom edge, all in design units. */
export function DockItem({ x, b, w, h, className, children }: { x: number; b: number; w: number; h?: number; className?: string; children?: ReactNode }) {
  return <div className={"hf-d" + (className ? " " + className : "")} style={{ ["--x" as string]: x, ["--b" as string]: b, ["--w" as string]: w, ["--h" as string]: h }}>{children}</div>;
}

/** One HUD for every window: top bar, city plate, five round actions, hero card and the shared modals. */
export function HudFrame({ active, navigate, toolRight, onCityChange, testId, overlay, plateBelow, topCenter, dockHeight = 210, dock, children }: Props) {
  const g = useGame();
  const { idx, t, city, overview } = g;
  const [modal, setModal] = useState<HudModal | null>(null);
  // The window keeps the proportions of the original (2000 x 1080): one design unit is `scale` pixels.
  const [scale, setScale] = useState(() => Math.min(window.innerWidth / 2000, window.innerHeight / 1080));
  useEffect(() => {
    const fit = () => setScale(Math.min(window.innerWidth / 2000, window.innerHeight / 1080));
    window.addEventListener("resize", fit);
    return () => window.removeEventListener("resize", fit);
  }, []);
  const geo = kingdomGeo(idx.pack as never);
  const cities = overview?.cities ?? [];
  const nextCity = () => {
    if (!city || cities.length < 2) return;
    const n = cities[(cities.findIndex((c) => c.id === g.cityId) + 1) % cities.length];
    g.setCityId(n.id);
    onCityChange?.(n);
  };
  const amber = idx.pack.resources.find((r) => r.kind === "premium");
  const clock = new Intl.DateTimeFormat(g.locale === "ru" ? "ru-RU" : "en-GB", { day: "2-digit", month: "short", hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false }).format(api.now());
  const unread = overview?.unreadNotifications ?? 0;
  const jobs = city ? activeJobs(city.queues) : 0;
  const labelOf = (id: string) => ({ shop: t("hudShop"), science: t("research"), map: active === "map" ? t("city") : t("map"), mail: t("mail"), missions: t("missions") }[id] ?? id);
  const forumUrl = import.meta.env.VITE_FORUM_URL as string | undefined;
  const wikiUrl = import.meta.env.VITE_WIKI_URL as string | undefined;
  const open = (m: HudModal) => setModal(m);
  useEffect(() => {
    const on = (e: Event) => setModal((e as CustomEvent<HudModal>).detail);
    window.addEventListener("rf:modal", on);
    return () => window.removeEventListener("rf:modal", on);
  }, []);
  const enabled = idx.pack.ui.screens as Screen[];

  return (
    <div className={"hf" + (overlay ? " hf--overlay" : "")} data-testid={testId} style={{ ["--s" as string]: scale }}>
      <header className="hud-top">
        <div className="hud-top-left">
          {[[forumUrl, t("hudForum"), "quill"], [wikiUrl, t("hudWiki"), "book"]].map(([url, label, icon]) => url
            ? <a key={label} className="hud-round" href={url} target="_blank" rel="noopener noreferrer" title={label} aria-label={label}>{kicon(icon!)}</a>
            : <button key={label} type="button" className="hud-round" disabled title={`${label}: ${t("hudNoLink")}`} aria-label={label}>{kicon(icon!)}</button>)}
          <button type="button" className="hud-round" title={t("hudRankings")} aria-label={t("hudRankings")} onClick={() => open("rankings")}>{kicon("trophy")}</button>
          <time className="hud-clock" role="timer" aria-label={t("gameTime")}>{clock}</time>
        </div>
        {city && (
          <div className={"hf-plate" + (plateBelow ? " below" : "")} title={`${city.city.name} [${formatCoords(city.city.x, city.city.y, geo)}]`}>
            <strong>{city.city.name}</strong><small>[{formatCoords(city.city.x, city.city.y, geo)}]</small>
            <button type="button" className="hf-next" aria-label={t("kmNext")} title={t("kmNext")} disabled={cities.length < 2} onClick={nextCity}>▶</button>
          </div>
        )}
        {topCenter && <div className="hf-top-center">{topCenter}</div>}
        <div className="hud-top-right">
          {amber && city && <div className="hud-medal" title={idx.name(amber.id)}><Icon name={resourceGlyph(amber.id, idx.icon(amber.id))} size={26} /><b>{fmt(city.resources[amber.id] ?? 0)}</b></div>}
          {toolRight}
          <button type="button" className="hud-round" title={t("hudSettings")} aria-label={t("hudSettings")} onClick={() => navigate("profile")}><Icon name="gear" size={26} /></button>
          <button type="button" className="hud-round" title={t("hudExit")} aria-label={t("hudExit")} onClick={() => g.leaveWorld()}><Icon name="close" size={26} /></button>
        </div>
      </header>

      <div className="hf-stage">{children({ openModal: open })}</div>

      <footer className="hf-dock" style={{ ["--dh" as string]: dockHeight }}>
        <div className="hf-dock-bar" />
        <img className="hf-dock-side left" src="/ui/kingdom/dock-side-left.webp" alt="" draggable={false} />
        <img className="hf-dock-side right" src="/ui/kingdom/dock-side-right.webp" alt="" draggable={false} />
        <div className="hf-dock-inner">
          <DockItem x={190} b={16} w={380} h={175}><img className="hf-fill" src="/ui/kingdom/dock-cluster.webp" alt="" draggable={false} /></DockItem>
          {HUD_BUTTONS.filter((b) => hudButtonVisible(b, enabled)).map((b) => {
            const at = ({ shop: [253, 89, 78], science: [341, 89, 78], map: [428, 89, 78], mail: [298, 24, 64], missions: [408, 24, 64] } as Record<string, number[]>)[b.id] ?? [0, 0, 64];
            return (
              <DockItem key={b.id} x={at[0]} b={at[1]} w={at[2]} h={at[2]}>
                <button type="button" className={"hf-round hf-act-" + b.id} title={labelOf(b.id)} aria-label={labelOf(b.id)}
                  onClick={() => (b.action.kind === "modal" ? open(b.action.modal) : navigate(b.id === "map" && active === "map" ? "city" : b.action.screen))}>
                  {kicon(ACTION_ICON[b.id] ?? "castle", 52)}
                </button>
                {b.id === "mail" && <span className="hf-count">{unread}</span>}
              </DockItem>
            );
          })}
          {dock?.({ openModal: open })}
          <DockItem x={1695} b={5} w={118} h={138}>
            <button type="button" className="hf-hero" title={t("hudAdvisor")} aria-label={`${t("hudAdvisor")}: ${jobs}`} onClick={() => open("queues")}>
              <Icon name="user" size={44} /><small>{t("hudAdvisorShort")}</small>
              <span className="hud-badge">{jobs}</span>
            </button>
          </DockItem>
        </div>
      </footer>

      {modal && (
        <Modal title={modal === "rankings" ? t("hudRankings") : modal === "queues" ? t("hudAdvisor") : modal === "market" ? t("market") : t(modal)} wide className={modal === "market" ? "paper mk-modal" : modal === "missions" || modal === "queues" ? "paper" : modal === "mail" ? "mail" : modal === "research" && !idx.pack.techs.length ? "science" : undefined} onClose={() => setModal(null)}>
          {modal === "research" && (idx.pack.techs.length ? <ResearchScreen /> : <ScienceTree />)}
          {modal === "mail" && <MailWindow />}
          {modal === "missions" && <MissionsWindow onClose={() => setModal(null)} />}
          {modal === "rankings" && <RankingsTable />}
          {modal === "queues" && <AdvisorWindow />}
          {modal === "market" && <MarketWindow onClose={() => setModal(null)} />}
        </Modal>
      )}
    </div>
  );
}
