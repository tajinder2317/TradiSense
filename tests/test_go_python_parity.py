"""Cross-language parity checks for deterministic market and paper-trading fixtures."""

from __future__ import annotations

import json
import subprocess
from datetime import datetime, timedelta, timezone
from decimal import Decimal
from pathlib import Path

from backend.data.websocket import MarketTick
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
    account = exchange.account_snapshot()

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
    }


def normalize_go_fixture(payload: dict[str, object]) -> dict[str, object]:
    """Convert JSON numbers/strings into stable Python decimal text."""

    snapshot = payload["snapshot"]
    account = payload["account"]
    signal = payload["signal"]
    assert isinstance(snapshot, dict)
    assert isinstance(account, dict)
    assert isinstance(signal, dict)

    snapshot_text = {}
    for key, value in snapshot.items():
        snapshot_text[key] = None if value is None else str(value)

    account_text = {}
    for key, value in account.items():
        if key == "tradeCount":
            account_text[key] = int(value)
        else:
            account_text[key] = str(value) if isinstance(value, (float, str)) else value

    return {
        "snapshot": snapshot_text,
        "signal": signal,
        "account": account_text,
    }


def test_go_python_feature_strategy_and_paper_parity() -> None:
    completed = subprocess.run(
        ["go", "run", "./cmd/parity"],
        cwd=ENGINE_ROOT,
        check=True,
        capture_output=True,
        text=True,
        timeout=30,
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
