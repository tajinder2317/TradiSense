# TradiSense Architecture Decision

## Decision

TradiSense should use three main layers:

1. **Go engine** — production market-data runtime, indicators, strategy, paper exchange, and dashboard API.
2. **Next.js frontend** — the only supported dashboard implementation.
3. **Python implementation** — temporary behavioral reference and test oracle during Go migration.

The Python implementation should not remain as a second live runtime when migration is complete.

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

## Why Python Exists Temporarily

`backend/` is currently the fully implemented behavioral reference:

- It has 48 passing tests
- It defines the paper-exchange behavior
- It contains the existing FastAPI dashboard API
- It provides an oracle for parity tests during Go migration

Python should remain until the Go implementation reaches behavioral parity. After parity is demonstrated, retire `backend/` and Python test/runtime dependencies rather than maintaining two live implementations.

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

- `engine/` — migrate into the final runtime
- `frontend/` — supported dashboard
- `backend/` — temporary reference only
- `tests/` — migrate or convert to parity tests; keep until Python retirement
- `PROJECT_STATUS.md` — migration tracking
- `EDGE_CASES.md` — risk and validation catalog

## Code to Remove or Archive

- `frontend-vite-backup/` — inactive duplicate frontend artifact
- `backend/` after Go parity — not a target runtime dependency
- Separate Python CLI dashboard process after Go API is complete
- Any environment variables or scripts that start Python and Go as competing runtimes

Do not delete code until parity is verified and the Go API/dashboard endpoint is tested.

## Migration Status and Next Step

The Go paper-trading core and HTTP/SSE dashboard API are implemented. Python/Go parity coverage now includes:

1. Aggregate-trade parsing for valid and malformed payloads
2. Candles and rolling market features
3. Strategy decisions
4. Paper market fills, fees, slippage, P&L, and account snapshots
5. Dashboard payload shape

Automated Playwright dashboard smoke coverage and CI for Python, Go, and Next.js are now in place.

The next migration step is final verification: run the complete Python and Go suites, validate the Go runtime against live public market data, and then retire the Python live runtime. Keep Python as a temporary behavioral reference until that verification passes.
