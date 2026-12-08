// Package features calculates rolling market indicators from local candles.
package features

import (
	"fmt"
	"math/big"
	"strings"
	"time"

	"tradisense/engine/internal/candles"
	"tradisense/engine/internal/market"
)

var (
	zero = market.Decimal("0")
	one  = market.Decimal("1")
)

// MarketFeatureSnapshot is the typed feature vector at a point in time.
// Nil decimal pointers mean the feature is unavailable because history is
// insufficient or the calculation would divide by zero.
type MarketFeatureSnapshot struct {
	Timestamp          time.Time
	Symbol             string
	Price              market.Decimal
	Return1m           *market.Decimal
	Return5m           *market.Decimal
	Current1mVolume    market.Decimal
	Average1mVolume    *market.Decimal
	VolumeRatio        *market.Decimal
	NumberOfTrades     int
	AverageTradeSize   *market.Decimal
	RSI14              *market.Decimal
	SMA20              *market.Decimal
	SMA50              *market.Decimal
	PriceDistanceSMA20 *market.Decimal
	ReturnVolatility20 *market.Decimal
	ATR14              *market.Decimal
	VWAP               *market.Decimal
	PriceDistanceVWAP  *market.Decimal
	BuyVolume          market.Decimal
	SellVolume         market.Decimal
	BuySellVolumeRatio *market.Decimal
}

// MarketFeatures maintains candle history and calculates rolling features.
type MarketFeatures struct {
	aggregator       *candles.Aggregator
	volumeWindow     int
	volatilityWindow int
}

// NewMarketFeatures creates a feature engine. Optional values specify the
// volume and volatility windows; omitted values default to 20.
func NewMarketFeatures(windows ...int) (*MarketFeatures, error) {
	volumeWindow := 20
	volatilityWindow := 20
	if len(windows) > 0 {
		volumeWindow = windows[0]
	}
	if len(windows) > 1 {
		volatilityWindow = windows[1]
	}
	if len(windows) > 2 {
		return nil, fmt.Errorf("at most two rolling windows are allowed")
	}
	if volumeWindow <= 0 || volatilityWindow <= 0 {
		return nil, fmt.Errorf("rolling windows must be positive")
	}

	aggregator, err := candles.NewAggregator(
		[]int64{candles.OneMinuteSeconds, candles.FiveMinutesSeconds},
		1000,
		nil,
	)
	if err != nil {
		return nil, err
	}

	return &MarketFeatures{
		aggregator:       aggregator,
		volumeWindow:     volumeWindow,
		volatilityWindow: volatilityWindow,
	}, nil
}

// NewFeatures is a concise constructor alias.
func NewFeatures(windows ...int) (*MarketFeatures, error) {
	return NewMarketFeatures(windows...)
}

// Update consumes one live tick and returns the feature snapshot after it.
func (features *MarketFeatures) Update(tick market.MarketTick) (MarketFeatureSnapshot, error) {
	features.aggregator.AddTick(tick)
	return features.Snapshot()
}

