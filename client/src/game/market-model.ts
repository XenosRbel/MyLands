import type { Order } from "../api/types";

/** What an exchange returns: amount at the rate of the sold resource over the rate of the bought one, minus the fee. */
export function exchangeOut(amount: number, rateFrom: number | undefined, rateTo: number | undefined, feePct: number): number {
  if (!rateFrom || !rateTo || amount < 1) return 0;
  return Math.floor(((amount * rateFrom) / rateTo) * (1 - feePct / 100));
}

/** Offers of other players, optionally for one resource, cheapest first (buy amount per sold unit). */
export function openOffers(orders: Order[], playerId: number | undefined, resource: string): Order[] {
  return orders
    .filter((o) => o.playerId !== playerId && (!resource || o.sellRes === resource))
    .sort((a, b) => a.buyAmount / a.sellAmount - b.buyAmount / b.sellAmount);
}

export const myOrders = (orders: Order[], playerId: number | undefined): Order[] => orders.filter((o) => o.playerId === playerId);
