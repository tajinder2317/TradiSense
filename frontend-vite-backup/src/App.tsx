import { useEffect, useState } from 'react'
import './App.css'

interface ChartPoint {
  timestamp: string
  price: number
}

interface DashboardData {
  symbol: string
  timestamp?: string
  price: number | null
  connected: boolean
  loading?: boolean
  tickCount: number
  features: {
    return1m?: number | null
    return5m?: number | null
    volumeRatio?: number | null
    rsi?: number | null
    sma20?: number | null
    sma50?: number | null
    vwap?: number | null
    priceDistanceVwap?: number | null
    buySellVolumeRatio?: number | null
    volatility?: number | null
    atr?: number | null
    currentVolume?: number | null
    tradeCount?: number
  }
  signal: {
    action: string
    marketState: string
    strength: number
    score: number
    maxScore: number
    actionable: boolean
    reasons: string[]
  } | null
  account: {
    cashBalance: number
    btcQuantity: number
    averageEntryPrice: number | null
    realizedPnl: number
    unrealizedPnl: number
    totalEquity: number
    openPosition: boolean
    tradeCount: number
  } | null
  history: ChartPoint[]
}

const EMPTY_DATA: DashboardData = {
  symbol: 'BTCUSDT',
  price: null,
  connected: false,
  loading: true,
  tickCount: 0,
  features: {},
  signal: null,
  account: null,
  history: [],
}

function formatUsd(value: number | null | undefined, digits = 2) {
  return value == null
    ? 'N/A'
    : new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD', maximumFractionDigits: digits }).format(value)
}

function formatNumber(value: number | null | undefined, digits = 4) {
  return value == null ? 'N/A' : new Intl.NumberFormat('en-US', { maximumFractionDigits: digits }).format(value)
}

function formatPercent(value: number | null | undefined, digits = 2) {
  return value == null ? 'N/A' : `${(value * 100).toFixed(digits)}%`
}

function TrendIcon({ down = false }: { down?: boolean }) {
  return (
    <svg viewBox="0 0 20 20" aria-hidden="true" className={down ? 'icon down' : 'icon'}>
      <path d={down ? 'M3 5l4 4 3-3 7 7M13 13h4v-4' : 'M3 15l4-4 3 3 7-7M13 7h4v4'} />
    </svg>
  )
}

function MarketChart({ history, price }: { history: ChartPoint[]; price: number | null }) {
  const width = 760
  const height = 300
  const values = history.length ? history.map((point) => point.price) : price == null ? [] : [price]
  if (!values.length) return <div className="chart-empty"><span>Waiting for live BTCUSDT trades…</span></div>

  const rawMin = Math.min(...values)
  const rawMax = Math.max(...values)
  const padding = Math.max((rawMax - rawMin) * 0.12, rawMax * 0.0001, 1)
  const min = rawMin - padding
  const max = rawMax + padding
  const points = values.map((value, index) => {
    const x = values.length === 1 ? width / 2 : (index / (values.length - 1)) * width
    const y = height - ((value - min) / (max - min)) * (height - 30) - 15
    return `${x},${y}`
  }).join(' ')
  const area = `0,${height} ${points} ${width},${height}`
  const labels = [max, max - (max - min) * 0.25, max - (max - min) * 0.5, max - (max - min) * 0.75, min]

  return (
    <div className="chart-wrap">
      <div className="chart-grid">
        {labels.map((label) => <span key={label}>{formatUsd(label, 0)}</span>)}
      </div>
      <svg className="market-chart" viewBox={`0 0 ${width} ${height}`} preserveAspectRatio="none" role="img" aria-label="Live BTCUSDT price chart">
        <defs>
          <linearGradient id="chartFill" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#d9f26d" stopOpacity="0.24" />
            <stop offset="100%" stopColor="#d9f26d" stopOpacity="0" />
          </linearGradient>
        </defs>
        {[0, 1, 2, 3, 4].map((line) => <line key={line} x1="0" x2={width} y1={line * 68 + 10} y2={line * 68 + 10} className="grid-line" />)}
        {values.length > 1 && <polygon points={area} fill="url(#chartFill)" />}
        <polyline points={points} fill="none" className="chart-line" />
      </svg>
      <div className="chart-times"><span>Oldest</span><span>Live</span></div>
    </div>
  )
}

