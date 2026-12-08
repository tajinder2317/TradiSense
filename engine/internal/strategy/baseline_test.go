package strategy

import (
	"testing"
	"time"

	"tradisense/engine/internal/features"
	"tradisense/engine/internal/market"
)

func pointerDecimal(value market.Decimal) *market.Decimal { return &value }

func strongSnapshot() features.MarketFeatureSnapshot {
	return features.MarketFeatureSnapshot{
		Timestamp:          time.Unix(1735689600, 0).UTC(),
		Symbol:             "BTCUSDT",
		Price:              "110",
		Return1m:           pointerDecimal("0.01"),
		Return5m:           pointerDecimal("0.02"),
		VolumeRatio:        pointerDecimal("2"),
		RSI14:              pointerDecimal("60"),
		SMA20:              pointerDecimal("105"),
		SMA50:              pointerDecimal("100"),
		VWAP:               pointerDecimal("108"),
		BuySellVolumeRatio: pointerDecimal("2"),
	}
}

func TestStrongBullishSnapshotProducesLong(t *testing.T) {
	strategy, err := NewBaselineStrategy()
	if err != nil {
		t.Fatal(err)
	}
	signal := strategy.Evaluate(strongSnapshot())
	if signal.Action != SignalLong {
		t.Fatalf("action = %s, want LONG", signal.Action)
	}
	if signal.Score != 5 {
		t.Fatalf("score = %d, want 5", signal.Score)
	}
	if !signal.IsActionable {
		t.Fatal("first long signal should be actionable")
	}
}

func TestRepeatedLongIsNotActionable(t *testing.T) {
	strategy, _ := NewBaselineStrategy()
	strategy.Evaluate(strongSnapshot())
	repeated := strategy.Evaluate(strongSnapshot())
	if repeated.Action != SignalLong {
		t.Fatalf("action = %s, want LONG", repeated.Action)
	}
	if repeated.IsActionable {
		t.Fatal("repeated long should be suppressed until HOLD reset")
	}
}

func TestMissingFeaturesProduceHold(t *testing.T) {
	strategy, _ := NewBaselineStrategy()
	snapshot := strongSnapshot()
	snapshot.Return1m = nil
	snapshot.RSI14 = nil
	snapshot.VWAP = nil
	signal := strategy.Evaluate(snapshot)
	if signal.Action != SignalHold {
		t.Fatalf("action = %s, want HOLD", signal.Action)
	}
	if signal.MarketState != MarketNeutral {
		t.Fatalf("market state = %s, want NEUTRAL", signal.MarketState)
	}
}

func TestBearishStateIsNotShort(t *testing.T) {
	strategy, _ := NewBaselineStrategy()
	snapshot := strongSnapshot()
	snapshot.Return1m = pointerDecimal("-0.01")
	snapshot.Return5m = pointerDecimal("-0.02")
	signal := strategy.Evaluate(snapshot)
	if signal.Action != SignalHold {
		t.Fatalf("action = %s, want HOLD", signal.Action)
	}
	if signal.MarketState != MarketBearish {
		t.Fatalf("market state = %s, want BEARISH", signal.MarketState)
	}
}

func TestOverboughtRSIBlocksEntry(t *testing.T) {
	strategy, _ := NewBaselineStrategy()
	snapshot := strongSnapshot()
	snapshot.RSI14 = pointerDecimal("71")
	signal := strategy.Evaluate(snapshot)
	if signal.Action != SignalHold {
		t.Fatalf("action = %s, want HOLD", signal.Action)
	}
}

func TestInvalidMinimumLongScoreIsRejected(t *testing.T) {
	config := DefaultBaselineStrategyConfig()
	config.MinimumLongScore = 6
	if _, err := NewBaselineStrategy(config); err == nil {
		t.Fatal("expected invalid minimum score to fail")
	}
}
