# TradiSense

TradiSense V0.1 Phase 1 is a real-time market-data research foundation for a
paper-trading-only crypto system. It connects only to Binance's public,
unauthenticated BTCUSDT aggregate-trade WebSocket.

This project has no live-order execution, exchange credentials, authenticated
endpoints, withdrawals, or AI trading. All trading behavior remains internal
paper simulation only.

## Architecture

The final supported architecture is:

- `engine/`: Go market-data, feature, strategy, paper-trading, and dashboard runtime
- `frontend/`: Next.js dashboard
- `backend/`: Python behavioral reference modules used by regression tests; no Python live server is supported

The Python modules define regression reference behavior. The Go engine is the
only supported live runtime. `frontend-vite-backup/` is an inactive duplicate
and is not supported.

The system remains paper-only and does not place real orders. See
`ARCHITECTURE.md` for the migration decision and `PROJECT_STATUS.md` for current progress.

Run the Go engine and dashboard API from the repository root:

```powershell
cd engine
go run ./cmd/tradisense
```

The Go process starts the market-data pipeline, paper exchange, strategy, and
HTTP/SSE dashboard API on `127.0.0.1:8000` by default. Set
`TRADISENSE_HTTP_ADDR` to override the listening address.

## Phase 2 feature engine

Live aggregate trades are locally aggregated into 1-minute and 5-minute
OHLCV candles. The feature engine produces returns, volume metrics, RSI(14),
SMA20/SMA50, return volatility, ATR(14), intraday VWAP, and aggregate trade
flow estimates. Missing or insufficient contiguous history is represented by
`None` internally and `N/A` in the console snapshot.

`number_of_trades` counts received aggregate-trade events. Binance may combine
multiple fills from one taker order into an aggregate-trade event, so it is not
a count of every underlying exchange fill.

## Phase 3 paper exchange

The paper exchange is an in-memory simulator driven exclusively by the existing
public `MarketDataService` ticks. It never creates a second WebSocket
connection, sends orders to Binance, uses authenticated endpoints, or stores
credentials.

Market orders fill at the latest public price with configurable adverse
slippage, defaulting to `0.02%`. The simulator charges a configurable `0.10%`
quote-currency fee. Limit buys fill when the public price is at or below the
limit; limit sells fill when it is at or above the limit. A crossed limit order
fills at its stated limit price. This intentionally does not model exchange
queue position, partial fills, latency, liquidity, or the Binance matching
engine.

## Phase 4 baseline strategy

The baseline is a transparent research rule set, not a validated profitable
trading strategy. It awards one point each for: positive 1m and 5m momentum;
price above SMA20 with SMA20 above SMA50; price above VWAP; volume ratio at or
above `1.2`; and buy/sell volume ratio above `1`. A score of at least `4/5`
can produce a LONG signal only when both momentum windows are positive and RSI
is available and no greater than `70`.

Signal strength is the normalized rule score, such as `4/5 = 0.80`. It is not
a probability of profit or a confidence estimate. Missing features do not earn
points and explicitly prevent a fabricated bullish interpretation.

The strategy evaluates only the current `MarketFeatureSnapshot`, which contains
data observed no later than its timestamp. It does not access future candles,
future prices, or revised indicators. Repeated LONG state is suppressed until a
HOLD reset occurs.

The paper executor may BUY the fixed `0.001 BTC` simulator position when flat.
It never opens a short position. A bearish market state is distinct from a
short signal: it can only generate a `SELL_EXECUTION_SIGNAL` to close BTC that
is already held. This remains paper-only and never sends orders to Binance.

Binance aggregate-trade payloads include `m`, documented as "is the buyer the
market maker?". When `m` is `false`, the buyer was the taker and its quantity
is counted as estimated buy volume. When `m` is `true`, the seller was the
taker and its quantity is counted as estimated sell volume. This is an
aggressor-side estimate, not a complete order-book reconstruction.

## Setup

### Go engine

Requires a Go toolchain compatible with `engine/go.mod`.

```powershell
cd engine
go mod download
go test ./...
```

### Python regression reference

Python 3.11 or newer is needed only to run the reference and parity tests. The
Python live server has been retired; run the Go engine for live market data.

```powershell
python -m venv .venv
.\.venv\Scripts\Activate.ps1
python -m pip install -r backend/requirements.txt
python -m pytest
```

### Next.js dashboard

```powershell
cd frontend
npm ci
npm run dev
```

## Quick start: run everything with one command

From the repository root on Linux:

```bash
chmod +x scripts/run.sh
./scripts/run.sh
```

The launcher starts the Go engine on port `8000`, starts the Next.js dashboard on port `3000`, waits until both are reachable, and stops both services with `Ctrl+C`. It installs frontend dependencies with `npm ci` when `frontend/node_modules` is missing.

Optional environment variables:

```bash
TRADISENSE_HTTP_PORT=8001 TRADISENSE_FRONTEND_PORT=3001 ./scripts/run.sh
```

