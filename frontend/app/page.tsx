"use client";

import { useEffect, useState } from "react";

type Snapshot = {
  symbol: string;
  timestamp?: string;
  price: number | null;
  connected: boolean;
  tickCount: number;
  features: Record<string, number | null | undefined>;
  signal: {
    action: string;
    marketState: string;
    strength: number;
    score: number;
    maxScore: number;
    reasons: string[];
  } | null;
  account: {
    cashBalance: number;
    btcQuantity: number;
    realizedPnl: number;
    unrealizedPnl: number;
    totalEquity: number;
    openPosition: boolean;
  } | null;
  history: { timestamp: string; price: number }[];
};

const empty: Snapshot = {
  symbol: "BTCUSDT",
  price: null,
  connected: false,
  tickCount: 0,
  features: {},
  signal: null,
  account: null,
  history: [],
};
const money = (value: number | null | undefined) =>
  value == null
    ? "N/A"
    : new Intl.NumberFormat("en-US", {
        style: "currency",
        currency: "USD",
        maximumFractionDigits: 2,
      }).format(value);
const num = (value: number | null | undefined, digits = 4) =>
  value == null
    ? "N/A"
    : new Intl.NumberFormat("en-US", { maximumFractionDigits: digits }).format(
        value,
      );
const pct = (value: number | null | undefined) =>
  value == null ? "N/A" : `${(value * 100).toFixed(2)}%`;

function Chart({
  history,
  price,
}: {
  history: Snapshot["history"];
  price: number | null;
}) {
  const values = history.length
    ? history.map((item) => item.price)
    : price == null
      ? []
      : [price];
  if (!values.length)
    return <div className="chart-empty">Waiting for live BTCUSDT trades</div>;
  const min = Math.min(...values);
  const max = Math.max(...values);
  const padding = Math.max((max - min) * 0.12, max * 0.0001, 1);
  const low = min - padding;
  const high = max + padding;
  const points = values
    .map(
      (value, index) =>
        `${values.length === 1 ? 380 : (index / (values.length - 1)) * 760},${285 - ((value - low) / (high - low)) * 260}`,
    )
    .join(" ");
  const labels = [
    high,
    high - (high - low) * 0.25,
    high - (high - low) * 0.5,
    high - (high - low) * 0.75,
    low,
  ];
  return (
    <div className="chart">
      <svg
        viewBox="0 0 760 300"
        preserveAspectRatio="none"
        role="img"
        aria-label="Live BTCUSDT chart"
      >
        <defs>
          <linearGradient id="fill" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0" stopColor="#dff273" stopOpacity=".25" />
            <stop offset="1" stopColor="#dff273" stopOpacity="0" />
          </linearGradient>
        </defs>
        {[40, 100, 160, 220, 280].map((y) => (
          <line key={y} x1="0" x2="760" y1={y} y2={y} className="grid" />
        ))}
        {values.length > 1 && (
          <polygon points={`0,300 ${points} 760,300`} fill="url(#fill)" />
        )}
        <polyline points={points} className="line" />
      </svg>
      <div className="axis">
        {labels.map((label) => (
          <span key={label}>{money(label).replace(".00", "")}</span>
        ))}
      </div>
    </div>
  );
}

