"""Cross-language parity checks for deterministic market and paper-trading fixtures."""

from __future__ import annotations

import json
import subprocess
from datetime import datetime, timedelta, timezone
from decimal import Decimal
from pathlib import Path

from backend.data.candles import CandleAggregator
from backend.data.websocket import MarketDataService, MarketTick
from backend.features.market_features import MarketFeatures
from backend.paper.exchange import PaperExchange
from backend.strategy.baseline import BaselineStrategy


ROOT = Path(__file__).resolve().parents[1]
ENGINE_ROOT = ROOT / "engine"
BASE_TIME = datetime(2025, 1, 1, 12, 0, tzinfo=timezone.utc)


def decimal_text(value: Decimal | None) -> str | None:
    return None if value is None else str(value)


def python_fixture() -> dict[str, object]:
    features = MarketFeatures()
    exchange = PaperExchange()
    strategy = BaselineStrategy()
    aggregator = CandleAggregator()

    snapshot = None
    for minute in range(50):
        tick = MarketTick(
            timestamp=BASE_TIME + timedelta(minutes=minute),
            symbol="BTCUSDT",
            price=Decimal(str(100 + minute)),
            quantity=Decimal("2") if minute == 49 else Decimal("1"),
            trade_id=minute,
            is_buyer_market_maker=False,
        )
        snapshot = features.update(tick)
        aggregator.add_tick(tick)
        exchange.on_market_tick(tick)

    assert snapshot is not None
    signal = strategy.evaluate(snapshot)

    from backend.paper.orders import OrderSide, OrderType, PaperOrder

    buy = PaperOrder(
        symbol="BTCUSDT",
        side=OrderSide.BUY,
        order_type=OrderType.MARKET,
        quantity=Decimal("0.001"),
        timestamp=snapshot.timestamp,
    )
    exchange.submit_order(buy)

    sell = PaperOrder(
        symbol="BTCUSDT",
        side=OrderSide.SELL,
        order_type=OrderType.MARKET,
        quantity=Decimal("0.001"),
        timestamp=snapshot.timestamp,
    )
    exchange.submit_order(sell)

    valid_message = b'{"e":"aggTrade","E":1700000000123,"s":"BTCUSDT","a":42,"p":"37500.12","q":"0.0025","f":40,"l":42,"T":1700000000100,"m":false}'
    valid_tick = MarketDataService.parse_aggregate_trade(valid_message)
    invalid_tick = MarketDataService.parse_aggregate_trade(
        '{"e":"aggTrade","E":1700000000123,"s":"BTCUSDT","a":42,"p":"-1","q":"0.0025","f":40,"l":42,"T":1700000000100,"m":false}'
    )
    assert valid_tick is not None

    fill_payload = []
    for fill in exchange.fills:
        fill_payload.append({
            "side": fill.side.value,
            "quantity": str(fill.quantity),
            "marketPrice": str(fill.market_price),
            "executionPrice": str(fill.execution_price),
            "fee": str(fill.fee),
            "slippage": str(fill.slippage),
            "realizedPnl": str(fill.realized_pnl),
        })

    account = exchange.account_snapshot()

    one_minute = aggregator.current_candle(60)
    five_minute = aggregator.current_candle(300)

    def candle_text(candle: object | None) -> dict[str, object] | None:
        if candle is None:
            return None
        return {
            "symbol": candle.symbol,
            "open": str(candle.open),
            "high": str(candle.high),
            "low": str(candle.low),
            "close": str(candle.close),
            "volume": str(candle.volume),
            "numberOfTrades": candle.number_of_trades,
            "notional": str(candle.notional),
            "buyVolume": str(candle.buy_volume),
            "sellVolume": str(candle.sell_volume),
        }

    return {
        "snapshot": {
            "price": str(snapshot.price),
            "return1m": decimal_text(snapshot.return_1m),
            "return5m": decimal_text(snapshot.return_5m),
            "volumeRatio": decimal_text(snapshot.volume_ratio),
            "rsi": decimal_text(snapshot.rsi_14),
            "sma20": decimal_text(snapshot.sma_20),
            "sma50": decimal_text(snapshot.sma_50),
            "vwap": decimal_text(snapshot.vwap),
            "volatility": decimal_text(snapshot.return_volatility_20),
            "atr": decimal_text(snapshot.atr_14),
            "buySellRatio": decimal_text(snapshot.buy_sell_volume_ratio),
        },
        "signal": {
            "action": signal.action.value,
            "marketState": signal.market_state.value,
            "score": signal.score,
            "maxScore": signal.max_score,
            "strength": signal.signal_strength,
            "actionable": signal.is_actionable,
        },
        "account": {
            "cashBalance": str(account.cash_balance),
            "btcQuantity": str(account.btc_quantity),
            "realizedPnl": str(account.realized_pnl),
            "unrealizedPnl": str(account.unrealized_pnl),
            "totalEquity": str(account.total_equity),
            "tradeCount": account.trade_count,
        },
        "candles": {
            "oneMinute": candle_text(one_minute),
            "fiveMinute": candle_text(five_minute),
        },
        "dashboard": {
            "keys": [
                "symbol", "timestamp", "price", "connected", "tickCount",
                "features", "signal", "account", "history",
            ],
        },
        "market": {
            "valid": True,
            "symbol": valid_tick.symbol,
            "price": str(valid_tick.price),
            "quantity": str(valid_tick.quantity),
            "tradeId": valid_tick.trade_id,
            "buyerMarketMaker": valid_tick.is_buyer_market_maker,
            "invalidRejected": invalid_tick is None,
        },
        "fills": fill_payload,
    }