Logs are written to `/tmp/tradisense/engine.log` and `/tmp/tradisense/frontend.log`.

From the repository root on Windows (PowerShell):

```powershell
.\scripts\run.ps1
```

Optional custom ports:

```powershell
.\scripts\run.ps1 -EnginePort 8001 -FrontendPort 3001
```

The Windows launcher does not require WSL or Bash. Logs are written to `%TEMP%\tradisense`.

## Run the Go dashboard runtime

From the repository root:

```powershell
cd engine
go run ./cmd/tradisense
```

The Go process connects to Binance's public BTCUSDT aggregate-trade stream,
maintains the feature and paper-trading state, and serves the dashboard API at
`http://127.0.0.1:8000` by default. Set `TRADISENSE_HTTP_ADDR` to use another
address.

In a second terminal, start the dashboard:

```powershell
cd frontend
npm run dev
```

Open `http://localhost:3000`.

### Operator endpoints

- `GET /` — API index with the available endpoints
- `GET /api/health` — process health and WebSocket connection summary
- `GET /api/ready` — readiness; returns `503` until live market data is connected
- `GET /api/metrics` — lightweight JSON runtime and paper-account metrics
- `GET /api/dashboard` — current dashboard snapshot
- `GET /api/dashboard/stream` — live Server-Sent Events stream

## Test

Run all Python tests:

```powershell
python -m pytest
```

Run all Go tests:

```powershell
cd engine
go test ./...
```

Run the deterministic Python/Go parity check:

```powershell
python -m pytest tests/test_go_python_parity.py -q
```

Python tests use fake WebSocket connections and do not contact Binance. The Go
parity fixture is also deterministic and does not use the network.

## Historical tick backtest

The Go backtest replays Binance aggregate-trade JSONL through the production
feature engine, baseline strategy, and paper exchange. Binance Vision daily
Spot aggregate-trade archives are zipped CSV; the importer normalizes their
millisecond or microsecond timestamps into the JSONL format used by this app.

Fetch a small adjacent-day research sample. The script downloads the archive
and official SHA-256 checksum, verifies the file, and writes data under the
ignored `data/backtest/` directory:

```powershell
.\scripts\fetch-binance-backtest-data.ps1 -StartDate 2025-01-01 -EndDate 2025-01-02
```

Binance Vision dataset access is governed by its
[dataset terms](https://github.com/binance/binance-public-data/blob/master/TERMS_AND_CONDITIONS.md).
Review those terms before fetching or using the data.

Convert the daily archives to JSONL:

```powershell
cd engine
go run ./cmd/importaggtrades `
  -input ..\data\backtest\binance\BTCUSDT-aggTrades-2025-01-01.zip `
  -output ..\data\backtest\BTCUSDT-2025-01-01.jsonl
go run ./cmd/importaggtrades `
  -input ..\data\backtest\binance\BTCUSDT-aggTrades-2025-01-02.zip `
  -output ..\data\backtest\BTCUSDT-2025-01-02.jsonl
```

Repeat for the second date, then inspect each converted file before replay:

```powershell
go run ./cmd/inspectticks -input ..\data\backtest\BTCUSDT-2025-01-01.jsonl
```

Run a bounded evaluation period using RFC3339 timestamps:

```powershell
go run ./cmd/backtest `
  -input ..\data\backtest\BTCUSDT-2025-01-01.jsonl `
  -input ..\data\backtest\BTCUSDT-2025-01-02.jsonl `
  -from 2025-01-02T00:00:00Z -to 2025-01-02T05:59:59.999Z
```

Ticks before `-from` warm up indicators and strategy state but do not place
orders or enter the performance summary. Ticks after inclusive `-to` end the
replay. This lets separate in-sample and out-of-sample runs share the same
chronological source file without allowing later ticks into warmup.

Or pipe JSONL into stdin:

```powershell
Get-Content ..\data\backtest\BTCUSDT-2025-01-01.jsonl | go run ./cmd/backtest
```

Options include `-start-usdt`, `-position-btc`, `-fee-rate`, and
`-slippage-rate`. Output is a JSON summary with equity return, maximum
drawdown, closed trade counts, final paper account, and a fixed-size
buy-and-hold benchmark. The benchmark buys the same BTC quantity on the first
tick with the same fees and slippage. Both accounts mark remaining positions
to the last observed price without forcing a closing trade. The replay requires
chronologically ordered ticks and rejects malformed input. Results describe
the supplied dataset; they do not establish that the baseline is profitable
or predictive.

Inspect a candidate file before backtesting it:

```powershell
cd engine
go run ./cmd/inspectticks -input ..\data\backtest\BTCUSDT-2025-01-01.jsonl
```

The dataset manifest reports a SHA-256 digest, symbol, record count, UTC time
range, price range, and missing one-minute intervals. Keep the manifest beside
the backtest output so a result can be tied to its exact input file.
