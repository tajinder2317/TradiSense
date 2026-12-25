# TradiSense Project Status

Last updated: 2026-12-25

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

### Go/Python Parity

- Deterministic cross-language fixture for candles, features, strategy, paper account, and dashboard keys
- Aggregate-trade parsing parity for valid and malformed payloads
- Market buy/sell fill parity, including execution price, fees, slippage, realized P&L, and account equity
- Expanded parity test passes in the Python test environment
- Full validation: 49 Python tests pass and all Go package tests pass
- Temporary runtime validation: HTTP health, dashboard, and readiness endpoints responded correctly; live Binance connectivity must be confirmed in a network-enabled deployment
- One-command launcher: `scripts/run.sh` starts both services, clears stale configured ports, and cleanly stops both on `Ctrl+C`
- Loading-state fix: dashboard snapshots now show the initial paper account before the first Binance tick
- Binance WebSocket connectivity: the Go dialer prefers IPv4, but this environment may still block outbound Binance port `9443`

## Completed Platform Work

### Platform and Operator Experience

- Go market connection state is tracked across dial failures and clean disconnects.
- `/api/health` and `/api/metrics` report connection attempts, disconnect count, retry delay, and last market-data error.
- SSE streams emit initial/loading snapshots and connection-state changes in addition to market snapshots.
- The parity timeout is increased to 120 seconds for cold Go builds on slower Windows machines.

## Remaining Work

### Go Migration

1. Run final parity verification across the complete Python suite and Go suite.
2. Validate the Go runtime against live public Binance aggregate-trade data.
3. Retire the Python live runtime only after runtime validation is complete.

### Product and Research

- Backtesting is not implemented.
- The baseline is not validated as profitable.
- No live trading, leveraged trading, or short-position support is planned for the current paper-only scope.

## Recommended Next Step

Run the complete Python and Go test suites, then perform live Go runtime validation. Keep the Python implementation as a behavioral reference until the final verification passes.

## Architecture Decision

The final supported architecture is:

- **Go engine**: production market-data, feature, strategy, paper-trading, and API runtime
- **Next.js frontend**: supported dashboard
- **Python backend**: temporary behavioral reference until Go parity is complete

Do not run Python and Go as competing live runtimes. Do not develop `frontend-vite-backup/`; it is an inactive duplicate artifact.

See `ARCHITECTURE.md` for the full decision and migration plan.

## Go Dashboard API

- HTTP `/api/health`
- HTTP `/api/dashboard`
- Paper-order HTTP `/api/orders`
- Server-Sent Events `/api/dashboard/stream`
- Compatibility endpoint `/api/events`
- In-memory chart history for the latest 720 points
- Next.js-compatible CORS and JSON payloads
- Default listening address `127.0.0.1:8000`
- Go dashboard package unit tests

## Frontend

- Next.js dependencies installed with `npm ci`
- Production build verified successfully
- Lint warning for unused `Image` import corrected
- Frontend lint and production build pass, and the Playwright dashboard smoke test passes. The remaining migration step is live Go runtime validation with public Binance data, followed by retiring the temporary Python live runtime.

### Platform

1. Automated Playwright dashboard smoke coverage is implemented; it validates the dashboard shell and paper-order interaction.
2. CI runs Python tests, Go tests, Next.js lint/build, and the Playwright Chromium smoke test.
3. Retain live operator validation as a network-enabled deployment check.

### Windows Support

- Native Windows launcher: `scripts/run.ps1` starts the Go engine and Next.js dashboard without WSL or Bash.
- Live runtime smoke test: the Windows launcher started both services and received public Binance ticks; `/api/health` reported `connected=true`.