def normalize_go_fixture(payload: dict[str, object]) -> dict[str, object]:
    """Convert JSON numbers/strings into stable Python decimal text."""

    snapshot = payload["snapshot"]
    account = payload["account"]
    signal = payload["signal"]
    candles = payload["candles"]
    dashboard = payload["dashboard"]
    assert isinstance(snapshot, dict)
    assert isinstance(account, dict)
    assert isinstance(signal, dict)
    assert isinstance(candles, dict)
    assert isinstance(dashboard, dict)

    snapshot_text = {}
    for key, value in snapshot.items():
        snapshot_text[key] = None if value is None else str(value)

    account_text = {}
    for key, value in account.items():
        if key == "tradeCount":
            account_text[key] = int(value)
        else:
            account_text[key] = str(value) if isinstance(value, (float, str)) else value

    candle_text = {}
    for interval, candle in candles.items():
        if candle is None:
            candle_text[interval] = None
            continue
        assert isinstance(candle, dict)
        normalized = {}
        for key, value in candle.items():
            if key == "timestamp":
                continue
            if key == "numberOfTrades":
                normalized[key] = int(value)
            elif key in {"symbol"}:
                normalized[key] = str(value)
            else:
                normalized[key] = str(value)
        candle_text[interval] = normalized

    return {
        "snapshot": snapshot_text,
        "signal": signal,
        "account": account_text,
        "candles": candle_text,
        "dashboard": {"keys": sorted(dashboard.keys())},
        "market": payload["market"],
        "fills": payload["fills"],
    }


def test_go_python_feature_strategy_and_paper_parity() -> None:
    completed = subprocess.run(
        ["go", "run", "./cmd/parity"],
        cwd=ENGINE_ROOT,
        check=True,
        capture_output=True,
        text=True,
        timeout=120,
    )
    go_payload = json.loads(completed.stdout)

    python_payload = python_fixture()
    normalized_go = normalize_go_fixture(go_payload)

    # Decimal formatting
    go_account = normalized_go["account"]
    py_account = python_payload["account"]
    assert isinstance(go_account, dict)
    assert isinstance(py_account, dict)
    for key in ("cashBalance", "btcQuantity", "realizedPnl", "unrealizedPnl", "totalEquity"):
        assert Decimal(str(go_account[key])) == Decimal(str(py_account[key])), key
    assert go_account["tradeCount"] == py_account["tradeCount"]

    go_snapshot = normalized_go["snapshot"]
    py_snapshot = python_payload["snapshot"]
    assert isinstance(go_snapshot, dict)
    assert isinstance(py_snapshot, dict)
    tolerance = Decimal("1e-12")
    for key in py_snapshot:
        go_value = go_snapshot[key]
        py_value = py_snapshot[key]
        if py_value is None:
            assert go_value is None, key
        elif key in {"price", "rsi", "sma20", "sma50", "atr", "volumeRatio", "buySellRatio"}:
            assert Decimal(str(go_value)) == Decimal(str(py_value)), key
        else:
            assert abs(Decimal(str(go_value)) - Decimal(str(py_value))) <= tolerance, key

    assert normalized_go["signal"] == python_payload["signal"]

    go_candles = normalized_go["candles"]
    py_candles = python_payload["candles"]
    assert isinstance(go_candles, dict)
    assert isinstance(py_candles, dict)
    for interval in py_candles:
        go_candle = go_candles[interval]
        py_candle = py_candles[interval]
        if py_candle is None:
            assert go_candle is None, interval
        else:
            assert go_candle == py_candle, interval

    go_dashboard = normalized_go["dashboard"]
    py_dashboard = python_payload["dashboard"]
    assert isinstance(go_dashboard, dict)
    assert isinstance(py_dashboard, dict)
    assert sorted(go_dashboard["keys"]) == sorted(py_dashboard["keys"])

    go_market = normalized_go["market"]
    py_market = python_payload["market"]
    assert isinstance(go_market, dict)
    assert isinstance(py_market, dict)
    assert go_market["valid"] == py_market["valid"]
    assert go_market["invalidRejected"] == py_market["invalidRejected"]
    assert go_market["symbol"] == py_market["symbol"]
    assert go_market["tradeId"] == py_market["tradeId"]
    assert go_market["buyerMarketMaker"] == py_market["buyerMarketMaker"]
    assert Decimal(str(go_market["price"])) == Decimal(str(py_market["price"]))
    assert Decimal(str(go_market["quantity"])) == Decimal(str(py_market["quantity"]))

    go_fills = normalized_go["fills"]
    py_fills = python_payload["fills"]
    assert isinstance(go_fills, list)
    assert isinstance(py_fills, list)
    assert len(go_fills) == len(py_fills)
    for go_fill, py_fill in zip(go_fills, py_fills, strict=True):
        assert go_fill["side"] == py_fill["side"]
        for key in ("quantity", "marketPrice", "executionPrice", "fee", "slippage", "realizedPnl"):
            assert Decimal(str(go_fill[key])) == Decimal(str(py_fill[key])), key
