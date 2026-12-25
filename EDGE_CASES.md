# TradiSense Edge Cases

## Market Data

- Malformed JSON, invalid Binance event types, missing fields, and invalid decimal values must be ignored.
- Duplicate or out-of-order WebSocket ticks must not corrupt candle state.
- The active candle must not be silently gap-filled when candles are missed.
- A WebSocket disconnect must trigger bounded exponential reconnect backoff.
- Connection-attempt metrics are cumulative; only an established connection that drops during normal service operation increments disconnect count. Dial failures and intentional shutdown do not count as disconnects.
- A stable connection should reset reconnect backoff after 10 seconds; this behavior should be retained during Go migration.
- Binance rate limits or regional network restrictions may prevent live ingestion.
- `m` is an aggressor-side estimate only; it is not an order-book reconstruction.

## Candle and Feature Edge Cases

- Whole-number and fractional decimal values must retain exact arithmetic without float rounding.
- RSI is unavailable with insufficient contiguous history.
- RSI is 100 for all gains and unavailable when all changes are zero.
- SMA20 and SMA50 require contiguous 20 and 50 one-minute candles respectively.
- VWAP is unavailable when session volume is zero.
- Volume ratio is unavailable with insufficient prior completed history.
- Buy/sell ratio is unavailable when sell volume is zero and must not report infinity.
- ATR, volatility, and session VWAP require exact contiguous history.
- Missing features must not be interpreted as bullish evidence.
- Timestamp rollovers and timezone boundaries must remain UTC-safe.

## Strategy Edge Cases

- Missing momentum, RSI, VWAP, trend, volume, or flow data produces HOLD.
- RSI above 70 blocks entry even if the remaining score is 5/5.
- A score of 4/5 can produce LONG only when both momentum windows are positive.
- Repeated LONG signals must not generate duplicate paper buys until HOLD occurs.
- A HOLD reset must be recorded per symbol.
- SHORT is reserved for future research and must not imply a live or paper short opening.
- A bearish state may close an existing paper BTC position but must not open an opposite position.

## Paper Exchange Edge Cases

- Market orders require a known latest public price.
- Unsupported symbols must be rejected.
- Negative, zero, and malformed quantities must be rejected.
- Market orders must reject limit prices and limit orders must require a positive limit price.
- Buys must not exceed available USDT cash after execution price and fee.
- Sells must not exceed available BTC.
- Limit buys fill at or below the limit; limit sells fill at or above the limit.
- Crossed limit orders fill at the stated limit price, not the adverse market price.
- There is intentionally no queue, partial-fill, latency, liquidity, or exchange matching-engine model.
- Fees must reduce proceeds for sells and increase cost basis for buys.
- A flat portfolio must have no entry price or unrealized P&L.
- Unrealized P&L must use only the latest public market tick.

## Runtime and API Edge Cases

- Dashboard startup may receive no first snapshot; loading state must remain explicit.
- Event streams must handle client cancellation and server shutdown safely.
- API order submission before a market price exists must return a service-unavailable response.
- The dashboard must never create a second market WebSocket stream.
- The API and Go engine must remain paper-only: no credentials, authenticated endpoints, withdrawals, or real-order execution.
- Frontend API failures must remain visible without clearing the last successful snapshot unexpectedly.

## Migration Parity Risks

- Python uses `Decimal`; Go uses rational and big-float calculations. Formatting and rounding must be equivalent for user-facing values.
- Python and Go timestamps must use UTC consistently.
- Candle close behavior must match at 1-minute and 5-minute boundaries.
- Strategy reasons should describe the exact same conditions in both implementations.
- The Python and Go implementations should not maintain independent live streams during the migration.

## Historical Backtest Edge Cases

- Historical aggregate trades must be processed in nondecreasing trade-time and aggregate-trade-ID order.
- Date-bounded runs may use only earlier ticks for warmup; ticks after the inclusive end time must not affect the report.
- Each signal may use only ticks already processed; no future candles or prices are available to strategy evaluation.
- Market entries use the current replay tick plus configured adverse slippage and fees.
- An open position at end of input is marked to the last observed price; the backtest does not invent a final exit.
- Results depend on the provided dataset and do not establish out-of-sample strategy performance.
- Dataset manifests hash the exact JSONL bytes; changing line endings or whitespace creates a different dataset hash.
- Missing-minute counts describe time gaps between observed trades; they do not assert that the source file is incomplete.
