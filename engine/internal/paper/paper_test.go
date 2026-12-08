package paper

import (
	"testing"
	"time"

	"tradisense/engine/internal/market"
)

func paperTick(price market.Decimal) market.MarketTick {
	return market.MarketTick{
		EventType: "aggTrade", EventTime: 1735689600000,
		Symbol: "BTCUSDT", AggregateTradeID: 1,
		Price: price, Quantity: "1", FirstTradeID: 1, LastTradeID: 1,
		TradeTime: 1735689600000,
	}
}

func paperOrder(side OrderSide, orderType OrderType, quantity market.Decimal) *PaperOrder {
	order := NewPaperOrder("BTCUSDT", side, orderType, quantity)
	order.Timestamp = time.Unix(1735689600, 0).UTC()
	return &order
}

func testExchange(t *testing.T, starting string, fee, slippage string) *PaperExchange {
	t.Helper()
	portfolio, err := NewPaperPortfolio(market.Decimal(starting))
	if err != nil {
		t.Fatal(err)
	}
	exchange, err := NewPaperExchange(
		WithPaperPortfolio(portfolio),
		WithFeeRate(market.Decimal(fee)),
		WithSlippageRate(market.Decimal(slippage)),
	)
	if err != nil {
		t.Fatal(err)
	}
	exchange.OnMarketTick(paperTick("100"))
	return exchange
}

func TestStartingBalance(t *testing.T) {
	portfolio, _ := NewPaperPortfolio()
	account := portfolio.Snapshot(nil)
	if account.CashBalance != "10000" || account.BTCQuantity != "0" || account.TotalEquity != "10000" {
		t.Fatalf("unexpected starting account: %+v", account)
	}
}

func TestMarketBuyAndSell(t *testing.T) {
	exchange := testExchange(t, "10000", "0", "0")
	buy := paperOrder(OrderSideBuy, OrderTypeMarket, "2")
	exchange.SubmitOrder(buy)
	if buy.Status != OrderStatusFilled {
		t.Fatalf("buy status = %s", buy.Status)
	}
	if exchange.Portfolio.BTCQuantity != "2" || exchange.Portfolio.CashBalance != "9800" {
		t.Fatalf("unexpected portfolio: %+v", exchange.Portfolio)
	}

	sell := paperOrder(OrderSideSell, OrderTypeMarket, "1")
	exchange.SubmitOrder(sell)
	if sell.Status != OrderStatusFilled {
		t.Fatalf("sell status = %s", sell.Status)
	}
	if exchange.Portfolio.BTCQuantity != "1" || exchange.Portfolio.CashBalance != "9900" {
		t.Fatalf("unexpected portfolio after sell: %+v", exchange.Portfolio)
	}
}

func TestFeeAndSlippage(t *testing.T) {
	exchange := testExchange(t, "10000", "0.001", "0.0002")
	buy := paperOrder(OrderSideBuy, OrderTypeMarket, "1")
	exchange.SubmitOrder(buy)
	if buy.Status != OrderStatusFilled {
		t.Fatalf("buy status = %s", buy.Status)
	}
	fill := exchange.Fills[len(exchange.Fills)-1]
	if fill.ExecutionPrice != "100.02" {
		t.Errorf("execution = %q, want 100.02", fill.ExecutionPrice)
	}
	if fill.Fee != "0.10002" {
		t.Errorf("fee = %q, want 0.10002", fill.Fee)
	}
	if exchange.Portfolio.CashBalance != "9899.87998" {
		t.Errorf("cash = %q", exchange.Portfolio.CashBalance)
	}
}

func TestRejectInsufficientUSDTAndBTC(t *testing.T) {
	exchange := testExchange(t, "100", "0", "0")
	buy := paperOrder(OrderSideBuy, OrderTypeMarket, "2")
	exchange.SubmitOrder(buy)
	if buy.Status != OrderStatusRejected {
		t.Fatalf("buy status = %s, want rejected", buy.Status)
	}

	sellExchange := testExchange(t, "10000", "0", "0")
	sell := paperOrder(OrderSideSell, OrderTypeMarket, "1")
	sellExchange.SubmitOrder(sell)
	if sell.Status != OrderStatusRejected {
		t.Fatalf("sell status = %s, want rejected", sell.Status)
	}
}

func TestLimitBuyAndSell(t *testing.T) {
	exchange := testExchange(t, "10000", "0", "0")
	buy := paperOrder(OrderSideBuy, OrderTypeLimit, "1")
	buyLimit := market.Decimal("100")
	buy.LimitPrice = &buyLimit
	exchange.SubmitOrder(buy)
	if buy.Status != OrderStatusNew {
		t.Fatalf("limit buy status = %s, want NEW", buy.Status)
	}
	exchange.OnMarketTick(paperTick("90"))
	if buy.Status != OrderStatusFilled {
		t.Fatalf("limit buy status = %s, want FILLED", buy.Status)
	}

	limitSellExchange := testExchange(t, "10000", "0", "0")
	marketBuy := paperOrder(OrderSideBuy, OrderTypeMarket, "1")
	limitSellExchange.SubmitOrder(marketBuy)
	sell := paperOrder(OrderSideSell, OrderTypeLimit, "1")
	limit := market.Decimal("110")
	sell.LimitPrice = &limit
	limitSellExchange.SubmitOrder(sell)
	if sell.Status != OrderStatusNew {
		t.Fatalf("limit sell status = %s, want NEW", sell.Status)
	}
	limitSellExchange.OnMarketTick(paperTick("120"))
	if sell.Status != OrderStatusFilled {
		t.Fatalf("limit sell status = %s, want FILLED", sell.Status)
	}
}

func TestPortfolioPnL(t *testing.T) {
	exchange := testExchange(t, "10000", "0", "0")
	buy := paperOrder(OrderSideBuy, OrderTypeMarket, "1")
	exchange.SubmitOrder(buy)
	exchange.OnMarketTick(paperTick("110"))
	account := exchange.AccountSnapshot()
	if account.UnrealizedPnL != "10" {
		t.Errorf("unrealized PnL = %q, want 10", account.UnrealizedPnL)
	}

	sell := paperOrder(OrderSideSell, OrderTypeMarket, "1")
	exchange.SubmitOrder(sell)
	account = exchange.AccountSnapshot()
	if account.RealizedPnL != "10" {
		t.Errorf("realized PnL = %q, want 10", account.RealizedPnL)
	}
}

func TestInvalidQuantityAndSymbol(t *testing.T) {
	exchange := testExchange(t, "10000", "0", "0")
	invalid := paperOrder(OrderSideBuy, OrderTypeMarket, "0")
	exchange.SubmitOrder(invalid)
	if invalid.Status != OrderStatusRejected {
		t.Fatal("zero quantity should be rejected")
	}

	wrongSymbol := paperOrder(OrderSideBuy, OrderTypeMarket, "1")
	wrongSymbol.Symbol = "ETHUSDT"
	exchange.SubmitOrder(wrongSymbol)
	if wrongSymbol.Status != OrderStatusRejected {
		t.Fatal("unsupported symbol should be rejected")
	}
}