function App() {
  const [activeRange, setActiveRange] = useState('1D')
  const [clock, setClock] = useState('')
  const [data, setData] = useState<DashboardData>(EMPTY_DATA)
  const [apiError, setApiError] = useState(false)
  const [orderBusy, setOrderBusy] = useState(false)
  const [orderMessage, setOrderMessage] = useState('')
  const [showOrder, setShowOrder] = useState(false)
  const [orderSide, setOrderSide] = useState<'BUY' | 'SELL'>('BUY')
  const [quantity, setQuantity] = useState('0.001')

  useEffect(() => {
    const update = () => setClock(new Intl.DateTimeFormat('en-US', { hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false }).format(new Date()))
    update()
    const timer = window.setInterval(update, 1000)
    return () => window.clearInterval(timer)
  }, [])

  useEffect(() => {
    let active = true
    const poll = async () => {
      try {
        const response = await fetch('/api/dashboard', { cache: 'no-store' })
        if (!response.ok) throw new Error(`API ${response.status}`)
        const next = await response.json() as DashboardData
        if (active) {
          setData(next)
          setApiError(false)
        }
      } catch {
        if (active) setApiError(true)
      }
    }
    void poll()
    const timer = window.setInterval(poll, 1000)
    return () => { active = false; window.clearInterval(timer) }
  }, [])

  const submitOrder = async () => {
    setOrderBusy(true)
    setOrderMessage('')
    try {
      const response = await fetch('/api/orders', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ side: orderSide, quantity: Number(quantity) }),
      })
      const result = await response.json()
      if (!response.ok) throw new Error(result.detail || 'Order rejected')
      setOrderMessage(result.status === 'FILLED' ? 'Paper order filled' : (result.rejectionReason || 'Paper order rejected'))
    } catch (error) {
      setOrderMessage(error instanceof Error ? error.message : 'Unable to submit paper order')
    } finally {
      setOrderBusy(false)
    }
  }

  const signal = data.signal
  const account = data.account
  const features = data.features
  const strength = signal ? signal.strength * 100 : 0
  const bullish = signal?.marketState === 'BULLISH'
  const bearish = signal?.marketState === 'BEARISH'
  const marketLabel = bearish ? 'Bearish' : bullish ? 'Bullish' : 'Neutral'
  const percentChange = features.return1m

  return (
    <main className="app-shell">
      <aside className="sidebar">
        <button className="brand" aria-label="TradiSense home"><span>TS</span></button>
        <nav aria-label="Primary navigation">
          <button className="nav-button active" title="Overview"><svg viewBox="0 0 24 24"><path d="M4 13h6V4H4v9zm0 7h6v-4H4v4zm10 0h6v-9h-6v9zm0-16v4h6V4h-6z" /></svg></button>
          <button className="nav-button" title="Markets"><svg viewBox="0 0 24 24"><path d="M3 17l5-5 4 3 8-9M15 6h5v5" /></svg></button>
          <button className="nav-button" title="Portfolio"><svg viewBox="0 0 24 24"><path d="M4 7h16v12H4zM8 7V5h8v2M4 12h16" /></svg></button>
          <button className="nav-button" title="Analytics"><svg viewBox="0 0 24 24"><path d="M5 20V10m7 10V4m7 16v-7" /></svg></button>
        </nav>
        <button className="avatar" title="Account">TS</button>
      </aside>

      <section className="workspace">
        <header className="topbar">
          <div>
            <p className="eyebrow">Market overview</p>
            <h1>Trading dashboard</h1>
          </div>
          <div className="top-actions">
            <div className={`live-status ${apiError || !data.connected ? 'offline' : ''}`}><span /> {apiError ? 'API offline' : data.connected ? 'Live' : 'Connecting'} <b>{clock}</b></div>
          </div>
        </header>

        {apiError && <div className="api-banner">Cannot reach the TradiSense API. Start it on port 8000.</div>}

        <div className="dashboard-grid">
          <section className="market-card panel">
            <div className="card-heading">
              <div className="asset-title">
                <div className="btc-icon">₿</div>
                <div><p>Bitcoin</p><h2>{data.symbol.replace('USDT', '')} <span>/ USDT</span></h2></div>
              </div>
              <div className="price-block"><strong>{formatUsd(data.price)}</strong><span className={percentChange != null && percentChange < 0 ? 'negative' : ''}><TrendIcon down={percentChange != null && percentChange < 0} /> {formatPercent(percentChange)}</span></div>
            </div>

            <div className="range-row">
              <div className="ranges">{['1H', '1D', '1W', '1M', '1Y'].map((range) => <button key={range} className={activeRange === range ? 'active' : ''} onClick={() => setActiveRange(range)}>{range}</button>)}</div>
              <span className="tick-count">{data.tickCount.toLocaleString()} ticks</span>
            </div>
            <MarketChart history={data.history} price={data.price} />
          </section>

          <aside className="right-column">
            <section className="signal-card panel">
              <div className="signal-heading"><div><p>Strategy signal</p><h2>Baseline</h2></div><span className="status-pill">{data.connected ? 'Active' : 'Waiting'}</span></div>
              <div className="signal-body">
                <div className="signal-ring"><div><strong>{signal?.score ?? '—'}<span>/{signal?.maxScore ?? 5}</span></strong><small>Score</small></div></div>
                <div className="signal-detail"><span className="action-badge"><TrendIcon down={signal?.action === 'HOLD'} /> {signal?.action ?? 'WAIT'}</span><p>Signal strength</p><strong>{strength.toFixed(0)}%</strong></div>
              </div>
              <div className="signal-bars"><span><i style={{ width: `${strength}%` }} /></span><small title={signal?.reasons.join(' · ')}>{signal?.reasons[0] ?? 'Waiting for enough live candle history'}</small></div>
            </section>

            <section className="account-card panel">
              <div className="account-heading"><div><p>Paper portfolio</p><h2>{formatUsd(account?.totalEquity)}</h2></div><span>{account?.openPosition ? 'Position open' : 'Flat'}</span></div>
              <div className="account-row"><span>Cash balance</span><strong>{formatUsd(account?.cashBalance)}</strong></div>
              <div className="account-row"><span>BTC holdings</span><strong>{formatNumber(account?.btcQuantity, 6)} BTC</strong></div>
              <button className="trade-button" onClick={() => setShowOrder(true)}>Open trade <span>→</span></button>
            </section>
          </aside>

          <section className="metrics panel">
            <article><div className="metric-heading"><span>Market state</span><TrendIcon down={bearish} /></div><strong>{marketLabel}</strong><p>RSI {formatNumber(features.rsi)} · {features.vwap ? `VWAP ${formatUsd(features.vwap)}` : 'VWAP unavailable'}</p></article>
            <article><div className="metric-heading"><span>Current volume</span><TrendIcon /></div><strong>{formatNumber(features.currentVolume, 3)} BTC</strong><p>{features.tradeCount ?? 0} live trade events</p></article>
            <article><div className="metric-heading"><span>Volatility</span><TrendIcon down /></div><strong>{formatPercent(features.volatility)}</strong><p>20-period return volatility</p></article>
            <article><div className="metric-heading"><span>Realized P&amp;L</span><TrendIcon down={(account?.realizedPnl ?? 0) < 0} /></div><strong className={(account?.realizedPnl ?? 0) >= 0 ? 'positive' : 'negative'}>{formatUsd(account?.realizedPnl)}</strong><p>Unrealized {formatUsd(account?.unrealizedPnl)}</p></article>
          </section>
        </div>
      </section>

      {showOrder && <div className="modal-backdrop" role="presentation" onMouseDown={(event) => { if (event.target === event.currentTarget) setShowOrder(false) }}>
        <section className="order-modal" role="dialog" aria-modal="true" aria-label="Paper trade">
          <div className="modal-heading"><div><p>Paper trading</p><h2>BTCUSDT market order</h2></div><button onClick={() => setShowOrder(false)} aria-label="Close">×</button></div>
          <div className="side-toggle"><button className={orderSide === 'BUY' ? 'buy active' : ''} onClick={() => setOrderSide('BUY')}>Buy</button><button className={orderSide === 'SELL' ? 'sell active' : ''} onClick={() => setOrderSide('SELL')}>Sell</button></div>
          <label>Quantity <span>BTC</span><input type="number" min="0.000001" step="0.001" value={quantity} onChange={(event) => setQuantity(event.target.value)} /></label>
          <div className="estimated"><span>Market price</span><strong>{formatUsd(data.price)}</strong></div>
          {orderMessage && <p className="order-message">{orderMessage}</p>}
          <button className="confirm-order" disabled={orderBusy || data.price == null} onClick={submitOrder}>{orderBusy ? 'Submitting…' : `${orderSide} BTC`}</button>
        </section>
      </div>}
    </main>
  )
}

export default App
