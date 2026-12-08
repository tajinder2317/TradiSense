// Package strategy implements TradiSense's explainable baseline strategy.
package strategy

import (
	"fmt"
	"math/big"
	"time"

	"tradisense/engine/internal/features"
	"tradisense/engine/internal/market"
)

type SignalAction string

const (
	SignalLong  SignalAction = "LONG"
	SignalShort SignalAction = "SHORT"
	SignalHold  SignalAction = "HOLD"
)

type MarketState string

const (
	MarketBullish MarketState = "BULLISH"
	MarketNeutral MarketState = "NEUTRAL"
	MarketBearish MarketState = "BEARISH"
)

type BaselineStrategyConfig struct {
	MinimumLongScore           int
	MinimumVolumeRatio         market.Decimal
	MinimumBuySellRatio        market.Decimal
	MaximumEntryRSI            market.Decimal
	RequireHoldResetBeforeLong bool
}

func DefaultBaselineStrategyConfig() BaselineStrategyConfig {
	return BaselineStrategyConfig{
		MinimumLongScore:           4,
		MinimumVolumeRatio:         "1.2",
		MinimumBuySellRatio:        "1",
		MaximumEntryRSI:            "70",
		RequireHoldResetBeforeLong: true,
	}
}

type Signal struct {
	Timestamp       time.Time
	Symbol          string
	Action          SignalAction
	SignalStrength  float64
	Score           int
	MaxScore        int
	Reasons         []string
	FeatureSnapshot features.MarketFeatureSnapshot
	MarketState     MarketState
	IsActionable    bool
}

type BaselineStrategy struct {
	Config     BaselineStrategyConfig
	lastAction map[string]SignalAction
}

func NewBaselineStrategy(configs ...BaselineStrategyConfig) (*BaselineStrategy, error) {
	config := DefaultBaselineStrategyConfig()
	if len(configs) > 1 {
		return nil, fmt.Errorf("at most one strategy configuration is allowed")
	}
	if len(configs) == 1 {
		config = configs[0]
	}
	if config.MinimumLongScore < 1 || config.MinimumLongScore > 5 {
		return nil, fmt.Errorf("minimum_long_score must be between 1 and 5")
	}
	return &BaselineStrategy{Config: config, lastAction: make(map[string]SignalAction)}, nil
}

func (strategy *BaselineStrategy) Evaluate(snapshot features.MarketFeatureSnapshot) Signal {
	reasons := make([]string, 0, 8)
	score := 0

	momentumConfirmedState := momentumConfirmed(snapshot, &reasons)
	if momentumConfirmedState {
		score++
	}

	trendConfirmed := trendConfirmed(snapshot, &reasons)
	if trendConfirmed {
		score++
	}

	vwapConfirmed := vwapConfirmed(snapshot, &reasons)
	if vwapConfirmed {
		score++
	}

	volumeConfirmed := volumeConfirmed(snapshot, strategy.Config, &reasons)
	if volumeConfirmed {
		score++
	}

	flowConfirmed := flowConfirmed(snapshot, strategy.Config, &reasons)
	if flowConfirmed {
		score++
	}

	rsiAllowsEntry := rsiAllowsEntry(snapshot, strategy.Config, &reasons)
	marketState := marketStateFor(snapshot, momentumConfirmedState, trendConfirmed)

	qualifiesLong := momentumConfirmedState && score >= strategy.Config.MinimumLongScore && rsiAllowsEntry
	action := SignalHold
	if qualifiesLong {
		action = SignalLong
	}

	previousAction := strategy.lastAction[snapshot.Symbol]
	if previousAction == "" {
		previousAction = SignalHold
	}
	isActionable := action == SignalLong && (!strategy.Config.RequireHoldResetBeforeLong || previousAction != SignalLong)
	if action == SignalLong && !isActionable {
		reasons = append(reasons, "long signal unchanged; paper buy suppressed until HOLD reset")
	}
	strategy.lastAction[snapshot.Symbol] = action

	return Signal{
		Timestamp:       snapshot.Timestamp,
		Symbol:          snapshot.Symbol,
		Action:          action,
		SignalStrength:  float64(score) / 5.0,
		Score:           score,
		MaxScore:        5,
		Reasons:         reasons,
		FeatureSnapshot: snapshot,
		MarketState:     marketState,
		IsActionable:    isActionable,
	}
}

func momentumConfirmed(snapshot features.MarketFeatureSnapshot, reasons *[]string) bool {
	if snapshot.Return1m == nil {
		appendReason(reasons, "1m momentum unavailable")
		return false
	}
	if snapshot.Return5m == nil {
		appendReason(reasons, "5m momentum unavailable")
		return false
	}
	confirmed := decimalGreater(*snapshot.Return1m, "0") && decimalGreater(*snapshot.Return5m, "0")
	if confirmed {
		appendReason(reasons, "positive 1m and 5m momentum")
	} else {
		appendReason(reasons, "momentum is not positive on both 1m and 5m windows")
	}
	return confirmed
}

