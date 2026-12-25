// Package backtest replays historical aggregate trades through the production
// feature, strategy, and paper-exchange components.
package backtest

import (
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"tradisense/engine/internal/features"
	"tradisense/engine/internal/market"
	"tradisense/engine/internal/paper"
	"tradisense/engine/internal/strategy"
)

var ErrEvaluationComplete = errors.New("backtest evaluation window is complete")

type Config struct {
	StartingUSDT     market.Decimal
	PositionQuantity market.Decimal
	FeeRate          market.Decimal
	SlippageRate     market.Decimal
	Strategy         strategy.BaselineStrategyConfig
	EvaluationStart  *time.Time
	EvaluationEnd    *time.Time
}

func DefaultConfig() Config {
	return Config{
		StartingUSDT:     "10000",
		PositionQuantity: "0.001",
		FeeRate:          "0.001",
		SlippageRate:     "0.0002",
		Strategy:         strategy.DefaultBaselineStrategyConfig(),
	}
}

type Account struct {
	CashBalance       market.Decimal  `json:"cashBalance"`
	BTCQuantity       market.Decimal  `json:"btcQuantity"`
	AverageEntryPrice *market.Decimal `json:"averageEntryPrice"`
	RealizedPnL       market.Decimal  `json:"realizedPnl"`
	UnrealizedPnL     market.Decimal  `json:"unrealizedPnl"`
	TotalEquity       market.Decimal  `json:"totalEquity"`
	OpenPosition      bool            `json:"openPosition"`
	TradeCount        int             `json:"tradeCount"`
}

type Report struct {
	Symbol                string         `json:"symbol"`
	InputTicks            uint64         `json:"inputTicks"`
	WarmupTicks           uint64         `json:"warmupTicks"`
	EvaluatedSignals      uint64         `json:"evaluatedSignals"`
	ActionableLongSignals uint64         `json:"actionableLongSignals"`
	FilledOrders          uint64         `json:"filledOrders"`
	RejectedOrders        uint64         `json:"rejectedOrders"`
	ClosedTrades          uint64         `json:"closedTrades"`
	WinningTrades         uint64         `json:"winningTrades"`
	LosingTrades          uint64         `json:"losingTrades"`
	StartingEquity        market.Decimal `json:"startingEquity"`
	EndingEquity          market.Decimal `json:"endingEquity"`
	NetPnL                market.Decimal `json:"netPnl"`
	ReturnPercent         market.Decimal `json:"returnPercent"`
	MaxDrawdownPercent    market.Decimal `json:"maxDrawdownPercent"`
	StartedAt             *time.Time     `json:"startedAt"`
	EndedAt               *time.Time     `json:"endedAt"`
	EvaluationStart       *time.Time     `json:"evaluationStart"`
	EvaluationEnd         *time.Time     `json:"evaluationEnd"`
	FinalAccount          Account        `json:"finalAccount"`
	Benchmark             Benchmark      `json:"benchmark"`
	ExcessReturnPercent   market.Decimal `json:"excessReturnPercent"`
}

type Benchmark struct {
	Name           string         `json:"name"`
	PositionOpened bool           `json:"positionOpened"`
	EntryTimestamp *time.Time     `json:"entryTimestamp"`
	StartingEquity market.Decimal `json:"startingEquity"`
	EndingEquity   market.Decimal `json:"endingEquity"`
	NetPnL         market.Decimal `json:"netPnl"`
	ReturnPercent  market.Decimal `json:"returnPercent"`
}

type Engine struct {
	config             Config
	features           *features.MarketFeatures
	strategy           *strategy.BaselineStrategy
	exchange           *paper.PaperExchange
	benchmark          *paper.PaperExchange
	executor           *strategy.PaperSignalExecutor
	report             Report
	lastTradeAt        time.Time
	lastTradeID        int64
	peakEquity         *big.Rat
	maxDrawdown        *big.Rat
	fillCursor         int
	benchmarkAttempted bool
	benchmarkOpened    bool
	benchmarkEntryAt   *time.Time
}

