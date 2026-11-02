import { describe, expect, it } from "vitest";
import type { Order } from "../api/types";
import { exchangeOut, myOrders, openOffers } from "./market-model";

const o = (id: number, playerId: number, sellRes: string, sellAmount: number, buyAmount: number): Order =>
  ({ id, playerId, player: "p", cityId: 1, sellRes, sellAmount, buyRes: "gold", buyAmount, status: "open", createdAt: "" });

describe("market model", () => {
  it("computes the exchange with the fee and guards missing rates", () => {
    expect(exchangeOut(100, 15, 1, 10)).toBe(1350);
    expect(exchangeOut(100, undefined, 1, 0)).toBe(0);
    expect(exchangeOut(0, 15, 1, 0)).toBe(0);
  });
  it("lists other players' offers cheapest first and filters by resource", () => {
    const list = [o(1, 2, "wood", 100, 500), o(2, 2, "wood", 100, 400), o(3, 1, "wood", 1, 1), o(4, 2, "iron", 1, 1)];
    expect(openOffers(list, 1, "wood").map((x) => x.id)).toEqual([2, 1]);
    expect(openOffers(list, 1, "").map((x) => x.id)).toEqual([4, 2, 1]);
    expect(myOrders(list, 1).map((x) => x.id)).toEqual([3]);
  });
});