// Snapshot builds the current snapshot from active and completed 1-minute candles.
func (features *MarketFeatures) Snapshot() (MarketFeatureSnapshot, error) {
	candleList, err := features.aggregator.Candles(candles.OneMinuteSeconds, true)
	if err != nil {
		return MarketFeatureSnapshot{}, err
	}
	current, err := features.aggregator.CurrentCandle(candles.OneMinuteSeconds)
	if err != nil {
		return MarketFeatureSnapshot{}, err
	}
	if current == nil {
		return MarketFeatureSnapshot{}, fmt.Errorf("no ticks have been processed")
	}

	return1m := returnForPeriod(candleList, time.Minute)
	return5m := returnForPeriod(candleList, 5*time.Minute)

	previousCandles := contiguousTail(candleList[:len(candleList)-1], features.volumeWindow)
	var averageVolume *market.Decimal
	if previousCandles != nil {
		total := parseDecimal(zero)
		for _, candle := range previousCandles {
			total.Add(total, parseDecimal(candle.Volume))
		}
		value := decimalDivide(total, big.NewRat(int64(len(previousCandles)), 1))
		averageVolume = &value
	}
	volumeRatio := decimalRatio(current.Volume, averageVolume)

	averageTradeSize := decimalDivide(parseDecimal(current.Volume), big.NewRat(int64(current.NumberOfTrades), 1))
	if current.NumberOfTrades <= 0 {
		averageTradeSize = zero
	}
	var averageTradeSizePtr *market.Decimal
	if current.NumberOfTrades > 0 {
		averageTradeSizePtr = &averageTradeSize
	}

	rsi14 := rsi(candleList, 14)
	sma20 := sma(candleList, 20)
	sma50 := sma(candleList, 50)
	priceDistanceSMA20 := decimalRelative(current.Close, sma20)
	volatility := returnVolatility(candleList, features.volatilityWindow)
	atr14 := atr(candleList, 14)
	vwap := sessionVWAP(candleList, *current)
	priceDistanceVWAP := decimalRelative(current.Close, vwap)
	buySellRatio := decimalRatio(current.BuyVolume, pointerFromDecimal(current.SellVolume))

	return MarketFeatureSnapshot{
		Timestamp:          time.UnixMilli(current.LastTradeTimestamp.UnixMilli()).UTC(),
		Symbol:             current.Symbol,
		Price:              current.Close,
		Return1m:           return1m,
		Return5m:           return5m,
		Current1mVolume:    current.Volume,
		Average1mVolume:    averageVolume,
		VolumeRatio:        volumeRatio,
		NumberOfTrades:     current.NumberOfTrades,
		AverageTradeSize:   averageTradeSizePtr,
		RSI14:              rsi14,
		SMA20:              sma20,
		SMA50:              sma50,
		PriceDistanceSMA20: priceDistanceSMA20,
		ReturnVolatility20: volatility,
		ATR14:              atr14,
		VWAP:               vwap,
		PriceDistanceVWAP:  priceDistanceVWAP,
		BuyVolume:          current.BuyVolume,
		SellVolume:         current.SellVolume,
		BuySellVolumeRatio: buySellRatio,
	}, nil
}

func pointerFromDecimal(value market.Decimal) *market.Decimal {
	return &value
}

func contiguousTail(candleList []candles.Candle, count int) []candles.Candle {
	if len(candleList) < count {
		return nil
	}
	tail := candleList[len(candleList)-count:]
	for i := 1; i < len(tail); i++ {
		if tail[i].Timestamp.Sub(tail[i-1].Timestamp) != time.Minute {
			return nil
		}
	}
	return tail
}

func returnForPeriod(candleList []candles.Candle, period time.Duration) *market.Decimal {
	if len(candleList) < 2 {
		return nil
	}
	current := candleList[len(candleList)-1]
	target := current.Timestamp.Add(-period)
	for i := len(candleList) - 2; i >= 0; i-- {
		if candleList[i].Timestamp.Equal(target) {
			return decimalRelative(current.Close, pointerFromDecimal(candleList[i].Close))
		}
	}
	return nil
}

func sma(candleList []candles.Candle, period int) *market.Decimal {
	window := contiguousTail(candleList, period)
	if window == nil {
		return nil
	}
	total := parseDecimal(zero)
	for _, candle := range window {
		total.Add(total, parseDecimal(candle.Close))
	}
	value := decimalDivide(total, big.NewRat(int64(period), 1))
	return &value
}

func rsi(candleList []candles.Candle, period int) *market.Decimal {
	window := contiguousTail(candleList, period+1)
	if window == nil {
		return nil
	}
	gain := parseDecimal(zero)
	loss := parseDecimal(zero)
	for i := 1; i < len(window); i++ {
		change := new(big.Rat).Sub(parseDecimal(window[i].Close), parseDecimal(window[i-1].Close))
		if change.Sign() > 0 {
			gain.Add(gain, change)
		} else if change.Sign() < 0 {
			loss.Add(loss, new(big.Rat).Neg(change))
		}
	}
	gain.Quo(gain, big.NewRat(int64(period), 1))
	loss.Quo(loss, big.NewRat(int64(period), 1))

	if loss.Sign() == 0 {
		if gain.Sign() > 0 {
			value := market.Decimal("100")
			return &value
		}
		return nil
	}

	relativeStrength := new(big.Rat).Quo(gain, loss)
	denominator := new(big.Rat).Add(big.NewRat(1, 1), relativeStrength)
	rs := new(big.Rat).Quo(big.NewRat(100, 1), denominator)
	value := decimalString(new(big.Rat).Sub(big.NewRat(100, 1), rs))
	return &value
}