func New(config Config) (*Engine, error) {
	if config.EvaluationStart != nil && config.EvaluationEnd != nil && config.EvaluationEnd.Before(*config.EvaluationStart) {
		return nil, fmt.Errorf("evaluation end must not be earlier than evaluation start")
	}
	if !validDecimal(config.StartingUSDT, false) {
		return nil, fmt.Errorf("starting USDT must be a non-negative decimal")
	}
	if !validDecimal(config.PositionQuantity, true) {
		return nil, fmt.Errorf("position quantity must be a positive decimal")
	}
	if !validDecimal(config.FeeRate, false) || !validDecimal(config.SlippageRate, false) {
		return nil, fmt.Errorf("fee and slippage rates must be non-negative decimals")
	}
	if rat(config.SlippageRate).Cmp(big.NewRat(1, 1)) >= 0 {
		return nil, fmt.Errorf("slippage rate must be less than 1")
	}

	portfolio, err := paper.NewPaperPortfolio(config.StartingUSDT)
	if err != nil {
		return nil, err
	}
	exchange, err := paper.NewPaperExchange(
		paper.WithPaperPortfolio(portfolio),
		paper.WithFeeRate(config.FeeRate),
		paper.WithSlippageRate(config.SlippageRate),
	)
	if err != nil {
		return nil, err
	}
	benchmarkPortfolio, err := paper.NewPaperPortfolio(config.StartingUSDT)
	if err != nil {
		return nil, err
	}
	benchmark, err := paper.NewPaperExchange(
		paper.WithPaperPortfolio(benchmarkPortfolio),
		paper.WithFeeRate(config.FeeRate),
		paper.WithSlippageRate(config.SlippageRate),
	)
	if err != nil {
		return nil, err
	}
	featureEngine, err := features.NewMarketFeatures()
	if err != nil {
		return nil, err
	}
	strategyEngine, err := strategy.NewBaselineStrategy(config.Strategy)
	if err != nil {
		return nil, err
	}
	executor := strategy.NewPaperSignalExecutor(exchange)
	executor.PositionQuantity = string(config.PositionQuantity)

	return &Engine{
		config:      config,
		features:    featureEngine,
		strategy:    strategyEngine,
		exchange:    exchange,
		benchmark:   benchmark,
		executor:    executor,
		peakEquity:  rat(config.StartingUSDT),
		maxDrawdown: new(big.Rat),
		report: Report{
			Symbol:         exchange.Symbol,
			StartingEquity: config.StartingUSDT,
			EndingEquity:   config.StartingUSDT,
		},
	}, nil
}

// Update consumes one historical aggregate trade in event-time order. Features
// and the signal are computed with data through this tick only, then any paper
// order is priced from this tick using configured slippage and fees.
func (engine *Engine) Update(tick market.MarketTick) (strategy.Signal, strategy.ExecutionDecision, error) {
	if tick.Symbol != engine.report.Symbol {
		return strategy.Signal{}, strategy.ExecutionDecision{}, fmt.Errorf("unsupported backtest symbol %q", tick.Symbol)
	}
	tradeAt := time.UnixMilli(tick.TradeTime).UTC()
	if tick.TradeTime <= 0 {
		return strategy.Signal{}, strategy.ExecutionDecision{}, fmt.Errorf("trade timestamp must be positive")
	}
	if tick.EventType != "aggTrade" || !validDecimal(tick.Price, true) || !validDecimal(tick.Quantity, true) {
		return strategy.Signal{}, strategy.ExecutionDecision{}, fmt.Errorf("tick must contain a valid aggTrade event, price, and quantity")
	}
	if !engine.lastTradeAt.IsZero() && (tradeAt.Before(engine.lastTradeAt) ||
		(tradeAt.Equal(engine.lastTradeAt) && tick.AggregateTradeID < engine.lastTradeID)) {
		return strategy.Signal{}, strategy.ExecutionDecision{}, fmt.Errorf("historical trades must be ordered by trade timestamp and aggregate trade ID")
	}
	if engine.config.EvaluationEnd != nil && tradeAt.After(*engine.config.EvaluationEnd) {
		return strategy.Signal{}, strategy.ExecutionDecision{}, ErrEvaluationComplete
	}

	engine.exchange.OnMarketTick(tick)
	snapshot, err := engine.features.Update(tick)
	if err != nil {
		return strategy.Signal{}, strategy.ExecutionDecision{}, err
	}
	signal := engine.strategy.Evaluate(snapshot)
	if engine.config.EvaluationStart != nil && tradeAt.Before(*engine.config.EvaluationStart) {
		engine.report.WarmupTicks++
		engine.lastTradeAt = tradeAt
		engine.lastTradeID = tick.AggregateTradeID
		return signal, strategy.ExecutionDecision{
			Action: strategy.ExecutionHold,
			Reason: "feature and strategy warmup before evaluation window",
		}, nil
	}

	engine.benchmark.OnMarketTick(tick)
	if !engine.benchmarkAttempted {
		engine.benchmarkAttempted = true
		order := paper.NewPaperOrder(engine.report.Symbol, paper.OrderSideBuy, paper.OrderTypeMarket, engine.config.PositionQuantity)
		order.Timestamp = tradeAt
		engine.benchmark.SubmitOrder(&order)
		engine.benchmarkOpened = order.Status == paper.OrderStatusFilled
		if engine.benchmarkOpened {
			entryAt := tradeAt
			engine.benchmarkEntryAt = &entryAt
		}
	}
	decision := engine.executor.Execute(signal)

	if engine.report.InputTicks == 0 {
		startedAt := tradeAt
		engine.report.StartedAt = &startedAt
	}
	endedAt := tradeAt
	engine.report.EndedAt = &endedAt
	engine.report.InputTicks++
	engine.report.EvaluatedSignals++
	if signal.IsActionable {
		engine.report.ActionableLongSignals++
	}
	if decision.Order != nil {
		switch decision.Order.Status {
		case paper.OrderStatusFilled:
			engine.report.FilledOrders++
		case paper.OrderStatusRejected:
			engine.report.RejectedOrders++
		}
	}
	engine.recordEquity()
	engine.lastTradeAt = tradeAt
	engine.lastTradeID = tick.AggregateTradeID
	return signal, decision, nil
}

