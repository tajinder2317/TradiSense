package paper

import (
	"fmt"

	"tradisense/engine/internal/market"
)

type PaperPortfolio struct {
	CashBalance       market.Decimal
	BTCQuantity       market.Decimal
	AverageEntryPrice *market.Decimal
	RealizedPnL       market.Decimal
	TradeCount        int
}

func NewPaperPortfolio(startingUSDT ...market.Decimal) (*PaperPortfolio, error) {
	starting := market.Decimal("10000")
	if len(startingUSDT) > 1 {
		return nil, fmt.Errorf("at most one starting balance is allowed")
	}
	if len(startingUSDT) == 1 {
		starting = startingUSDT[0]
	}
	if less(starting, zeroDecimal) {
		return nil, fmt.Errorf("starting USDT cannot be negative")
	}
	return &PaperPortfolio{
		CashBalance: starting,
		BTCQuantity: zeroDecimal,
		RealizedPnL: zeroDecimal,
	}, nil
}

func (portfolio *PaperPortfolio) ApplyFill(fill PaperFill) (market.Decimal, error) {
	realizedPnL := zeroDecimal

	if fill.Side == OrderSideBuy {
		totalCost := add(multiply(fill.ExecutionPrice, fill.Quantity), fill.Fee)
		if greater(totalCost, portfolio.CashBalance) {
			return realizedPnL, fmt.Errorf("insufficient USDT for paper fill")
		}

		existingCost := zeroDecimal
		if portfolio.AverageEntryPrice != nil {
			existingCost = multiply(*portfolio.AverageEntryPrice, portfolio.BTCQuantity)
		}
		newQuantity := add(portfolio.BTCQuantity, fill.Quantity)
		if equal(newQuantity, zeroDecimal) {
			return realizedPnL, fmt.Errorf("new BTC quantity cannot be zero")
		}
		costBasisTotal := add(existingCost, totalCost)
		averageEntry, _ := divide(costBasisTotal, newQuantity)
		portfolio.AverageEntryPrice = &averageEntry
		portfolio.CashBalance = subtract(portfolio.CashBalance, totalCost)
		portfolio.BTCQuantity = newQuantity
	} else {
		if greater(fill.Quantity, portfolio.BTCQuantity) {
			return realizedPnL, fmt.Errorf("insufficient BTC for paper fill")
		}
		if portfolio.AverageEntryPrice == nil {
			return realizedPnL, fmt.Errorf("cannot sell a flat paper position")
		}

		netProceeds := subtract(multiply(fill.ExecutionPrice, fill.Quantity), fill.Fee)
		entryCost := multiply(*portfolio.AverageEntryPrice, fill.Quantity)
		realizedPnL = subtract(netProceeds, entryCost)
		portfolio.CashBalance = add(portfolio.CashBalance, netProceeds)
		portfolio.BTCQuantity = subtract(portfolio.BTCQuantity, fill.Quantity)
		portfolio.RealizedPnL = add(portfolio.RealizedPnL, realizedPnL)
		if equal(portfolio.BTCQuantity, zeroDecimal) {
			portfolio.AverageEntryPrice = nil
		}
	}

	portfolio.TradeCount++
	if less(portfolio.CashBalance, zeroDecimal) || less(portfolio.BTCQuantity, zeroDecimal) {
		return realizedPnL, fmt.Errorf("paper portfolio cannot have negative balances")
	}
	return realizedPnL, nil
}

func (portfolio *PaperPortfolio) Snapshot(marketPrice *market.Decimal) PaperAccountSnapshot {
	unrealizedPnL := zeroDecimal
	if portfolio.BTCQuantity != zeroDecimal && portfolio.AverageEntryPrice != nil && marketPrice != nil {
		unrealizedPnL = multiply(subtract(*marketPrice, *portfolio.AverageEntryPrice), portfolio.BTCQuantity)
	}

	markedBTCValue := zeroDecimal
	if marketPrice != nil {
		markedBTCValue = multiply(portfolio.BTCQuantity, *marketPrice)
	}

	return PaperAccountSnapshot{
		CashBalance:       portfolio.CashBalance,
		BTCQuantity:       portfolio.BTCQuantity,
		AverageEntryPrice: portfolio.AverageEntryPrice,
		RealizedPnL:       portfolio.RealizedPnL,
		UnrealizedPnL:     unrealizedPnL,
		TotalEquity:       add(portfolio.CashBalance, markedBTCValue),
		OpenPosition:      portfolio.BTCQuantity != zeroDecimal,
		TradeCount:        portfolio.TradeCount,
	}
}