export default function Home() {
  const [data, setData] = useState<Snapshot>(empty);
  const [apiError, setApiError] = useState(false);
  const [clock, setClock] = useState("");
  const [tradeOpen, setTradeOpen] = useState(false);
  const [side, setSide] = useState<"BUY" | "SELL">("BUY");
  const [quantity, setQuantity] = useState("0.001");
  const [message, setMessage] = useState("");

  useEffect(() => {
    const updateClock = () =>
      setClock(
        new Intl.DateTimeFormat("en-US", {
          hour: "2-digit",
          minute: "2-digit",
          second: "2-digit",
          hour12: false,
        }).format(new Date()),
      );
    updateClock();
    const timer = setInterval(updateClock, 1000);
    return () => clearInterval(timer);
  }, []);

  useEffect(() => {
    const stream = new EventSource("/api/dashboard/stream");
    stream.onmessage = (event) => {
      setData(JSON.parse(event.data) as Snapshot);
      setApiError(false);
    };
    stream.onerror = () => setApiError(true);
    return () => stream.close();
  }, []);

  async function submitTrade() {
    setMessage("");
    try {
      const response = await fetch("/api/orders", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ side, quantity: Number(quantity) }),
      });
      const result = await response.json();
      if (!response.ok) throw new Error(result.detail || "Order rejected");
      setMessage(
        result.status === "FILLED"
          ? "Paper order filled"
          : result.rejectionReason || "Paper order rejected",
      );
    } catch (error) {
      setMessage(
        error instanceof Error ? error.message : "Unable to submit order",
      );
    }
  }

  const signal = data.signal;
  const account = data.account;
  const features = data.features;
  const strength = signal ? signal.strength * 100 : 0;
  const marketState =
    signal?.marketState === "BULLISH"
      ? "Bullish"
      : signal?.marketState === "BEARISH"
        ? "Bearish"
        : "Neutral";

  return (
    <main className="shell">
      <aside className="sidebar">
        <div className="brand">TS</div>
        <nav>
          <button className="active" aria-label="Overview">
            ⌂
          </button>
          <button aria-label="Markets">↗</button>
          <button aria-label="Portfolio">▣</button>
          <button aria-label="Analytics">⌁</button>
        </nav>
        <button className="avatar">TS</button>
      </aside>
      <section className="workspace">
        <header>
          <div>
            <p>Market overview</p>
            <h1>Trading dashboard</h1>
          </div>
          <div
            className={`live ${apiError || !data.connected ? "offline" : ""}`}
          >
            <i />{" "}
            {apiError ? "API offline" : data.connected ? "Live" : "Connecting"}
            <time>{clock}</time>
          </div>
        </header>
        {apiError && (
          <div className="alert">
            Dashboard API is not reachable. Start the Go engine on port 8000.
          </div>
        )}
        <div className="grid">
          <section className="panel market">
            <div className="heading">
              <div className="asset">
                <b>₿</b>
                <div>
                  <p>Bitcoin</p>
                  <h2>
                    {data.symbol.replace("USDT", "")} <span>/ USDT</span>
                  </h2>
                </div>
              </div>
              <div className="price">
                <strong>{money(data.price)}</strong>
                <span>{pct(features.return1m)}</span>
              </div>
            </div>
            <div className="range">
              <div>
                {["1H", "1D", "1W", "1M", "1Y"].map((range) => (
                  <button
                    key={range}
                    className={range === "1D" ? "active" : ""}
                  >
                    {range}
                  </button>
                ))}
              </div>
              <small>{data.tickCount.toLocaleString()} ticks</small>
            </div>
            <Chart history={data.history} price={data.price} />
          </section>

          <aside className="right">
            <section className="panel signal">
              <div className="subheading">
                <div>
                  <p>Strategy signal</p>
                  <h2>Baseline</h2>
                </div>
                <span>{data.connected ? "Active" : "Waiting"}</span>
              </div>
              <div className="signalbody">
                <div
                  className="ring"
                  style={
                    { "--score": `${strength * 3.6}deg` } as React.CSSProperties
                  }
                >
                  <strong>
                    {signal?.score ?? "—"}
                    <small>/{signal?.maxScore ?? 5}</small>
                  </strong>
                  <span>Score</span>
                </div>
                <div className="action">
                  <b>{signal?.action ?? "WAIT"}</b>
                  <p>Signal strength</p>
                  <strong>{strength.toFixed(0)}%</strong>
                </div>
              </div>
              <div className="bar">
                <i style={{ width: `${strength}%` }} />
              </div>
              <small title={signal?.reasons.join(" · ")}>
                {signal?.reasons[0] ?? "Waiting for live candle history"}
              </small>
            </section>
            <section className="panel account">
              <div className="subheading">
                <div>
                  <p>Paper portfolio</p>
                  <h2>{money(account?.totalEquity)}</h2>
                </div>
                <span>{account?.openPosition ? "Position open" : "Flat"}</span>
              </div>
              <div className="row">
                <span>Cash balance</span>
                <strong>{money(account?.cashBalance)}</strong>
              </div>
              <div className="row">
                <span>BTC holdings</span>
                <strong>{num(account?.btcQuantity, 6)} BTC</strong>
              </div>
              <button className="trade" onClick={() => setTradeOpen(true)}>
                Open trade <b>→</b>
              </button>
            </section>
          </aside>

          <section className="panel metrics">
            <article>
              <p>Market state</p>
              <strong>{marketState}</strong>
              <small>
                RSI {num(features.rsi)} · VWAP {money(features.vwap)}
              </small>
            </article>
            <article>
              <p>Current volume</p>
              <strong>{num(features.currentVolume, 3)} BTC</strong>
              <small>{features.tradeCount ?? 0} live trade events</small>
            </article>
            <article>
              <p>Volatility</p>
              <strong>{pct(features.volatility)}</strong>
              <small>20-period return volatility</small>
            </article>
            <article>
              <p>Realized P&amp;L</p>
              <strong
                className={
                  (account?.realizedPnl ?? 0) >= 0 ? "positive" : "negative"
                }
              >
                {money(account?.realizedPnl)}
              </strong>
              <small>Unrealized {money(account?.unrealizedPnl)}</small>
            </article>
          </section>
        </div>
      </section>

      {tradeOpen && (
        <div
          className="backdrop"
          onMouseDown={(event) =>
            event.target === event.currentTarget && setTradeOpen(false)
          }
        >
          <section className="modal" role="dialog" aria-modal="true">
            <div className="modalhead">
              <div>
                <p>Paper trading</p>
                <h2>BTCUSDT market order</h2>
              </div>
              <button onClick={() => setTradeOpen(false)} aria-label="Close">
                ×
              </button>
            </div>
            <div className="sides">
              <button
                className={side === "BUY" ? "selected buy" : ""}
                onClick={() => setSide("BUY")}
              >
                Buy
              </button>
              <button
                className={side === "SELL" ? "selected sell" : ""}
                onClick={() => setSide("SELL")}
              >
                Sell
              </button>
            </div>
            <label>
              Quantity <span>BTC</span>
              <input
                type="number"
                min="0.000001"
                step="0.001"
                value={quantity}
                onChange={(event) => setQuantity(event.target.value)}
              />
            </label>
            <div className="estimate">
              <span>Market price</span>
              <strong>{money(data.price)}</strong>
            </div>
            {message && <p className="message">{message}</p>}
            <button className="confirm" onClick={submitTrade}>
              {side} BTC
            </button>
          </section>
        </div>
      )}
    </main>
  );
}
