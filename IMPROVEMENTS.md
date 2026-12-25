# TradiSense Improvements and Recommendations

## Implemented: accurate market connection metrics

The operator endpoints expose `connectionAttempts`, `disconnectCount`,
`retryInSeconds`, and `lastError`. These counters should describe separate
events so operators can distinguish an unavailable exchange from an unstable
established connection.

- `connectionAttempts` is cumulative for the lifetime of the process and
  increments immediately before each dial attempt. A successful connection
  does not reset it.
- `disconnectCount` increments only when an established connection ends while
  the service is still running. Failed dials and intentional context shutdown
  do not count as disconnects.
- `retryInSeconds` describes the pending reconnect delay, and is zero while
  connected or stopped.
- `lastError` records the latest dial or unexpected read failure and clears
  after a successful connection.

The Go WebSocket service now follows these semantics. This makes health and
metrics useful for diagnosing network failures and avoids reporting a failed
dial as a dropped established connection.

## Recommended next improvements

1. **Keep final checks repeatable.** CI runs deterministic Python, Go,
   frontend, and browser checks. Treat public Binance connectivity as a
   separate operator smoke check because CI may not have network access.
2. **Review Python reference value periodically.** The Python live server and
   FastAPI dependencies are retired. Keep behavioral modules while the parity
   suite uses them; migrate or remove that coverage in a separate change if
   the reference stops providing value.
3. **Keep research claims bounded.** Backtesting and strategy validation are
   not implemented. Continue labeling the baseline as an unvalidated paper
   research rule until historical simulation, fee/slippage modeling, and
   out-of-sample evaluation are designed and completed.

## Current completion estimate

The documented V0.1 paper-only scope has passed the final deterministic checks
and recorded live runtime smoke validation. Backtesting and strategy research
are separate future scope and do not have a reliable estimate until their
requirements are defined.
