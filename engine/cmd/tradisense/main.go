// tradisense prints public Binance aggregate trades from the Go engine.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"tradisense/engine/internal/candles"
	"tradisense/engine/internal/config"
	"tradisense/engine/internal/dashboard"
	"tradisense/engine/internal/features"
	"tradisense/engine/internal/market"
	"tradisense/engine/internal/paper"
	"tradisense/engine/internal/strategy"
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
	featureEngine, err := features.NewMarketFeatures()
	if err != nil {
		slog.Error("could not initialize market feature engine", "error", err)
		os.Exit(1)
	}
	strategyEngine, err := strategy.NewBaselineStrategy()
	if err != nil {
		slog.Error("could not initialize baseline strategy", "error", err)
		os.Exit(1)
	}
	paperExchange, err := paper.NewPaperExchange()
	if err != nil {
		slog.Error("could not initialize paper exchange", "error", err)
		os.Exit(1)
	}
	paperExecutor := strategy.NewPaperSignalExecutor(paperExchange)
	dashboardRuntime := dashboard.NewRuntime(paperExchange)
	service.OnStateChange = dashboardRuntime.SetMarketState
	httpAddress := os.Getenv("TRADISENSE_HTTP_ADDR")
	if httpAddress == "" {
		httpAddress = "127.0.0.1:8000"
	}
	httpServer := &http.Server{
		Addr:              httpAddress,
		Handler:           dashboardRuntime.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		slog.Info("dashboard API listening", "address", httpAddress)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("dashboard API stopped", "error", err)
		}
	}()
	defer func() {
		shutdownContext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownContext)
	}()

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

		paperExchange.OnMarketTick(tick)

		if snapshot, err := featureEngine.Update(tick); err != nil {
			slog.Error("could not update market feature engine", "error", err)
		} else {
			signal := strategyEngine.Evaluate(snapshot)
			fmt.Printf(
				"strategy action=%s market_state=%s score=%d/%d strength=%.2f actionable=%t\n",
				signal.Action,
				signal.MarketState,
				signal.Score,
				signal.MaxScore,
				signal.SignalStrength,
				signal.IsActionable,
			)
			decision := paperExecutor.Execute(signal)
			fmt.Printf("paper action=%s reason=%s\n", decision.Action, decision.Reason)
			account := paperExchange.AccountSnapshot()
			fmt.Printf("paper cash=%s btc=%s equity=%s realized_pnl=%s unrealized_pnl=%s\n", account.CashBalance, account.BTCQuantity, account.TotalEquity, account.RealizedPnL, account.UnrealizedPnL)
			dashboardRuntime.Update(tick, snapshot, signal)
		}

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
