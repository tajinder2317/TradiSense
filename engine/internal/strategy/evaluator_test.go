package strategy

import (
	"testing"
	"time"

	"tradisense/engine/internal/market"
	"tradisense/engine/internal/paper"
)

func executorExchange(t *testing.T) *paper.PaperExchange {
	exchange, err := paper.NewPaperExchange()
	if err != nil {
		t.Fatal(err)
	}
	exchange.OnMarketTick(market.MarketTick{
		EventType: "aggTrade", Symbol: "BTCUSDT", Price: "100", Quantity: "1",
		TradeTime: time.Now().UnixMilli(),
	})
	return exchange
}

func TestExecutorBuysOneFixedPosition(t *testing.T) {
	exchange := executorExchange(t)
	executor := NewPaperSignalExecutor(exchange)
	signal := Signal{Timestamp: time.Now().UTC(), Symbol: "BTCUSDT", Action: SignalLong, IsActionable: true, MarketState: MarketBullish}
	decision := executor.Execute(signal)
	if decision.Action != ExecutionBuy {
		t.Fatalf("action = %s, want BUY", decision.Action)
	}
	if exchange.Portfolio.BTCQuantity != "0.001" {
		t.Fatalf("BTC quantity = %s, want 0.001", exchange.Portfolio.BTCQuantity)
	}
}

func TestExecutorSuppressesRepeatedLong(t *testing.T) {
	exchange := executorExchange(t)
	executor := NewPaperSignalExecutor(exchange)
	signal := Signal{Timestamp: time.Now().UTC(), Symbol: "BTCUSDT", Action: SignalLong, IsActionable: false, MarketState: MarketBullish}
	decision := executor.Execute(signal)
	if decision.Action != ExecutionHold {
		t.Fatalf("action = %s, want HOLD", decision.Action)
	}
}

func TestExecutorClosesExistingBTCOnBearishState(t *testing.T) {
	exchange := executorExchange(t)
	buy := paper.NewPaperOrder("BTCUSDT", paper.OrderSideBuy, paper.OrderTypeMarket, "0.001")
	exchange.SubmitOrder(&buy)
	executor := NewPaperSignalExecutor(exchange)
	signal := Signal{Timestamp: time.Now().UTC(), Symbol: "BTCUSDT", Action: SignalHold, IsActionable: false, MarketState: MarketBearish}
	decision := executor.Execute(signal)
	if decision.Action != ExecutionSell {
		t.Fatalf("action = %s, want SELL", decision.Action)
	}
	if exchange.Portfolio.BTCQuantity != "0" {
		t.Fatal("bearish state should close the paper BTC position")
	}
}

func TestExecutorDoesNotCreateShort(t *testing.T) {
	exchange := executorExchange(t)
	executor := NewPaperSignalExecutor(exchange)
	signal := Signal{Timestamp: time.Now().UTC(), Symbol: "BTCUSDT", Action: SignalHold, IsActionable: false, MarketState: MarketBearish}
	decision := executor.Execute(signal)
	if decision.Action != ExecutionHold {
		t.Fatalf("action = %s, want HOLD", decision.Action)
	}
	if exchange.Portfolio.BTCQuantity != "0" {
		t.Fatal("flat portfolio became short")
	}
}
