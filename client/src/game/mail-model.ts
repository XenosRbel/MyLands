import type { Message, Notification } from "../api/types";

export type MailFilter = "all" | "system" | "battle" | "personal";
export interface MailRow {
  key: string;
  source: "notification" | "message";
  id: number;
  filter: Exclude<MailFilter, "all">;
  sender: string;
  subject: string;
  body: string;
  createdAt: string;
  unread: boolean;
  fromId?: number;
}

const BATTLE_KINDS = new Set(["report", "incoming_attack", "mission_returned"]);

/** Notifications and messages as one list, newest first. `describe` turns a notification into text. */
export function mailRows(ns: Notification[], ms: Message[], describe: (n: Notification) => string, system: string, unreadMessages: boolean): MailRow[] {
  const rows: MailRow[] = [
    ...ns.map((n): MailRow => ({
      key: "n" + n.id, source: "notification", id: n.id, filter: BATTLE_KINDS.has(n.kind) ? "battle" : "system",
      sender: system, subject: describe(n), body: "", createdAt: n.createdAt, unread: !n.readAt,
    })),
    ...ms.map((m): MailRow => ({
      key: "m" + m.id, source: "message", id: m.id, filter: "personal", sender: m.from, subject: m.subject, body: m.body,
      createdAt: m.createdAt, unread: unreadMessages && !m.readAt, fromId: m.fromId,
    })),
  ];
  return rows.sort((a, b) => Date.parse(b.createdAt) - Date.parse(a.createdAt));
}

export function filterRows(rows: MailRow[], f: MailFilter): MailRow[] {
  return f === "all" ? rows : rows.filter((r) => r.filter === f);
}

export const MAIL_PAGE = 10;
export function pageCount(n: number): number {
  return Math.max(1, Math.ceil(n / MAIL_PAGE));
}

/** "07:18" for today, "01 Nov 19:50" for earlier days. */
export function mailTime(iso: string, now: Date, locale: string): string {
  const d = new Date(iso);
  const hm = d.toLocaleTimeString(locale, { hour: "2-digit", minute: "2-digit", hour12: false });
  if (d.toDateString() === now.toDateString()) return hm;
  return `${String(d.getDate()).padStart(2, "0")} ${d.toLocaleDateString(locale, { month: "short" }).replace(".", "")} ${hm}`;
}
