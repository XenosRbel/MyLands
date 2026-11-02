import { api } from "../api/client";

interface QueueTiming {
  startsAt: string;
  finishesAt: string;
}

export function queueProgress(job: QueueTiming, now = api.now()): number {
  const start = Date.parse(job.startsAt);
  const end = Date.parse(job.finishesAt);
  if (!Number.isFinite(start) || !Number.isFinite(end) || end <= start) return 0;
  return Math.min(100, Math.max(0, (now - start) * 100 / (end - start)));
}

export function queueHasStarted(job: Pick<QueueTiming, "startsAt">, now = api.now()): boolean {
  return Date.parse(job.startsAt) <= now + 1000;
}

/** "3:05" or "1:02:03" for the time left, never below zero. */
export function formatRemaining(ms: number): string {
  const total = Math.max(0, Math.ceil(ms / 1000));
  const h = Math.floor(total / 3600), m = Math.floor((total % 3600) / 60), sec = total % 60;
  const two = (n: number) => String(n).padStart(2, "0");
  return h ? `${h}:${two(m)}:${two(sec)}` : `${m}:${two(sec)}`;
}
