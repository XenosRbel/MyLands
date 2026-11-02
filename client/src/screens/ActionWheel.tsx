import { createPortal } from "react-dom";
import { useEffect } from "react";
import "./action-wheel.css";

export type WheelPos = "top" | "ul" | "ur" | "ll" | "lr" | "center";
export interface WheelSlot { pos: WheelPos; icon: string; label: string; onClick: () => void; disabled?: boolean }

const W = 520, H = 480;
const AT: Record<WheelPos, [number, number]> = { top: [260, 80], ul: [110, 190], ur: [410, 190], ll: [165, 355], lr: [355, 355], center: [260, 235] };
const POSITIONS = Object.keys(AT) as WheelPos[];

/** The round action menu of a building or a field: six sockets round a gold ring; the empty ones stay dark. */
export function ActionWheel({ x, y, slots, closeLabel, onClose }: { x: number; y: number; slots: WheelSlot[]; closeLabel: string; onClose: () => void }) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);
  const left = Math.min(Math.max(x - W / 2, 0), Math.max(0, window.innerWidth - W));
  const top = Math.min(Math.max(y - H / 2, 0), Math.max(0, window.innerHeight - H));
  return createPortal(
    <div className="aw-overlay" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div className="aw" role="menu" style={{ left, top }}>
        <img className="aw-ring" src="/ui/kingdom/wheel.webp" alt="" draggable={false} />
        {POSITIONS.map((pos) => {
          const s = slots.find((x) => x.pos === pos);
          const [cx, cy] = AT[pos];
          return (
            <button key={pos} type="button" role="menuitem" className={"aw-slot" + (s ? "" : " empty")} style={{ left: cx - 62, top: cy - 62 }}
              disabled={!s || s.disabled} title={s?.label} aria-label={s?.label ?? ""} onClick={s?.onClick}>
              {s && <img src={s.icon} alt="" draggable={false} />}
            </button>
          );
        })}
        <button type="button" className="aw-close" style={{ left: 410, top: 30 }} aria-label={closeLabel} onClick={onClose}>✕</button>
      </div>
    </div>,
    document.body,
  );
}
