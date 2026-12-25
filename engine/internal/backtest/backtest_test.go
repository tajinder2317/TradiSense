package backtest

import (
	"strconv"
	"testing"
	"time"

	"tradisense/engine/internal/market"
)

func TestEngineStreamsHistoricalTicksWithoutFutureData(t *testing.T) {
	engine, err := New(DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	first := testTick(time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC), "100", 1)
	signal, decision, err := engine.Update(first)
	if err != nil {
		t.Fatalf("Update(first) error = %v", err)
	}
	if signal.Timestamp.After(time.UnixMilli(first.TradeTime).UTC()) {
		t.Fatalf("signal timestamp %s is later than observed tick %s", signal.Timestamp, time.UnixMilli(first.TradeTime))
	}
	if decision.Order != nil {
		t.Fatalf("first tick created order: %+v", decision.Order)
	}

	second := testTick(time.Date(2025, 1, 1, 11, 59, 59, 0, time.UTC), "99", 2)
	if _, _, err := engine.Update(second); err == nil {
		t.Fatal("Update(out-of-order tick) error = nil, want ordering error")
	}

	report := engine.Report()
	if report.InputTicks != 1 || report.EvaluatedSignals != 1 {
		t.Fatalf("report after one accepted tick = %+v", report)
	}
	if report.StartedAt == nil || report.EndedAt == nil || !report.StartedAt.Equal(*report.EndedAt) {
		t.Fatalf("unexpected one-tick period: started=%v ended=%v", report.StartedAt, report.EndedAt)
	}
	if report.EndingEquity != "10000" || report.NetPnL != "0" || report.MaxDrawdownPercent != "0" {
		t.Fatalf("unexpected one-tick equity metrics: %+v", report)
	}
	if !report.Benchmark.PositionOpened || report.Benchmark.EntryTimestamp == nil || report.Benchmark.ReturnPercent == "0" {
		t.Fatalf("buy-and-hold benchmark did not record its cost-bearing entry: %+v", report.Benchmark)
	}
}

func TestNewRejectsInvalidConfiguration(t *testing.T) {
	cases := []struct {
		name   string
		update func(*Config)
	}{
		{"negative balance", func(config *Config) { config.StartingUSDT = "-1" }},
		{"rational quantity", func(config *Config) { config.PositionQuantity = "1/2" }},
		{"slippage at one", func(config *Config) { config.SlippageRate = "1" }},
		{"end before start", func(config *Config) {
			start := time.Date(2025, 1, 1, 12, 1, 0, 0, time.UTC)
			end := start.Add(-time.Minute)
			config.EvaluationStart = &start
			config.EvaluationEnd = &end
		}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			config := DefaultConfig()
			testCase.update(&config)
			if _, err := New(config); err == nil {
				t.Fatal("New() error = nil, want invalid configuration error")
			}
		})
	}
}

func TestEvaluationWindowUsesEarlierTicksOnlyForWarmup(t *testing.T) {
	config := DefaultConfig()
	base := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	start := base.Add(time.Minute)
	end := base.Add(2 * time.Minute)
	config.EvaluationStart = &start
	config.EvaluationEnd = &end
	engine, err := New(config)
	if err != nil {
		t.Fatal(err)
	}

	for minute := 0; minute <= 2; minute++ {
		if _, _, err := engine.Update(testTick(base.Add(time.Duration(minute)*time.Minute), "100", int64(minute+1))); err != nil {
			t.Fatalf("Update(minute %d) error = %v", minute, err)
		}
	}
	if _, _, err := engine.Update(testTick(base.Add(3*time.Minute), "100", 4)); err != ErrEvaluationComplete {
		t.Fatalf("Update(after evaluation end) error = %v, want ErrEvaluationComplete", err)
	}

	report := engine.Report()
	if report.WarmupTicks != 1 || report.InputTicks != 2 {
		t.Fatalf("warmup/evaluation tick counts = %d/%d, want 1/2", report.WarmupTicks, report.InputTicks)
	}
	if report.StartedAt == nil || !report.StartedAt.Equal(start) || report.EndedAt == nil || !report.EndedAt.Equal(end) {
		t.Fatalf("unexpected evaluated timestamps: start=%v end=%v", report.StartedAt, report.EndedAt)
	}
	if report.Benchmark.EntryTimestamp == nil || !report.Benchmark.EntryTimestamp.Equal(start) {
		t.Fatalf("benchmark entered outside evaluation window: %+v", report.Benchmark)
	}
}

func TestEngineUsesStrategyAndPaperTradingCosts(t *testing.T) {
	config := DefaultConfig()
	config.Strategy.MinimumLongScore = 3
	engine, err := New(config)
	if err != nil {
		t.Fatal(err)
	}

	base := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	var actionableLong bool
	for minute := 0; minute < 60; minute++ {
		price := market.Decimal(strconv.Itoa(100 + minute/3 + minute%3))
		tick := testTick(base.Add(time.Duration(minute)*time.Minute), price, int64(minute+1))
		signal, _, err := engine.Update(tick)
		if err != nil {
			t.Fatalf("Update(minute %d) error = %v", minute, err)
		}
		if signal.IsActionable {
			actionableLong = true
		}
	}

	report := engine.Report()
	if !actionableLong {
		t.Fatalf("fixture did not produce an actionable LONG; report=%+v", report)
	}
	if report.FilledOrders != 1 || !report.FinalAccount.OpenPosition {
		t.Fatalf("expected one filled paper entry, report=%+v", report)
	}
	if report.FinalAccount.TotalEquity == report.StartingEquity {
		t.Fatalf("equity did not reflect configured entry costs: %+v", report)
	}
	if !report.Benchmark.PositionOpened || rat(report.Benchmark.NetPnL).Sign() <= 0 {
		t.Fatalf("expected rising fixed-size buy-and-hold benchmark, got %+v", report.Benchmark)
	}
}

func testTick(timestamp time.Time, price market.Decimal, id int64) market.MarketTick {
	return market.MarketTick{
		EventType:          "aggTrade",
		EventTime:          timestamp.UnixMilli(),
		Symbol:             "BTCUSDT",
		AggregateTradeID:   id,
		Price:              price,
		Quantity:           "0.001",
		FirstTradeID:       id,
		LastTradeID:        id,
		TradeTime:          timestamp.UnixMilli(),
		IsBuyerMarketMaker: false,
	}
}
