# TradiSense Project Status

Last updated: 2026-12-25

## Completed

### Python Behavioral Reference

- Public Binance BTCUSDT aggregate-trade WebSocket ingestion
- Exponential reconnect behavior
- 1-minute and 5-minute OHLCV candle aggregation
- Rolling market features, including RSI, SMA, VWAP, ATR, volatility, and volume flow
- Explainable baseline long-only strategy
- Paper exchange with market and limit fills
- Slippage and fee accounting
- Paper portfolio, equity, and P&L calculations
- 49 passing Python tests
- Python live server and FastAPI API retired after Go parity and live runtime validation; behavioral modules remain for regression and parity tests.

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
- Windows live runtime validation: the launcher received public Binance ticks and `/api/health` reported `connected=true`
- One-command launcher: `scripts/run.sh` starts both services, clears stale configured ports, and cleanly stops both on `Ctrl+C`
- Loading-state fix: dashboard snapshots now show the initial paper account before the first Binance tick
- Local final validation: Python 49/49, all Go packages, frontend lint/build, and Playwright dashboard smoke test passed.

## Completed Platform Work

### Platform and Operator Experience

- Go market connection state is tracked across dial failures and clean disconnects.
- `/api/health` and `/api/metrics` report connection attempts, disconnect count, retry delay, and last market-data error.
- SSE streams emit initial/loading snapshots and connection-state changes in addition to market snapshots.
- The parity timeout is increased to 120 seconds for cold Go builds on slower Windows machines.
- Connection metrics now count cumulative dial attempts separately from unexpected drops of established connections; dial failures and intentional shutdowns do not inflate the disconnect count.

## V0.1 Verification

- Python suite: 49 tests passed.
- Go suite: all packages passed, including the updated WebSocket connection-state test.
- Frontend lint and production build passed.
- Playwright Chromium dashboard smoke test passed.
- Windows live runtime smoke evidence is recorded below: Binance ticks were received and `/api/health` reported `connected=true`.
- Retired the Python live server and FastAPI dependencies; Python reference modules remain for parity testing.

## Future Product and Research Scope

- A deterministic historical aggregate-trade replay backtester is implemented in `engine/cmd/backtest`; curated datasets and out-of-sample evaluation remain future work.
- Binance Vision archive conversion and checksum-verified local download tooling are implemented; no external data archive is stored in the repository.
- The baseline is not validated as profitable.
- No live trading, leveraged trading, or short-position support is planned for the current paper-only scope.

## Next Step

The paper-only backtest supports inclusive RFC3339 evaluation windows with earlier ticks used only for warmup, and reports a same-size buy-and-hold benchmark with the same costs. A dataset inspection command now emits a reproducible SHA-256 manifest and time/price coverage summary. Next research work should select and document an authorized historical dataset, then run date-separated in-sample/out-of-sample evaluations.

See `IMPROVEMENTS.md` for connection-metric semantics and future recommendations.

## Architecture Decision

The final supported architecture is:

- **Go engine**: production market-data, feature, strategy, paper-trading, and API runtime
- **Next.js frontend**: supported dashboard
- **Python modules**: test-only behavioral reference; no live server

Do not run Python and Go as competing live runtimes. Do not develop `frontend-vite-backup/`; it is an inactive duplicate artifact.

See `ARCHITECTURE.md` for the full decision and migration plan.

## Go Dashboard API

- HTTP `/` API index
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
- Frontend lint, production build, and Playwright dashboard smoke test pass. Go runtime validation with public Binance data is recorded in the Windows support notes below.

### Platform

1. Automated Playwright dashboard smoke coverage is implemented; it validates the dashboard shell and paper-order interaction.
2. CI runs Python tests, Go tests, Next.js lint/build, and the Playwright Chromium smoke test.
3. Retain live operator validation as a network-enabled deployment check.

### Windows Support

- Native Windows launcher: `scripts/run.ps1` starts the Go engine and Next.js dashboard without WSL or Bash.
- Live runtime smoke test: the Windows launcher started both services and received public Binance ticks; `/api/health` reported `connected=true`.
