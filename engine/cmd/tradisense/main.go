// tradisense prints public Binance aggregate trades from the Go engine.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"tradisense/engine/internal/candles"
	"tradisense/engine/internal/config"
	"tradisense/engine/internal/market"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	configuration, err := config.Load(os.Getenv)
	if err != nil {
		slog.Error("invalid public market-data configuration", "error", err)
		os.Exit(1)
	}
	service := market.NewService(configuration.StreamURL)
	aggregator := candles.NewDefaultAggregator()
	ticks := make(chan market.MarketTick)
	go service.Run(ctx, ticks)

	for tick := range ticks {
		fmt.Printf(
			"tick time=%s symbol=%s price=%s quantity=%s aggregate_trade_id=%d buyer_market_maker=%t\n",
			time.UnixMilli(tick.EventTime).UTC().Format(time.RFC3339Nano),
			tick.Symbol,
			tick.Price,
			tick.Quantity,
			tick.AggregateTradeID,
			tick.IsBuyerMarketMaker,
		)

		for _, candle := range aggregator.AddTick(tick) {
			intervalSeconds := candle.Timestamp.Truncate(time.Minute).Add(time.Minute).Unix() - candle.Timestamp.Unix()
			fmt.Printf(
				"candle time=%s symbol=%s open=%s high=%s low=%s close=%s volume=%s trades=%d\n",
				candle.Timestamp.Format(time.RFC3339),
				candle.Symbol,
				candle.Open,
				candle.High,
				candle.Low,
				candle.Close,
				candle.Volume,
				candle.NumberOfTrades,
			)
			_ = intervalSeconds
		}
	}
	if err := ctx.Err(); err != nil && err != context.Canceled {
		slog.Error("market-data service stopped", "error", err)
	}
}