func appendReason(reasons *[]string, reason string) {
	*reasons = append(*reasons, reason)
}

func trendConfirmed(snapshot features.MarketFeatureSnapshot, reasons *[]string) bool {
	if snapshot.SMA20 == nil || snapshot.SMA50 == nil {
		appendReason(reasons, "trend unavailable because SMA20 or SMA50 is missing")
		return false
	}
	confirmed := decimalGreater(snapshot.Price, *snapshot.SMA20) && decimalGreater(*snapshot.SMA20, *snapshot.SMA50)
	if confirmed {
		appendReason(reasons, "bullish trend: price above SMA20 and SMA20 above SMA50")
	} else {
		appendReason(reasons, "bullish trend not confirmed")
	}
	return confirmed
}

func vwapConfirmed(snapshot features.MarketFeatureSnapshot, reasons *[]string) bool {
	if snapshot.VWAP == nil {
		appendReason(reasons, "VWAP unavailable")
		return false
	}
	if decimalGreater(snapshot.Price, *snapshot.VWAP) {
		appendReason(reasons, "price above VWAP")
		return true
	}
	appendReason(reasons, "price is not above VWAP")
	return false
}

func volumeConfirmed(snapshot features.MarketFeatureSnapshot, config BaselineStrategyConfig, reasons *[]string) bool {
	if snapshot.VolumeRatio == nil {
		appendReason(reasons, "volume ratio unavailable")
		return false
	}
	if decimalGreaterOrEqual(*snapshot.VolumeRatio, config.MinimumVolumeRatio) {
		appendReason(reasons, fmt.Sprintf("volume ratio %s meets %s", *snapshot.VolumeRatio, config.MinimumVolumeRatio))
		return true
	}
	appendReason(reasons, fmt.Sprintf("volume ratio %s is below %s", *snapshot.VolumeRatio, config.MinimumVolumeRatio))
	return false
}

func flowConfirmed(snapshot features.MarketFeatureSnapshot, config BaselineStrategyConfig, reasons *[]string) bool {
	if snapshot.BuySellVolumeRatio == nil {
		appendReason(reasons, "buy/sell volume ratio unavailable")
		return false
	}
	if decimalGreater(*snapshot.BuySellVolumeRatio, config.MinimumBuySellRatio) {
		appendReason(reasons, fmt.Sprintf("buy/sell volume ratio %s exceeds %s", *snapshot.BuySellVolumeRatio, config.MinimumBuySellRatio))
		return true
	}
	appendReason(reasons, fmt.Sprintf("buy/sell volume ratio %s does not exceed %s", *snapshot.BuySellVolumeRatio, config.MinimumBuySellRatio))
	return false
}

func rsiAllowsEntry(snapshot features.MarketFeatureSnapshot, config BaselineStrategyConfig, reasons *[]string) bool {
	if snapshot.RSI14 == nil {
		appendReason(reasons, "RSI unavailable; entry blocked")
		return false
	}
	if decimalGreater(*snapshot.RSI14, config.MaximumEntryRSI) {
		appendReason(reasons, fmt.Sprintf("RSI %s exceeds entry limit %s", *snapshot.RSI14, config.MaximumEntryRSI))
		return false
	}
	appendReason(reasons, fmt.Sprintf("RSI %s is within entry limit", *snapshot.RSI14))
	return true
}

func marketStateFor(snapshot features.MarketFeatureSnapshot, momentumConfirmed, trendConfirmed bool) MarketState {
	if momentumConfirmed && trendConfirmed {
		return MarketBullish
	}
	if snapshot.Return1m != nil && snapshot.Return5m != nil &&
		decimalLess(*snapshot.Return1m, "0") && decimalLess(*snapshot.Return5m, "0") {
		return MarketBearish
	}
	return MarketNeutral
}

func parseDecimal(value market.Decimal) *big.Rat {
	rat, ok := new(big.Rat).SetString(string(value))
	if !ok {
		return new(big.Rat)
	}
	return rat
}

func decimalGreater(left, right market.Decimal) bool {
	return parseDecimal(left).Cmp(parseDecimal(right)) > 0
}

func decimalGreaterOrEqual(left, right market.Decimal) bool {
	return parseDecimal(left).Cmp(parseDecimal(right)) >= 0
}

func decimalLess(left, right market.Decimal) bool {
	return parseDecimal(left).Cmp(parseDecimal(right)) < 0
}
