// parity emits a deterministic cross-language fixture result for validation.
package main

import (
	"encoding/json"
	"os"
	"time"

	"tradisense/engine/internal/candles"
	"tradisense/engine/internal/dashboard"
	"tradisense/engine/internal/features"
	"tradisense/engine/internal/market"
	"tradisense/engine/internal/paper"
	"tradisense/engine/internal/strategy"
)

func decimal(value *market.Decimal) *string {
	if value == nil {
		return nil
	}
	text := string(*value)
	return &text
}

func main() {
	featureEngine, _ := features.NewMarketFeatures()
	strategyEngine, _ := strategy.NewBaselineStrategy()
	paperExchange, _ := paper.NewPaperExchange()
	aggregator := candles.NewDefaultAggregator()
	dashboardRuntime := dashboard.NewRuntime(paperExchange)

	baseMilliseconds := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC).UnixMilli()
	var snapshot features.MarketFeatureSnapshot
	for minute := 0; minute < 50; minute++ {
		price := market.Decimal("100")
		if minute > 0 {
			price = market.Decimal(itoa(100 + minute))
		}
		quantity := market.Decimal("1")
		if minute == 49 {
			quantity = "2"
		}
		tick := market.MarketTick{
			EventType: "aggTrade", EventTime: baseMilliseconds + int64(minute)*60*1000,
			Symbol: "BTCUSDT", AggregateTradeID: int64(minute), Price: price, Quantity: quantity,
			FirstTradeID: int64(minute), LastTradeID: int64(minute),
			TradeTime:          baseMilliseconds + int64(minute)*60*1000,
			IsBuyerMarketMaker: false,
		}
		paperExchange.OnMarketTick(tick)
		aggregator.AddTick(tick)
		snapshot, _ = featureEngine.Update(tick)
		signalAtTick := strategyEngine.Evaluate(snapshot)
		dashboardRuntime.Update(tick, snapshot, signalAtTick)
	}

	signal := strategyEngine.Evaluate(snapshot)
	buy := paper.NewPaperOrder("BTCUSDT", paper.OrderSideBuy, paper.OrderTypeMarket, "0.001")
	buy.Timestamp = snapshot.Timestamp
	paperExchange.SubmitOrder(&buy)
	marketSell := paper.NewPaperOrder("BTCUSDT", paper.OrderSideSell, paper.OrderTypeMarket, "0.001")
	marketSell.Timestamp = snapshot.Timestamp
	paperExchange.SubmitOrder(&marketSell)
	account := paperExchange.AccountSnapshot()

	validPayload := []byte(`{"e":"aggTrade","E":1700000000123,"s":"BTCUSDT","a":42,"p":"37500.12","q":"0.0025","f":40,"l":42,"T":1700000000100,"m":false}`)
	validTick, marketValid := market.DecodeAggregateTrade(validPayload)
	invalidTick, invalidErr := market.DecodeAggregateTrade([]byte(`{"e":"aggTrade","E":1700000000123,"s":"BTCUSDT","a":42,"p":"-1","q":"0.0025","f":40,"l":42,"T":1700000000100,"m":false}`))
	_ = invalidTick

	marketPayload := map[string]any{
		"valid":            marketValid == nil,
		"symbol":           validTick.Symbol,
		"price":            validTick.Price,
		"quantity":         validTick.Quantity,
		"tradeId":          validTick.AggregateTradeID,
		"buyerMarketMaker": validTick.IsBuyerMarketMaker,
		"invalidRejected":  invalidErr != nil,
	}

	fillPayload := make([]map[string]any, 0, len(paperExchange.Fills))
	for _, fill := range paperExchange.Fills {
		fillPayload = append(fillPayload, map[string]any{
			"side":           fill.Side,
			"quantity":       fill.Quantity,
			"marketPrice":    fill.MarketPrice,
			"executionPrice": fill.ExecutionPrice,
			"fee":            fill.Fee,
			"slippage":       fill.Slippage,
			"realizedPnl":    fill.RealizedPnL,
		})
	}

	current1m, _ := aggregator.CurrentCandle(candles.OneMinuteSeconds)
	current5m, _ := aggregator.CurrentCandle(candles.FiveMinutesSeconds)

	payload := map[string]any{
		"snapshot": map[string]any{
			"price": snapshot.Price, "return1m": decimal(snapshot.Return1m), "return5m": decimal(snapshot.Return5m),
			"volumeRatio": decimal(snapshot.VolumeRatio), "rsi": decimal(snapshot.RSI14),
			"sma20": decimal(snapshot.SMA20), "sma50": decimal(snapshot.SMA50),
			"vwap": decimal(snapshot.VWAP), "volatility": decimal(snapshot.ReturnVolatility20),
			"atr": decimal(snapshot.ATR14), "buySellRatio": decimal(snapshot.BuySellVolumeRatio),
		},
		"signal": map[string]any{
			"action": signal.Action, "marketState": signal.MarketState,
			"score": signal.Score, "maxScore": signal.MaxScore,
			"strength": signal.SignalStrength, "actionable": signal.IsActionable,
		},
		"account": map[string]any{
			"cashBalance": account.CashBalance, "btcQuantity": account.BTCQuantity,
			"realizedPnl": account.RealizedPnL, "unrealizedPnl": account.UnrealizedPnL,
			"totalEquity": account.TotalEquity, "tradeCount": account.TradeCount,
		},
		"candles": map[string]any{
			"oneMinute":  candlePayload(current1m),
			"fiveMinute": candlePayload(current5m),
		},
		"dashboard": dashboardRuntime.Snapshot(),
		"market":    marketPayload,
		"fills":     fillPayload,
	}
	_ = json.NewEncoder(os.Stdout).Encode(payload)
}

func candlePayload(candle *candles.Candle) map[string]any {
	if candle == nil {
		return nil
	}
	return map[string]any{
		"timestamp":      candle.Timestamp.Format(time.RFC3339),
		"symbol":         candle.Symbol,
		"open":           candle.Open,
		"high":           candle.High,
		"low":            candle.Low,
		"close":          candle.Close,
		"volume":         candle.Volume,
		"numberOfTrades": candle.NumberOfTrades,
		"notional":       candle.Notional,
		"buyVolume":      candle.BuyVolume,
		"sellVolume":     candle.SellVolume,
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
