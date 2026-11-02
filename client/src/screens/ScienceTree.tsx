import { useEffect, useMemo, useRef, useState } from "react";
import { useGame } from "../game/context";
import { INFO_PANEL, MEDAL, NODE, SCIENCE_MEDALS, SCIENCE_NODES, TREE_H, TREE_W, nodeState, treeEdges } from "../game/science-layout";
import { fmt } from "../ui/kit";
import { kicon } from "./HudFrame";
import "./science-tree.css";

const icon = (name: string) => `/ui/kingdom/sci-${name}.webp`;
const at = (v: number) => `calc(${v} * var(--u))`;

/** The research tree as a modal, laid out like the original window (T-044). Lines and arrows are CSS shapes. */
export function ScienceTree() {
  const g = useGame();
  const { t, overview, city } = g;
  const wrap = useRef<HTMLDivElement>(null);
  const [k, setK] = useState(0.6);
  useEffect(() => {
    const el = wrap.current;
    if (!el) return;
    // the tree is nearly square: it must fit the width of the modal and the height of the window
    const fit = () => setK(Math.max(0.25, Math.min(el.clientWidth / TREE_W, (window.innerHeight - 130) / TREE_H)));
    fit();
    const ro = new ResizeObserver(fit);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  const level = (id: string) => overview?.player.techs?.[id] ?? 0;
  const edges = useMemo(() => treeEdges(), []);
  const rate = city?.rates.net["science"] ?? 0;
  const current = city?.queues.research[0];

  return (
    <div className="sci-wrap" ref={wrap}>
      <div className="sci-tree" style={{ ["--k" as string]: k, width: `${TREE_W * k}px`, height: `${TREE_H * k}px` }}>
        {edges.map((e) => (
          <span key={e.from + ">" + e.to} className="sci-edge" aria-hidden="true">
            {e.segments.map((s, i) => (
              <i key={i} className="sci-line" style={{ left: at(s.x), top: at(s.y), width: at(s.w), height: at(s.h), transform: s.angle ? `rotate(${s.angle}deg)` : undefined }} />
            ))}
            <i className={"sci-arrow " + e.arrow.dir} style={{ left: at(e.arrow.x), top: at(e.arrow.y), transform: e.arrow.angle !== undefined ? `translate(-50%,-50%) rotate(${e.arrow.angle}deg)` : undefined }} />
          </span>
        ))}

        {SCIENCE_NODES.map((n) => {
          const lv = level(n.id);
          const state = nodeState(n, lv, level);
          const label = `${n.name ?? t("research")} — ${t("sciLevel")} ${lv}/${n.max}`;
          return (
            <button key={n.id} type="button" className={"sci-node " + state} title={label} aria-label={label} data-science={n.id}
              style={{ left: at(n.x - NODE / 2), top: at(n.y - NODE / 2), width: at(NODE), height: at(NODE) }}>
              <img className="sci-icon" src={icon(n.icon)} alt="" draggable={false} />
              <span className="sci-badge">{lv}/{n.max}</span>
            </button>
          );
        })}

        <div className="sci-info" style={{ left: at(INFO_PANEL.x), top: at(INFO_PANEL.y), width: at(INFO_PANEL.w), height: at(INFO_PANEL.h) }}>
          <div className="sci-info-main">
            <p>{t("sciSpeed")}</p>
            <div className="sci-speed">
              {kicon("flask", 56)}
              <b>{fmt(rate)}{t("sciPerHour")}</b>
              <span className="sci-hourglass">{kicon("flask", 44)}</span>
            </div>
            <strong className="sci-none">{current ? `${current.item} ${current.level}` : t("sciNone")}</strong>
          </div>
          <div className="sci-slots">
            {[0, 1, 2, 3].map((i) => <span key={i} className="sci-slot">{city?.queues.research[i + 1] && <em>{city.queues.research[i + 1].item}</em>}</span>)}
          </div>
        </div>

        {SCIENCE_MEDALS.map((m) => (
          <button key={m.id} type="button" className="sci-medal" data-science={m.id} title={`${t("research")} 0/${m.max}`} aria-label={`${t("research")} 0/${m.max}`}
            style={{ left: at(m.x - MEDAL / 2), top: at(m.y - MEDAL / 2 - 20), width: at(MEDAL), height: at(MEDAL) }}>
            <img className="sci-medal-ring" src="/ui/kingdom/sci-medal.webp" alt="" draggable={false} />
            <img className="sci-icon" src={icon(m.icon)} alt="" draggable={false} />
            <span className="sci-badge">{level(m.id)}/{m.max}</span>
          </button>
        ))}
      </div>
    </div>
  );
}
