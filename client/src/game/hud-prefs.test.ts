import { describe, expect, it } from "vitest";
import { DEFAULT_PREFS, parsePrefs } from "./hud-prefs";

describe("city view prefs", () => {
  it("shows everything by default", () => {
    expect(parsePrefs(null)).toEqual(DEFAULT_PREFS);
  });
  it("keeps stored flags and defaults the missing or wrong ones", () => {
    expect(parsePrefs('{"levels":false,"grid":"no"}')).toEqual({ levels: false, grid: true, numbers: true });
  });
  it("survives broken data", () => {
    expect(parsePrefs("{oops")).toEqual(DEFAULT_PREFS);
  });
});
