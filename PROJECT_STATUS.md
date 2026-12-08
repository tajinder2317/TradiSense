# TradiSense Project Status

Last updated: 2026-12-08

## Completed

### Python Reference Implementation

- Public Binance BTCUSDT aggregate-trade WebSocket ingestion
- Exponential reconnect behavior
- 1-minute and 5-minute OHLCV candle aggregation
- Rolling market features, including RSI, SMA, VWAP, ATR, volatility, and volume flow
- Explainable baseline long-only strategy
- Paper exchange with market and limit fills
- Slippage and fee accounting
- Paper portfolio, equity, and P&L calculations
- FastAPI dashboard endpoints and event streams
- Next.js dashboard UI
- 48 passing Python tests

### Go Foundation

- Public BTCUSDT aggregate-trade WebSocket service
- Context cancellation and reconnect backoff
- Strict aggregate-trade payload validation
- Exact decimal string domain types
- 1-minute and 5-minute candle aggregation
- OHLCV, notional, trade count, and aggressor-volume candles
- Go feature engine with:
  - 1-minute and 5-minute returns
  - Volume ratio and average trade size
  - RSI14
  - SMA20 and SMA50
  - Return volatility
  - ATR14
  - Session VWAP
  - Buy/sell volume ratio
- Go baseline strategy with:
  - Five-rule score
  - LONG/HOLD decisions
  - Bullish, neutral, and bearish market states
  - HOLD-reset duplicate suppression
  - Missing-feature and overbought-RSI safeguards
- Go CLI integration for ticks, candles, features, and strategy signals

### Go Paper Trading Core

- Paper order, fill, status, side, and type models
- Paper portfolio with cash, BTC, entry basis, realized P&L, unrealized P&L, and equity
- Paper exchange with market and limit orders
- 0.02% market slippage and 0.10% fee defaults
- Insufficient balance and unsupported-symbol rejection
- Limit crossing behavior
- Go paper trading unit tests

## Remaining Work

### Go Migration

1. Implement paper orders and fills.
2. Implement paper portfolio and account snapshots.
3. Implement paper exchange with slippage and fees.
4. Implement paper signal executor for LONG and bearish-position closure.
5. Add a Go HTTP/SSE dashboard API.
6. Replace or reduce Python runtime dependency for live operation.
7. Add parity tests comparing Python and Go behavior.

### Platform

1. Install frontend dependencies and verify the Next.js production build.
2. Add automated end-to-end dashboard tests.
3. Add persistent paper-account storage if historical sessions are required.
4. Add CI for Python, Go, frontend build, and lint.
5. Improve operator logging and health/metrics endpoints.

### Product and Research

- Backtesting is not implemented.
- The baseline is not validated as profitable.
- No live trading, leveraged trading, or short-position support is planned for the current paper-only scope.

## Recommended Next Step

Implement the Go paper exchange and portfolio before migrating the dashboard API. This preserves the existing Python behavioral reference while completing the paper-trading core in Go.

## Architecture Decision

The final supported architecture is:

- **Go engine**: production market-data, feature, strategy, paper-trading, and API runtime
- **Next.js frontend**: supported dashboard
- **Python backend**: temporary behavioral reference until Go parity is complete

Do not run Python and Go as competing live runtimes. Do not develop `frontend-vite-backup/`; it is an inactive duplicate artifact.

See `ARCHITECTURE.md` for the full decision and migration plan.
