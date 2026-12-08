package strategy

import (
	"tradisense/engine/internal/market"
	"tradisense/engine/internal/paper"
)

type ExecutionAction string

const (
	ExecutionBuy  ExecutionAction = "BUY"
	ExecutionSell ExecutionAction = "SELL"
	ExecutionHold ExecutionAction = "HOLD"
)

type ExecutionDecision struct {
	Action ExecutionAction
	Reason string
	Order  *paper.PaperOrder
}

type PaperSignalExecutor struct {
	Exchange         *paper.PaperExchange
	PositionQuantity string
}

func NewPaperSignalExecutor(exchange *paper.PaperExchange) *PaperSignalExecutor {
	return &PaperSignalExecutor{
		Exchange:         exchange,
		PositionQuantity: "0.001",
	}
}

func (executor *PaperSignalExecutor) Execute(signal Signal) ExecutionDecision {
	holdingBTC := executor.Exchange.Portfolio.BTCQuantity != "0"

	if signal.Action == SignalLong {
		if !signal.IsActionable {
			return ExecutionDecision{ExecutionHold, "LONG state is unchanged; duplicate paper buy suppressed", nil}
		}
		if holdingBTC {
			return ExecutionDecision{ExecutionHold, "LONG signal received while BTC is already held", nil}
		}
		order := paper.NewPaperOrder(signal.Symbol, paper.OrderSideBuy, paper.OrderTypeMarket, market.Decimal(executor.PositionQuantity))
		order.Timestamp = signal.Timestamp
		executor.Exchange.SubmitOrder(&order)
		return ExecutionDecision{ExecutionBuy, "LONG paper entry", &order}
	}

	if signal.MarketState == MarketBearish && holdingBTC {
		quantity := executor.Exchange.Portfolio.BTCQuantity
		order := paper.NewPaperOrder(signal.Symbol, paper.OrderSideSell, paper.OrderTypeMarket, quantity)
		order.Timestamp = signal.Timestamp
		executor.Exchange.SubmitOrder(&order)
		return ExecutionDecision{ExecutionSell, "SELL_EXECUTION_SIGNAL: close existing BTC on bearish market state", &order}
	}

	return ExecutionDecision{ExecutionHold, "No permitted spot paper action for this signal", nil}
}
