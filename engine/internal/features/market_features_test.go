package features

import (
	"testing"

	"tradisense/engine/internal/market"
)

func featureTick(tradeTimeMillis int64, price, quantity string, buyerMarketMaker bool) market.MarketTick {
	return market.MarketTick{
		EventType:          "aggTrade",
		EventTime:          tradeTimeMillis,
		Symbol:             "BTCUSDT",
		AggregateTradeID:   tradeTimeMillis,
		Price:              market.Decimal(price),
		Quantity:           market.Decimal(quantity),
		FirstTradeID:       tradeTimeMillis,
		LastTradeID:        tradeTimeMillis,
		TradeTime:          tradeTimeMillis,
		IsBuyerMarketMaker: buyerMarketMaker,
	}
}

func TestMissingFeaturesBeforeEnoughHistory(t *testing.T) {
	engine, err := NewMarketFeatures()
	if err != nil {
		t.Fatalf("NewMarketFeatures error: %v", err)
	}

	snapshot, err := engine.Update(featureTick(0, "100", "1", false))
	if err != nil {
		t.Fatalf("Update error: %v", err)
	}
	if snapshot.Return1m != nil || snapshot.Return5m != nil {
		t.Fatal("return features should be unavailable before a complete minute")
	}
	if snapshot.RSI14 != nil || snapshot.SMA20 != nil || snapshot.SMA50 != nil {
		t.Fatal("rolling features should be unavailable before enough history")
	}
	if snapshot.VWAP == nil {
		t.Fatal("session VWAP should be available after the first tick")
	}
	if *snapshot.VWAP != "100" {
		t.Errorf("VWAP = %q, want 100", *snapshot.VWAP)
	}
}

func TestCalculatesReturnsAndVolumes(t *testing.T) {
	engine, err := NewMarketFeatures()
	if err != nil {
		t.Fatalf("NewMarketFeatures error: %v", err)
	}

	for minute := 0; minute < 6; minute++ {
		engine.Update(featureTick(int64(minute*60*1000), "100", "1", false))
	}

	snapshot, err := engine.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot error: %v", err)
	}
	if snapshot.Return1m == nil || snapshot.Return5m == nil {
		t.Fatal("1m and 5m returns should be available")
	}
	if snapshot.Current1mVolume != "1" {
		t.Errorf("current volume = %q, want 1", snapshot.Current1mVolume)
	}
	if snapshot.BuyVolume != "1" || snapshot.SellVolume != "0" {
		t.Errorf("buy/sell volumes = %q/%q, want 1/0", snapshot.BuyVolume, snapshot.SellVolume)
	}
}

func TestCalculatesSMAAndRSIForConsistentGains(t *testing.T) {
	engine, err := NewMarketFeatures()
	if err != nil {
		t.Fatalf("NewMarketFeatures error: %v", err)
	}

	for minute := 0; minute < 20; minute++ {
		price := 100 + minute
		snapshot, err := engine.Update(featureTick(int64(minute*60*1000), itoa(price), "1", false))
		if err != nil {
			t.Fatalf("Update error: %v", err)
		}

		if minute == 19 {
			if snapshot.RSI14 == nil || *snapshot.RSI14 != "100" {
				value := "nil"
				if snapshot.RSI14 != nil {
					value = string(*snapshot.RSI14)
				}
				t.Errorf("RSI14 = %q, want 100", value)
			}
			if snapshot.SMA20 == nil {
				t.Fatal("SMA20 should be available with 20 contiguous candles")
			}
			if snapshot.SMA50 != nil {
				t.Fatal("SMA50 should remain unavailable with only 20 candles")
			}
		}
	}
}

func TestVolumeRatioUsesPreviousCandles(t *testing.T) {
	engine, err := NewMarketFeatures(2, 2)
	if err != nil {
		t.Fatalf("NewMarketFeatures error: %v", err)
	}

	engine.Update(featureTick(0, "100", "2", false))
	engine.Update(featureTick(60*1000, "101", "4", false))
	engine.Update(featureTick(120*1000, "102", "6", false))

	snapshot, err := engine.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot error: %v", err)
	}
	if snapshot.VolumeRatio == nil {
		t.Fatal("expected volume ratio")
	}
	if *snapshot.VolumeRatio != "2" {
		t.Errorf("volume ratio = %q, want 2", *snapshot.VolumeRatio)
	}
}

func TestRollingWindowsMustBePositive(t *testing.T) {
	if _, err := NewMarketFeatures(0); err == nil {
		t.Fatal("expected zero volume window to fail")
	}
	if _, err := NewMarketFeatures(20, -1); err == nil {
		t.Fatal("expected negative volatility window to fail")
	}
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	var digits [20]byte
	index := len(digits)
	for value > 0 {
		index--
		digits[index] = byte('0' + value%10)
		value /= 10
	}
	if negative {
		index--
		digits[index] = '-'
	}
	return string(digits[index:])
}
