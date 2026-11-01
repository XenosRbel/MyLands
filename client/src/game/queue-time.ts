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
