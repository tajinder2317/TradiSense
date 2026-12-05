"""FastAPI application exposing the live paper-trading dashboard state."""

from __future__ import annotations

import asyncio
import json
from collections import deque
from contextlib import asynccontextmanager
from decimal import Decimal
from typing import Any

from fastapi import FastAPI, HTTPException
from fastapi.middleware.cors import CORSMiddleware
from fastapi.responses import StreamingResponse
from pydantic import BaseModel, Field

from backend.data.websocket import MarketDataService
from backend.features.market_features import MarketFeatures
from backend.paper.exchange import PaperExchange
from backend.paper.orders import OrderSide, OrderType, PaperOrder
from backend.strategy.baseline import BaselineStrategy
from backend.strategy.evaluator import PaperSignalExecutor


class ChartPoint(BaseModel):
    timestamp: str
    price: float


class OrderRequest(BaseModel):
    side: str = Field(pattern="^(BUY|SELL)$")
    quantity: float = Field(gt=0)


def decimal_value(value: Decimal | None) -> float | None:
    return None if value is None else float(value)


class DashboardRuntime:
    """Own the one public WebSocket stream and all derived paper-trading state."""

    def __init__(self) -> None:
        self.service = MarketDataService()
        self.features = MarketFeatures()
        self.exchange = PaperExchange()
        self.strategy = BaselineStrategy()
        self.executor = PaperSignalExecutor(self.exchange)
        self.history: deque[ChartPoint] = deque(maxlen=720)
        self.snapshot: dict[str, Any] | None = None
        self.connected = False
        self.tick_count = 0
        self.task: asyncio.Task[None] | None = None

    async def start(self) -> None:
        self.task = asyncio.create_task(self._consume())

    async def stop(self) -> None:
        self.service.stop()
        if self.task:
            self.task.cancel()
            try:
                await self.task
            except asyncio.CancelledError:
                pass

    async def _consume(self) -> None:
        try:
            async for tick in self.service.ticks():
                self.connected = True
                self.tick_count += 1
                snapshot = self.features.update(tick)
                self.exchange.on_market_tick(tick)
                signal = self.strategy.evaluate(snapshot)
                self.executor.execute(signal)

                self.history.append(
                    ChartPoint(timestamp=tick.timestamp.isoformat(), price=float(tick.price))
                )

                account = self.exchange.account_snapshot()
                self.snapshot = {
                    "symbol": snapshot.symbol,
                    "timestamp": snapshot.timestamp.isoformat(),
                    "price": decimal_value(snapshot.price),
                    "connected": self.connected,
                    "tickCount": self.tick_count,
                    "features": {
                        "return1m": decimal_value(snapshot.return_1m),
                        "return5m": decimal_value(snapshot.return_5m),
                        "volumeRatio": decimal_value(snapshot.volume_ratio),
                        "rsi": decimal_value(snapshot.rsi_14),
                        "sma20": decimal_value(snapshot.sma_20),
                        "sma50": decimal_value(snapshot.sma_50),
                        "vwap": decimal_value(snapshot.vwap),
                        "priceDistanceVwap": decimal_value(snapshot.price_distance_vwap),
                        "buySellVolumeRatio": decimal_value(snapshot.buy_sell_volume_ratio),
                        "volatility": decimal_value(snapshot.return_volatility_20),
                        "atr": decimal_value(snapshot.atr_14),
                        "currentVolume": decimal_value(snapshot.current_1m_volume),
                        "tradeCount": snapshot.number_of_trades,
                    },
                    "signal": {
                        "action": signal.action.value,
                        "marketState": signal.market_state.value,
                        "strength": signal.signal_strength,
                        "score": signal.score,
                        "maxScore": signal.max_score,
                        "actionable": signal.is_actionable,
                        "reasons": list(signal.reasons),
                    },
                    "account": {
                        "cashBalance": decimal_value(account.cash_balance),
                        "btcQuantity": decimal_value(account.btc_quantity),
                        "averageEntryPrice": decimal_value(account.average_entry_price),
                        "realizedPnl": decimal_value(account.realized_pnl),
                        "unrealizedPnl": decimal_value(account.unrealized_pnl),
                        "totalEquity": decimal_value(account.total_equity),
                        "openPosition": account.open_position,
                        "tradeCount": account.trade_count,
                    },
                    "history": [point.model_dump() for point in self.history],
                }
        except asyncio.CancelledError:
            raise


runtime = DashboardRuntime()


@asynccontextmanager
async def lifespan(app: FastAPI):
    await runtime.start()
    yield
    await runtime.stop()


app = FastAPI(title="TradiSense", lifespan=lifespan)
app.add_middleware(
    CORSMiddleware,
    allow_origins=["http://localhost:5173", "http://127.0.0.1:5173"],
    allow_methods=["GET", "POST"],
    allow_headers=["*"],
)


@app.get("/api/health")
def health() -> dict[str, bool]:
    return {"ok": True}


@app.get("/api/dashboard")
def dashboard() -> dict[str, Any]:
    if runtime.snapshot is None:
        return {
            "connected": False,
            "loading": True,
            "symbol": "BTCUSDT",
            "price": None,
            "tickCount": runtime.tick_count,
            "features": {},
            "signal": None,
            "account": None,
            "history": [],
        }
    return runtime.snapshot


@app.post("/api/orders")
def submit_order(request: OrderRequest) -> dict[str, Any]:
    if runtime.snapshot is None:
        raise HTTPException(status_code=503, detail="Market price is not available")

    side = OrderSide[request.side]
    order = PaperOrder(
        symbol="BTCUSDT",
        side=side,
        order_type=OrderType.MARKET,
        quantity=Decimal(str(request.quantity)),
    )
    result = runtime.exchange.submit_order(order)
    account = runtime.exchange.account_snapshot()
    return {
        "status": result.status.value,
        "rejectionReason": result.rejection_reason,
        "account": {
            "cashBalance": decimal_value(account.cash_balance),
            "btcQuantity": decimal_value(account.btc_quantity),
            "totalEquity": decimal_value(account.total_equity),
            "tradeCount": account.trade_count,
        },
    }


@app.get("/api/events")
async def event_stream() -> StreamingResponse:
    async def event_generator():
        previous_snapshot = None
        while True:
            if runtime.snapshot != previous_snapshot:
                previous_snapshot = runtime.snapshot
                yield f"data: {json.dumps(runtime.snapshot)}\n\n"
            await asyncio.sleep(1)

    return StreamingResponse(event_generator(), media_type="text/event-stream")


@app.get("/api/dashboard/stream")
async def dashboard_stream():
    async def events():
        last_timestamp = None
        while True:
            snapshot = runtime.snapshot
            timestamp = snapshot.get("timestamp") if snapshot else None
            if snapshot and timestamp != last_timestamp:
                last_timestamp = timestamp
                yield f"data: {json.dumps(snapshot, separators=(',', ':'))}\n\n"
            await asyncio.sleep(0.25)

    return StreamingResponse(events(), media_type="text/event-stream", headers={"Cache-Control": "no-cache", "X-Accel-Buffering": "no"})
