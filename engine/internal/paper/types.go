// Package paper implements an in-memory paper-trading simulator.
package paper

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"tradisense/engine/internal/market"
)

type OrderSide string

const (
	OrderSideBuy  OrderSide = "BUY"
	OrderSideSell OrderSide = "SELL"
)

type OrderType string

const (
	OrderTypeMarket OrderType = "MARKET"
	OrderTypeLimit  OrderType = "LIMIT"
)

type OrderStatus string

const (
	OrderStatusNew             OrderStatus = "NEW"
	OrderStatusFilled          OrderStatus = "FILLED"
	OrderStatusPartiallyFilled OrderStatus = "PARTIALLY_FILLED"
	OrderStatusCancelled       OrderStatus = "CANCELLED"
	OrderStatusRejected        OrderStatus = "REJECTED"
)

type PaperOrder struct {
	Symbol          string
	Side            OrderSide
	OrderType       OrderType
	Quantity        market.Decimal
	LimitPrice      *market.Decimal
	OrderID         string
	Timestamp       time.Time
	Status          OrderStatus
	RejectionReason string
}

func NewPaperOrder(symbol string, side OrderSide, orderType OrderType, quantity market.Decimal) PaperOrder {
	return PaperOrder{
		Symbol:    symbol,
		Side:      side,
		OrderType: orderType,
		Quantity:  quantity,
		OrderID:   newOrderID(),
		Timestamp: time.Now().UTC(),
		Status:    OrderStatusNew,
	}
}

func newOrderID() string {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return fmt.Sprintf("paper-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(bytes)
}

type PaperFill struct {
	OrderID        string
	Timestamp      time.Time
	Symbol         string
	Side           OrderSide
	Quantity       market.Decimal
	MarketPrice    market.Decimal
	ExecutionPrice market.Decimal
	Fee            market.Decimal
	Slippage       market.Decimal
	RealizedPnL    market.Decimal
}

type PaperAccountSnapshot struct {
	CashBalance       market.Decimal
	BTCQuantity       market.Decimal
	AverageEntryPrice *market.Decimal
	RealizedPnL       market.Decimal
	UnrealizedPnL     market.Decimal
	TotalEquity       market.Decimal
	OpenPosition      bool
	TradeCount        int
}
