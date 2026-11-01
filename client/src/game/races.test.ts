import { describe, expect, it } from "vitest";
import { playableRaces, type PackRace } from "./pack";

const race = (id: string, faction: string, disabled = false): PackRace =>
  ({ id, name: { ru: id }, modifiers: [], faction, disabled }) as PackRace;

describe("playableRaces (D-27)", () => {
  it("hides the postponed races and keeps the order", () => {
    const all = [race("knights", "light"), race("wizards", "light", true), race("demons", "dark"), race("chimeras", "dark", true)];
    expect(playableRaces(all).map((r) => r.id)).toEqual(["knights", "demons"]);
  });
  it("keeps every race when none is postponed", () => {
    const all = [race("a", "light"), race("b", "dark")];
    expect(playableRaces(all)).toHaveLength(2);
  });
});