func returnVolatility(candleList []candles.Candle, period int) *market.Decimal {
	window := contiguousTail(candleList, period+1)
	if window == nil {
		return nil
	}
	returns := make([]*big.Rat, 0, period)
	for i := 1; i < len(window); i++ {
		value := decimalRelative(window[i].Close, pointerFromDecimal(window[i-1].Close))
		if value == nil {
			return nil
		}
		returns = append(returns, parseDecimal(*value))
	}

	mean := parseDecimal(zero)
	for _, value := range returns {
		mean.Add(mean, value)
	}
	mean.Quo(mean, big.NewRat(int64(len(returns)), 1))

	variance := parseDecimal(zero)
	for _, value := range returns {
		difference := new(big.Rat).Sub(value, mean)
		variance.Add(variance, new(big.Rat).Mul(difference, difference))
	}
	variance.Quo(variance, big.NewRat(int64(len(returns)), 1))

	value := sqrtDecimal(variance)
	return &value
}

func atr(candleList []candles.Candle, period int) *market.Decimal {
	window := contiguousTail(candleList, period+1)
	if window == nil {
		return nil
	}
	total := parseDecimal(zero)
	for i := 1; i < len(window); i++ {
		previous := window[i-1]
		current := window[i]
		range1 := subtract(current.High, current.Low)
		range2 := abs(subtract(current.High, previous.Close))
		range3 := abs(subtract(current.Low, previous.Close))
		trueRange := maxRat(range1, maxRat(range2, range3))
		total.Add(total, trueRange)
	}
	value := decimalDivide(total, big.NewRat(int64(period), 1))
	return &value
}

func sessionVWAP(candleList []candles.Candle, current candles.Candle) *market.Decimal {
	totalVolume := parseDecimal(zero)
	totalNotional := parseDecimal(zero)
	currentYear, currentMonth, currentDay := current.Timestamp.Date()
	for _, candle := range candleList {
		year, month, day := candle.Timestamp.Date()
		if year == currentYear && month == currentMonth && day == currentDay {
			totalVolume.Add(totalVolume, parseDecimal(candle.Volume))
			totalNotional.Add(totalNotional, parseDecimal(candle.Notional))
		}
	}
	if totalVolume.Sign() == 0 {
		return nil
	}
	value := decimalDivide(totalNotional, totalVolume)
	return &value
}

func decimalRelative(value market.Decimal, reference *market.Decimal) *market.Decimal {
	if reference == nil {
		return nil
	}
	referenceRat := parseDecimal(*reference)
	if referenceRat.Sign() == 0 {
		return nil
	}
	result := new(big.Rat).Quo(parseDecimal(value), referenceRat)
	result.Sub(result, big.NewRat(1, 1))
	stringValue := decimalString(result)
	return &stringValue
}

func decimalRatio(value market.Decimal, reference *market.Decimal) *market.Decimal {
	if reference == nil {
		return nil
	}
	referenceRat := parseDecimal(*reference)
	if referenceRat.Sign() == 0 {
		return nil
	}
	result := new(big.Rat).Quo(parseDecimal(value), referenceRat)
	stringValue := decimalString(result)
	return &stringValue
}

func parseDecimal(value market.Decimal) *big.Rat {
	rat, ok := new(big.Rat).SetString(string(value))
	if !ok {
		panic(fmt.Sprintf("invalid market decimal: %q", value))
	}
	return rat
}

func decimalDivide(numerator *big.Rat, denominator *big.Rat) market.Decimal {
	if denominator.Sign() == 0 {
		return zero
	}
	return decimalString(new(big.Rat).Quo(numerator, denominator))
}

func decimalString(value *big.Rat) market.Decimal {
	formatted := value.FloatString(18)
	formatted = strings.TrimRight(formatted, "0")
	formatted = strings.TrimRight(formatted, ".")
	if formatted == "" || formatted == "-" {
		return zero
	}
	return market.Decimal(formatted)
}

func subtract(left, right market.Decimal) *big.Rat {
	return new(big.Rat).Sub(parseDecimal(left), parseDecimal(right))
}

func abs(value *big.Rat) *big.Rat {
	if value.Sign() < 0 {
		return new(big.Rat).Neg(value)
	}
	return new(big.Rat).Set(value)
}

func maxRat(left, right *big.Rat) *big.Rat {
	if left.Cmp(right) >= 0 {
		return new(big.Rat).Set(left)
	}
	return new(big.Rat).Set(right)
}

func sqrtDecimal(value *big.Rat) market.Decimal {
	if value.Sign() <= 0 {
		return zero
	}

	floating := new(big.Float).SetMode(big.ToNearestEven).SetPrec(256).SetRat(value)
	root := new(big.Float).SetPrec(256).Sqrt(floating)
	formatted := root.Text('f', 18)
	formatted = strings.TrimRight(formatted, "0")
	formatted = strings.TrimRight(formatted, ".")
	if formatted == "" || formatted == "-" {
		return zero
	}
	return market.Decimal(formatted)
}
