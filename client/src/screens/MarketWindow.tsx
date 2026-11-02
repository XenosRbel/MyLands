import { useState } from "react";
import { command, get } from "../api/client";
import type { Order } from "../api/types";
import { useGame } from "../game/context";
import { exchangeOut, myOrders, openOffers } from "../game/market-model";
import { Action, ErrorBox, Icon, Loading, Res, useLoad } from "../ui/kit";
import "./paper-window.css";

const PAGE = 8;
type Tab = "buy" | "sell" | "exchange";

/** The market window of the original on the barter orders of this server: buy, sell, exchange. */
export function MarketWindow({ onClose }: { onClose: () => void }) {
  const { world, t, idx, city, refresh, toast, overview } = useGame();
  const tradable = idx.pack.resources.filter((r) => r.tradable && r.kind !== "premium");
  const [tab, setTab] = useState<Tab>("buy");
  const [filter, setFilter] = useState("");
  const [page, setPage] = useState(1);
  const [picked, setPicked] = useState<number | null>(null);
  const [sell, setSell] = useState(tradable[0]?.id ?? "");
  const [sellAmt, setSellAmt] = useState(1);
  const [want, setWant] = useState(tradable[1]?.id ?? "");
  const [wantAmt, setWantAmt] = useState(1);
  const [from, setFrom] = useState(tradable[0]?.id ?? "");
  const [to, setTo] = useState(tradable[1]?.id ?? "");
  const [exAmt, setExAmt] = useState(0);
  const os = useLoad((s) => get<Order[]>(`/api/v1/worlds/${world.id}/market`, s), [world.id]);
  if (!city) return null;
  const pid = overview?.player.id;
  const rates = idx.pack.params.exchangeRates ?? {};
  const fee = idx.pack.params.exchangeFeePct ?? 0;
  const have = (r: string) => city.resources[r] ?? 0;
  const offers = openOffers(os.data ?? [], pid, filter);
  const pages = Math.max(1, Math.ceil(offers.length / PAGE));
  const cur = Math.min(page, pages);
  const offer = offers.find((o) => o.id === picked);
  const mine = myOrders(os.data ?? [], pid);
  const out = exchangeOut(exAmt, rates[from], rates[to], fee);
  const after = async () => { os.reload(); await refresh(); };
  const resSelect = (value: string, set: (v: string) => void, label: string, withAll?: boolean) => (
    <select value={value} onChange={(e) => { set(e.target.value); setPage(1); }} aria-label={label}>
      {withAll && <option value="">{t("mkAll")}</option>}
      {tradable.map((r) => <option key={r.id} value={r.id}>{idx.name(r.id)}</option>)}
    </select>
  );
  return (
    <div className="pw pw-tabbed mk" data-testid="market-window">
      <div className="bd-art">{idx.art("market") ? <img src={idx.art("market")} alt="" draggable={false} /> : <Icon name="castle" size={72} />}</div>
      <div className="pw-tabs" role="tablist">
        {(["buy", "sell", "exchange"] as Tab[]).map((k) => (
          <button key={k} type="button" role="tab" aria-selected={tab === k} className={tab === k ? "on" : ""} onClick={() => setTab(k)}>{t(("mk_" + k) as never)}</button>
        ))}
        <button type="button" role="tab" aria-selected="false" disabled title={t("mailNoApi")}>{t("mk_auction")}</button>
      </div>
      <div className="pw-sheet mk-sheet">
        {os.error ? <ErrorBox error={os.error} retry={os.reload} /> : !os.data ? <Loading /> : tab === "buy" ? (
          <>
            <table className="pw-table mk-table">
              <thead><tr><th>{resSelect(filter, setFilter, t("mkAll"), true)}</th><th>{t("quantity")}</th><th>{t("mkPrice")}</th><th>{t("mkSeller")}</th></tr></thead>
              <tbody>
                {offers.slice((cur - 1) * PAGE, cur * PAGE).map((o) => (
                  <tr key={o.id} className={picked === o.id ? "on" : ""} onClick={() => setPicked(o.id)}>
                    <td><Res id={o.sellRes} n={0} /></td><td>{o.sellAmount}</td><td><Res id={o.buyRes} n={o.buyAmount} have={have(o.buyRes)} /></td><td>{o.player}</td>
                  </tr>
                ))}
              </tbody>
            </table>
            {!offers.length && <p className="pw-empty">{t("mkNone")}</p>}
            <nav className="mw-pages" aria-label="pages">
              <button type="button" disabled={cur <= 1} onClick={() => setPage(1)}>«</button><button type="button" disabled={cur <= 1} onClick={() => setPage(cur - 1)}>‹</button>
              <b>{cur}</b>
              <button type="button" disabled={cur >= pages} onClick={() => setPage(cur + 1)}>›</button><button type="button" disabled={cur >= pages} onClick={() => setPage(pages)}>»</button>
            </nav>
            <div className="mk-buy">
              <span>{offer ? <>{t("mkSeller")}: {offer.player} · <Res id={offer.sellRes} n={offer.sellAmount} /> → <Res id={offer.buyRes} n={offer.buyAmount} have={have(offer.buyRes)} /></> : t("mkPick")}</span>
              <Action className="pw-btn" disabled={!offer || have(offer.buyRes) < offer.buyAmount} run={async () => {
                await command(`/api/v1/cities/${city.city.id}/market/accept`, { orderId: offer!.id });
                toast(t("accept") + " ✓", "ok");
                setPicked(null);
                await after();
              }}>{t("mk_buy")}</Action>
            </div>
          </>
        ) : tab === "sell" ? (
          <div className="mk-sell">
            <div className="mk-form">
              <label>{t("mkSell")}{resSelect(sell, setSell, t("mkSell"))}</label>
              <label>{t("quantity")}<input type="number" min={1} max={have(sell) || 1} value={sellAmt} onChange={(e) => setSellAmt(Math.max(1, Number(e.target.value) || 1))} /></label>
              <label>{t("mkGet")}{resSelect(want, setWant, t("mkGet"))}</label>
              <label>{t("quantity")}<input type="number" min={1} value={wantAmt} onChange={(e) => setWantAmt(Math.max(1, Number(e.target.value) || 1))} /></label>
              <Action className="pw-btn" disabled={sell === want || have(sell) < sellAmt} run={async () => {
                await command(`/api/v1/cities/${city.city.id}/market/orders`, { sell, sellAmount: sellAmt, buy: want, buyAmount: wantAmt });
                toast(t("placeOrder") + " ✓", "ok");
                await after();
              }}>{t("mk_sell")}</Action>
            </div>
            <div className="mk-mine">
              <table className="pw-table mk-table">
                <thead><tr><th>{t("mkSell")}</th><th>{t("quantity")}</th><th>{t("mkPrice")}</th><th /></tr></thead>
                <tbody>
                  {mine.map((o) => (
                    <tr key={o.id}><td><Res id={o.sellRes} n={0} /></td><td>{o.sellAmount}</td><td><Res id={o.buyRes} n={o.buyAmount} /></td>
                      <td><Action className="small ghost" run={async () => { await command(`/api/v1/worlds/${world.id}/market/${o.id}/cancel`); await after(); }}>{t("cancel")}</Action></td></tr>
                  ))}
                </tbody>
              </table>
              <p>{t("mkLots")}: {mine.length}</p>
            </div>
          </div>
        ) : (
          <div className="mk-ex">
            <div><h4>{t("mkYours")}</h4>{tradable.map((r) => <button key={r.id} type="button" className={"mk-res" + (from === r.id ? " on" : "")} onClick={() => { setFrom(r.id); setExAmt(0); }}><Res id={r.id} n={have(r.id)} /></button>)}</div>
            <div className="mk-center">
              <h4>{t("quantity")}</h4>
              <input type="range" min={0} max={have(from)} value={exAmt} onChange={(e) => setExAmt(Number(e.target.value))} aria-label={t("quantity")} />
              <p><Res id={from} n={exAmt} /> → <Res id={to} n={out} /></p>
              <Action className="pw-btn" disabled={from === to || out < 1} run={async () => {
                await command(`/api/v1/cities/${city.city.id}/exchange`, { from, to, amount: exAmt });
                toast(t("exchange") + " ✓", "ok");
                setExAmt(0);
                await refresh();
              }}>{t("exchange")}</Action>
            </div>
            <div><h4>{t("mkRate")}</h4>{tradable.map((r) => <button key={r.id} type="button" className={"mk-res" + (to === r.id ? " on" : "")} onClick={() => setTo(r.id)}><Res id={r.id} n={rates[r.id] ?? 0} />/1</button>)}</div>
          </div>
        )}
      </div>
      <footer className="bd-buttons"><button type="button" className="pw-btn" onClick={onClose}>OK</button></footer>
    </div>
  );
}
