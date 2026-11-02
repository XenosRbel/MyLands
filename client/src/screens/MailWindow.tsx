import { useMemo, useState } from "react";
import { command, get } from "../api/client";
import type { Message, Notification } from "../api/types";
import { useGame } from "../game/context";
import { filterRows, mailRows, mailTime, MAIL_PAGE, pageCount, type MailFilter, type MailRow } from "../game/mail-model";
import { ErrorBox, Loading, useLoad } from "../ui/kit";
import { Compose } from "./Social";
import "./mail-window.css";

type Box = "inbox" | "sent";
const FILTERS: MailFilter[] = ["all", "system", "battle", "personal"];

/** The mail window of the original: contacts on the left, the message list with filters on the right. */
export function MailWindow() {
  const { world, t, refresh, idx, locale: lang } = useGame();
  const [box, setBox] = useState<Box>("inbox");
  const [side, setSide] = useState<"contacts" | "clan" | "blacklist">("contacts");
  const [filter, setFilter] = useState<MailFilter>("all");
  const [page, setPage] = useState(1);
  const [checked, setChecked] = useState<Set<string>>(new Set());
  const [open, setOpen] = useState<string | null>(null);
  const [compose, setCompose] = useState<{ to: string; alliance: boolean } | null>(null);
  const base = `/api/v1/worlds/${world.id}`;
  const ns = useLoad((s) => get<{ items: Notification[]; unread: number }>(`${base}/notifications`, s), [world.id]);
  const ms = useLoad((s) => get<Message[]>(`${base}/messages?box=${box}`, s), [world.id, box]);
  const clan = useLoad((s) => (side === "clan" ? get<Message[]>(`${base}/messages?box=alliance`, s) : Promise.resolve([] as Message[])), [world.id, side]);

  const describe = (n: Notification) => {
    const d = n.data;
    switch (n.kind) {
      case "build_done": return `${idx.name(d.item)} → ${d.level}`;
      case "research_done": return `${t("mailStudied")} ${idx.name(d.item)}`;
      case "train_done": return `${idx.name(d.item)} ×${d.quantity}`;
      case "report": return `${d.kind === "battle" ? t("battle") : t("scout")} (${d.side})`;
      case "incoming_attack": return `${t("incoming")}: ${d.from} → ${d.x}:${d.y}`;
      case "message": return `${t("message")}: ${d.from}`;
      case "mission_returned": return `${t(("kind_" + d.kind) as never)} — ${t("returning")}`;
      default: return n.kind.replace(/_/g, " ");
    }
  };
  const all = useMemo(
    () => mailRows(box === "inbox" ? ns.data?.items ?? [] : [], ms.data ?? [], describe, t("mailGovernor"), box === "inbox"),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [ns.data, ms.data, box, lang],
  );
  const rows = filterRows(all, filter);
  const pages = pageCount(rows.length);
  const cur = Math.min(page, pages);
  const shown = rows.slice((cur - 1) * MAIL_PAGE, cur * MAIL_PAGE);
  const reload = () => { ns.reload(); ms.reload(); };

  const markRead = async (list: MailRow[]) => {
    const notes = list.filter((r) => r.source === "notification" && r.unread);
    if (notes.length) await command(`${base}/notifications/read`, { upTo: Math.max(...notes.map((r) => r.id)) });
    await Promise.all(list.filter((r) => r.source === "message" && r.unread).map((r) => command(`${base}/messages/${r.id}/read`).catch(() => undefined)));
    reload();
    await refresh();
  };
  const toggle = (key: string) => setChecked((c) => { const n = new Set(c); if (n.has(key)) n.delete(key); else n.add(key); return n; });
  const allOn = shown.length > 0 && shown.every((r) => checked.has(r.key));
  const selected = rows.filter((r) => checked.has(r.key));
  const err = ns.error ?? ms.error;

  return (
    <div className="mw" data-testid="mail-window">
      <section className="mw-panel mw-left">
        <div className="mw-tabs" role="tablist">
          {(["contacts", "clan", "blacklist"] as const).map((k) => (
            <button key={k} type="button" role="tab" aria-selected={side === k} className={side === k ? "on" : ""} onClick={() => setSide(k)}>
              {t(({ contacts: "mailContacts", clan: "mailClan", blacklist: "mailBlacklist" } as const)[k])}
            </button>
          ))}
        </div>
        <div className="mw-list mw-contacts">
          {side === "clan" && (clan.data?.length ? clan.data.map((m) => (
            <button key={m.id} type="button" className="mw-contact" onClick={() => setCompose({ to: m.from, alliance: true })}><b>{m.from}</b><small>{m.subject || m.body.slice(0, 40)}</small></button>
          )) : <p className="mw-empty">{clan.data ? t("mailNoClan") : <Loading />}</p>)}
          {side !== "clan" && <p className="mw-empty">{t("mailNoContacts")}</p>}
        </div>
        <footer className="mw-foot"><span>{t("mailContactsCount")} 0/30</span></footer>
      </section>

      <section className="mw-panel mw-right">
        <div className="mw-tabs" role="tablist">
          {([["inbox", t("inbox")], ["sent", t("sent")]] as [Box, string][]).map(([k, label]) => (
            <button key={k} type="button" role="tab" aria-selected={box === k} className={box === k ? "on" : ""} onClick={() => { setBox(k); setPage(1); setChecked(new Set()); setOpen(null); }}>{label}</button>
          ))}
          <button type="button" role="tab" aria-selected="false" disabled title={t("mailNoApi")}>{t("mailArchive")}</button>
        </div>
        <div className="mw-bar">
          {FILTERS.map((f) => (
            <button key={f} type="button" className={"mw-chip" + (filter === f ? " on" : "")} aria-pressed={filter === f} onClick={() => { setFilter(f); setPage(1); }}>{t(("mailF_" + f) as never)}</button>
          ))}
          <span className="mw-gap" />
          <button type="button" className="mw-chip" disabled={!selected.some((r) => r.unread)} onClick={() => markRead(selected)}>{t("mailRead")}</button>
          <label className="mw-all"><input type="checkbox" checked={allOn} onChange={() => setChecked(allOn ? new Set() : new Set(shown.map((r) => r.key)))} /> {t("mailAll")}</label>
        </div>
        <div className="mw-list" aria-live="polite">
          {err ? <ErrorBox error={err} retry={reload} /> : !ns.data && !ms.data ? <Loading /> : shown.length === 0 ? <p className="mw-empty">{t("mailEmpty")}</p> : shown.map((r) => (
            <div key={r.key} className={"mw-row" + (r.unread ? " unread" : "") + (open === r.key ? " open" : "")}>
              <button type="button" className="mw-main" onClick={() => { setOpen(open === r.key ? null : r.key); if (r.unread) markRead([r]); }}>
                <i className={"mw-kind " + r.filter} aria-hidden="true" />
                <span className="mw-from">{box === "sent" ? `→ ${r.sender}` : r.sender}</span>
                <span className="mw-subj">{r.subject || "—"}</span>
                <time>{mailTime(r.createdAt, new Date(), lang)}</time>
              </button>
              <input type="checkbox" aria-label={r.subject} checked={checked.has(r.key)} onChange={() => toggle(r.key)} />
              {open === r.key && r.body && <p className="mw-body">{r.body}</p>}
            </div>
          ))}
        </div>
        <footer className="mw-foot">
          <button type="button" className="mw-btn" onClick={() => setCompose({ to: "", alliance: false })}>{t("mailNew")}</button>
          <button type="button" className="mw-btn" disabled title={t("mailNoApi")}>{t("mailAdmin")}</button>
          <nav className="mw-pages" aria-label="pages">
            <button type="button" disabled={cur <= 1} onClick={() => setPage(1)}>«</button>
            <button type="button" disabled={cur <= 1} onClick={() => setPage(cur - 1)}>‹</button>
            <b>{cur}</b>
            <button type="button" disabled={cur >= pages} onClick={() => setPage(cur + 1)}>›</button>
            <button type="button" disabled={cur >= pages} onClick={() => setPage(pages)}>»</button>
          </nav>
        </footer>
      </section>
      {compose && <Compose init={compose} onClose={() => { setCompose(null); reload(); }} />}
    </div>
  );
}
