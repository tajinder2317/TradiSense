# TradiSense Architecture Decision

## Decision

TradiSense should use three main layers:

1. **Go engine** — production market-data runtime, indicators, strategy, paper exchange, and dashboard API.
2. **Next.js frontend** — the only supported dashboard implementation.
3. **Python reference modules** — test-only behavioral oracle retained for deterministic parity coverage.

The Python implementation is not a live runtime. The Go engine is the only supported process that connects to market data or serves the dashboard.

## Why the Go Engine Is Needed

The Go engine is the intended production core because it provides:

- One live public WebSocket connection
- Low-latency real-time processing
- Exact decimal market-domain types
- Independent market-data, feature, strategy, and paper-trading components
- A natural HTTP/SSE server for the dashboard
- A smaller runtime path than running Python and Go side by side

## Why the Next.js Frontend Is Needed

The active `frontend/` directory is the supported UI. It already provides:

- Live BTCUSDT charting
- Strategy snapshot display
- Paper portfolio information
- Paper BUY/SELL controls
- API proxy configuration to a dashboard backend

The `frontend-vite-backup/` directory is an inactive migration artifact and should not be developed or deployed as a second application.

## Why Python Reference Modules Remain

`backend/` remains as a test-only behavioral reference:

- It provides independent expected behavior for parity tests.
- Its deterministic tests use fake WebSocket connections and do not contact Binance.
- It helps catch behavioral drift in candles, features, strategy, and paper accounting.

The Python live server and FastAPI API have been retired after Go parity and runtime validation. Keep the reference modules and their tests while they provide useful coverage; remove or migrate them in a separately reviewed change if that coverage is no longer needed.

## Target Runtime

```text
Binance public BTCUSDT aggregate-trade WebSocket
                        |
                        v
                Go trading engine
        market -> candles -> features
                    strategy
                 paper exchange
                        |
             HTTP + Server-Sent Events
                        |
                  Next.js frontend
```

The frontend must never open the Binance WebSocket directly. Only the Go engine owns the market-data connection.

## Code to Keep

- `engine/` — supported runtime
- `frontend/` — supported dashboard
- `backend/` — test-only behavioral reference
- `tests/` — parity and regression coverage
- `PROJECT_STATUS.md` — migration tracking
- `EDGE_CASES.md` — risk and validation catalog

## Code to Remove or Archive

- `frontend-vite-backup/` — inactive duplicate frontend artifact
- Remaining Python reference modules after their parity coverage has been migrated or is no longer needed
- Separate Python CLI dashboard process after Go API is complete
- Any environment variables or scripts that start Python and Go as competing runtimes

The Python live server was removed after parity, API, and runtime verification. Keep the remaining reference modules only while they support useful parity coverage.

## Migration Status and Next Step

The Go paper-trading core and HTTP/SSE dashboard API are implemented. Python/Go parity coverage now includes:

1. Aggregate-trade parsing for valid and malformed payloads
2. Candles and rolling market features
3. Strategy decisions
4. Paper market fills, fees, slippage, P&L, and account snapshots
5. Dashboard payload shape

Automated Playwright dashboard smoke coverage and CI for Python, Go, and Next.js are now in place.

Final verification is complete: the Python suite, Go suite, frontend lint/build, and Playwright smoke test pass. The dated work log records a successful Windows run receiving live Binance ticks. The Python live server is retired; Python reference modules remain only for parity tests.
