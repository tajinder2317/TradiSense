package backtest

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"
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

func TestInspectBuildsReproducibleManifest(t *testing.T) {
	firstAt := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	secondAt := firstAt.Add(2*time.Minute + time.Second)
	data := fmt.Sprintf(
		`{"e":"aggTrade","E":%d,"s":"BTCUSDT","a":1,"p":"100","q":"0.001","f":1,"l":1,"T":%d,"m":false}`+"\n"+
			`{"e":"aggTrade","E":%d,"s":"BTCUSDT","a":2,"p":"101.5","q":"0.002","f":2,"l":2,"T":%d,"m":true}`+"\n",
		firstAt.UnixMilli(), firstAt.UnixMilli(), secondAt.UnixMilli(), secondAt.UnixMilli(),
	)
	manifest, err := Inspect(strings.NewReader(data), "sample.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	wantHash := fmt.Sprintf("%x", sha256.Sum256([]byte(data)))
	if manifest.SHA256 != wantHash || manifest.Source != "sample.jsonl" {
		t.Fatalf("manifest source/hash = %q/%q, want sample.jsonl/%q", manifest.Source, manifest.SHA256, wantHash)
	}
	if manifest.AggregateTrades != 2 || manifest.Symbol != "BTCUSDT" || manifest.DurationSeconds != 121 {
		t.Fatalf("unexpected manifest summary: %+v", manifest)
	}
	if manifest.MinimumPrice != "100" || manifest.MaximumPrice != "101.5" {
		t.Fatalf("unexpected price range: %s-%s", manifest.MinimumPrice, manifest.MaximumPrice)
	}
	if manifest.MinuteGapCount != 1 || manifest.MissingMinuteCount != 1 {
		t.Fatalf("unexpected minute gaps: %+v", manifest)
	}
}

func TestInspectRejectsEmptyAndOutOfOrderDatasets(t *testing.T) {
	if _, err := Inspect(strings.NewReader("\n"), "empty.jsonl"); err == nil {
		t.Fatal("Inspect(empty) error = nil, want empty dataset error")
	}
	first := `{"e":"aggTrade","E":1735732801000,"s":"BTCUSDT","a":2,"p":"101","q":"0.001","f":2,"l":2,"T":1735732801000,"m":false}`
	second := `{"e":"aggTrade","E":1735732800000,"s":"BTCUSDT","a":1,"p":"100","q":"0.001","f":1,"l":1,"T":1735732800000,"m":false}`
	if _, err := Inspect(strings.NewReader(first+"\n"+second+"\n"), "out-of-order.jsonl"); err == nil {
		t.Fatal("Inspect(out of order) error = nil, want ordering error")
	}
}

func TestConvertBinanceVisionCSVNormalizesTimestampPrecision(t *testing.T) {
	csvText := "agg_trade_id,price,quantity,first_trade_id,last_trade_id,transact_time,is_buyer_maker,is_best_match\n" +
		"42,37500.12,0.0025,40,42,1735689600010866,False,True\n" +
		"43,37500.13,0.003,43,43,1735689601010,True,True\n"
	var output bytes.Buffer
	rows, err := ConvertBinanceVisionCSV(strings.NewReader(csvText), &output, "btcusdt")
	if err != nil {
		t.Fatal(err)
	}
	if rows != 2 {
		t.Fatalf("converted rows = %d, want 2", rows)
	}
	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("JSONL line count = %d, want 2", len(lines))
	}
	first, err := market.DecodeAggregateTrade([]byte(lines[0]))
	if err != nil {
		t.Fatal(err)
	}
	second, err := market.DecodeAggregateTrade([]byte(lines[1]))
	if err != nil {
		t.Fatal(err)
	}
	if first.TradeTime != 1735689600010 || second.TradeTime != 1735689601010 {
		t.Fatalf("normalized times = %d, %d", first.TradeTime, second.TradeTime)
	}
	if first.Symbol != "BTCUSDT" || first.Price != "37500.12" || !second.IsBuyerMarketMaker {
		t.Fatalf("unexpected converted ticks: first=%+v second=%+v", first, second)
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
