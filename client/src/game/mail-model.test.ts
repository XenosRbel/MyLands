import { describe, expect, it } from "vitest";
import type { Message, Notification } from "../api/types";
import { filterRows, mailRows, mailTime, pageCount } from "./mail-model";

const n = (id: number, kind: string, at: string, readAt: string | null = null): Notification => ({ id, kind, data: {}, createdAt: at, readAt });
const m = (id: number, at: string, readAt: string | null = null): Message =>
  ({ id, from: "Anna", fromId: 7, to: "me", allianceId: null, subject: "Hi", body: "text", createdAt: at, readAt } as Message);

describe("mail model", () => {
  const rows = mailRows(
    [n(1, "build_done", "2026-11-01T10:00:00Z"), n(2, "report", "2026-11-01T12:00:00Z", "x")],
    [m(3, "2026-11-01T11:00:00Z")], (x) => x.kind, "Governor", true);
  it("sorts newest first and classifies", () => {
    expect(rows.map((r) => r.key)).toEqual(["n2", "m3", "n1"]);
    expect(rows.map((r) => r.filter)).toEqual(["battle", "personal", "system"]);
  });
  it("marks unread and filters", () => {
    expect(rows.map((r) => r.unread)).toEqual([false, true, true]);
    expect(filterRows(rows, "personal")).toHaveLength(1);
    expect(filterRows(rows, "all")).toHaveLength(3);
  });
  it("sent messages are never unread", () => {
    expect(mailRows([], [m(1, "2026-11-01T11:00:00Z")], () => "", "G", false)[0].unread).toBe(false);
  });
  it("counts pages", () => {
    expect([0, 10, 11].map(pageCount)).toEqual([1, 1, 2]);
  });
  it("formats today as time only", () => {
    const now = new Date(2026, 10, 2, 12, 0);
    expect(mailTime(new Date(2026, 10, 2, 7, 18).toISOString(), now, "en-GB")).toBe("07:18");
    expect(mailTime(new Date(2026, 10, 1, 19, 50).toISOString(), now, "en-GB")).toMatch(/^01 Nov 19:50$/);
  });
});
