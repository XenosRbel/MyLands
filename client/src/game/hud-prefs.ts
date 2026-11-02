import { useSyncExternalStore } from "react";

// What the city board shows (the filter button of the HUD): building levels, the grid and the cell numbers.
export interface CityViewPrefs { levels: boolean; grid: boolean; numbers: boolean }
export const DEFAULT_PREFS: CityViewPrefs = { levels: true, grid: true, numbers: true };
const KEY = "rf.cityView";

/** Reads stored prefs. Unknown or broken data gives the defaults, a missing key keeps its default. */
export function parsePrefs(raw: string | null): CityViewPrefs {
  try {
    const o = raw ? JSON.parse(raw) : null;
    const pick = (k: keyof CityViewPrefs) => (typeof o?.[k] === "boolean" ? (o[k] as boolean) : DEFAULT_PREFS[k]);
    return { levels: pick("levels"), grid: pick("grid"), numbers: pick("numbers") };
  } catch {
    return { ...DEFAULT_PREFS };
  }
}

function read(): CityViewPrefs {
  try { return parsePrefs(localStorage.getItem(KEY)); } catch { return { ...DEFAULT_PREFS }; }
}

let current = read();
const listeners = new Set<() => void>();

export function setCityViewPref(key: keyof CityViewPrefs, value: boolean) {
  current = { ...current, [key]: value };
  try { localStorage.setItem(KEY, JSON.stringify(current)); } catch { /* storage unavailable */ }
  listeners.forEach((l) => l());
}

export function useCityViewPrefs(): CityViewPrefs {
  return useSyncExternalStore((l) => { listeners.add(l); return () => listeners.delete(l); }, () => current);
}