// Report returns current summary metrics. Any open position is marked to the
// final observed price and is not forcibly closed at the end of the dataset.
func (engine *Engine) Report() Report {
	report := engine.report
	report.EvaluationStart = engine.config.EvaluationStart
	report.EvaluationEnd = engine.config.EvaluationEnd
	account := engine.exchange.AccountSnapshot()
	report.FinalAccount = Account{
		CashBalance:       account.CashBalance,
		BTCQuantity:       account.BTCQuantity,
		AverageEntryPrice: account.AverageEntryPrice,
		RealizedPnL:       account.RealizedPnL,
		UnrealizedPnL:     account.UnrealizedPnL,
		TotalEquity:       account.TotalEquity,
		OpenPosition:      account.OpenPosition,
		TradeCount:        account.TradeCount,
	}
	report.EndingEquity = account.TotalEquity
	report.NetPnL = subtract(report.EndingEquity, report.StartingEquity)
	report.ReturnPercent = percentChange(report.NetPnL, report.StartingEquity)
	maxDrawdownPercent := new(big.Rat).Mul(engine.maxDrawdown, big.NewRat(100, 1))
	report.MaxDrawdownPercent = decimal(maxDrawdownPercent)
	benchmarkAccount := engine.benchmark.AccountSnapshot()
	report.Benchmark = Benchmark{
		Name:           "fixed-size buy-and-hold",
		PositionOpened: engine.benchmarkOpened,
		EntryTimestamp: engine.benchmarkEntryAt,
		StartingEquity: report.StartingEquity,
		EndingEquity:   benchmarkAccount.TotalEquity,
		NetPnL:         subtract(benchmarkAccount.TotalEquity, report.StartingEquity),
	}
	report.Benchmark.ReturnPercent = percentChange(report.Benchmark.NetPnL, report.Benchmark.StartingEquity)
	report.ExcessReturnPercent = subtract(report.ReturnPercent, report.Benchmark.ReturnPercent)
	return report
}

func (engine *Engine) recordEquity() {
	account := engine.exchange.AccountSnapshot()
	equity := rat(account.TotalEquity)
	if equity.Cmp(engine.peakEquity) > 0 {
		engine.peakEquity.Set(equity)
	}
	if engine.peakEquity.Sign() > 0 {
		drawdown := new(big.Rat).Sub(engine.peakEquity, equity)
		drawdown.Quo(drawdown, engine.peakEquity)
		if drawdown.Cmp(engine.maxDrawdown) > 0 {
			engine.maxDrawdown.Set(drawdown)
		}
	}
	for _, fill := range engine.exchange.Fills[engine.fillCursor:] {
		if fill.Side != paper.OrderSideSell {
			continue
		}
		engine.report.ClosedTrades++
		if rat(fill.RealizedPnL).Sign() > 0 {
			engine.report.WinningTrades++
		} else if rat(fill.RealizedPnL).Sign() < 0 {
			engine.report.LosingTrades++
		}
	}
	engine.fillCursor = len(engine.exchange.Fills)
}

func validDecimal(value market.Decimal, positive bool) bool {
	text := string(value)
	if text == "" || strings.TrimSpace(text) != text || strings.Count(text, ".") > 1 {
		return false
	}
	for index, character := range text {
		if character == '.' && index > 0 && index < len(text)-1 {
			continue
		}
		if character < '0' || character > '9' {
			return false
		}
	}
	parsed, ok := new(big.Rat).SetString(text)
	if !ok {
		return false
	}
	if positive {
		return parsed.Sign() > 0
	}
	return parsed.Sign() >= 0
}

func rat(value market.Decimal) *big.Rat {
	parsed, _ := new(big.Rat).SetString(string(value))
	if parsed == nil {
		return new(big.Rat)
	}
	return parsed
}

func subtract(left, right market.Decimal) market.Decimal {
	return decimal(new(big.Rat).Sub(rat(left), rat(right)))
}

func percentChange(change, starting market.Decimal) market.Decimal {
	if rat(starting).Sign() == 0 {
		return "0"
	}
	value := new(big.Rat).Quo(rat(change), rat(starting))
	value.Mul(value, big.NewRat(100, 1))
	return decimal(value)
}

func decimal(value *big.Rat) market.Decimal {
	text := value.FloatString(18)
	text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	if text == "" || text == "-" {
		return "0"
	}
	return market.Decimal(text)
}
