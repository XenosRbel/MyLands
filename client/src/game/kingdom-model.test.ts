import { describe, expect, it } from "vitest";
import { fieldActions, clampKingdom, fieldNumber, fieldTile, formatCoords, kingdomGeo, kingdomGrid, kingdomOf, moveKingdom, type KingdomGeo } from "./kingdom-model";

const g: KingdomGeo = { kw: 9, kh: 7, w: 90, h: 30 };

describe("kingdom model", () => {
  it("reads the kingdom size from the pack and falls back to 9 x 7", () => {
    expect(kingdomGeo({ geometry: { kingdomWidth: 9, kingdomHeight: 6 }, params: { mapWidth: 90, mapHeight: 30 } })).toEqual({ kw: 9, kh: 6, w: 90, h: 30 });
    expect(kingdomGeo({ params: { mapWidth: 90, mapHeight: 30 } })).toEqual(g);
  });

  it("cuts the world into kingdoms, the last row may be partial", () => {
    expect(kingdomGrid(g)).toEqual({ cols: 10, rows: 5 });
  });

  it("numbers the fields of a kingdom from 1, row by row", () => {
    expect(fieldNumber(0, 0, g)).toBe(1);
    expect(fieldNumber(8, 0, g)).toBe(9);
    expect(fieldNumber(0, 1, g)).toBe(10);
    expect(fieldNumber(9, 7, g)).toBe(1); // first field of kingdom (2, 2)
    expect(fieldNumber(17, 13, g)).toBe(63);
  });

  it("finds the tile of a field and refuses a field outside the world", () => {
    expect(fieldTile(1, 1, 1, g)).toEqual({ x: 9, y: 7 });
    expect(fieldTile(1, 1, 63, g)).toEqual({ x: 17, y: 13 });
    expect(fieldTile(0, 4, 20, g)).toBeNull(); // the last row has 2 world rows: fields 19+ are outside
    expect(fieldTile(0, 0, 64, g)).toBeNull();
    expect(fieldTile(0, 0, 0, g)).toBeNull();
  });

  it("round trips every tile of the world", () => {
    for (let y = 0; y < g.h; y++) for (let x = 0; x < g.w; x++) {
      const { kx, ky } = kingdomOf(x, y, g);
      expect(fieldTile(kx, ky, fieldNumber(x, y, g), g)).toEqual({ x, y });
    }
  });

  it("clamps and moves between kingdoms", () => {
    expect(clampKingdom(-3, 99, g)).toEqual({ kx: 0, ky: 4 });
    expect(moveKingdom(0, 0, "N", g)).toEqual({ kx: 0, ky: 0 });
    expect(moveKingdom(0, 0, "E", g)).toEqual({ kx: 1, ky: 0 });
    expect(moveKingdom(9, 4, "S", g)).toEqual({ kx: 9, ky: 4 });
    expect(moveKingdom(3, 2, "W", g)).toEqual({ kx: 2, ky: 2 });
  });

  it("writes coordinates as kingdom column, row and field", () => {
    expect(formatCoords(0, 0, g)).toBe("1-1-1");
    expect(formatCoords(14, 9, g)).toBe("2-2-" + (2 * 9 + 5 + 1));
  });

  it("offers the customer actions on an empty field and on the city of another player", () => {
    expect(fieldActions({}, true, false)).toEqual(["settle", "scout", "occupy"]);
    expect(fieldActions({ cityId: 5, ownerId: 9 }, true, false)).toEqual(["scout", "watch", "attack", "letter"]);
    expect(fieldActions({ cityId: 5, ownerId: 9 }, true, true)).toEqual(["enter", "reinforce", "transport"]);
    expect(fieldActions({}, false, false)).toEqual([]);
    expect(fieldActions({ neutral: "ruins", cleared: true }, true, false)).toEqual(["settle", "scout", "occupy"]);
    expect(fieldActions({ neutral: "ruins" }, true, false)).toEqual(["attack", "scout"]);
  });
});
