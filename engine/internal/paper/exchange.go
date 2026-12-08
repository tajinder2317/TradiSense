package paper

import (
	"fmt"
	"time"

	"tradisense/engine/internal/market"
)

type PaperExchange struct {
	Symbol          string
	SlippageRate    market.Decimal
	FeeRate         market.Decimal
	Portfolio       *PaperPortfolio
	Orders          map[string]*PaperOrder
	Fills           []PaperFill
	latestPrice     *market.Decimal
	latestTimestamp time.Time
}

func NewPaperExchange(options ...func(*PaperExchange)) (*PaperExchange, error) {
	portfolio, err := NewPaperPortfolio()
	if err != nil {
		return nil, err
	}
	exchange := &PaperExchange{
		Symbol:       "BTCUSDT",
		SlippageRate: "0.0002",
		FeeRate:      "0.001",
		Portfolio:    portfolio,
		Orders:       make(map[string]*PaperOrder),
		Fills:        make([]PaperFill, 0),
	}
	for _, option := range options {
		option(exchange)
	}
	if less(exchange.SlippageRate, zeroDecimal) || less(exchange.FeeRate, zeroDecimal) {
		return nil, fmt.Errorf("slippage_rate and fee_rate must be non-negative")
	}
	return exchange, nil
}

func WithPaperPortfolio(portfolio *PaperPortfolio) func(*PaperExchange) {
	return func(e *PaperExchange) { e.Portfolio = portfolio }
}
func WithSymbol(symbol string) func(*PaperExchange) {
	return func(e *PaperExchange) { e.Symbol = symbol }
}
func WithSlippageRate(rate market.Decimal) func(*PaperExchange) {
	return func(e *PaperExchange) { e.SlippageRate = rate }
}
func WithFeeRate(rate market.Decimal) func(*PaperExchange) {
	return func(e *PaperExchange) { e.FeeRate = rate }
}

func (exchange *PaperExchange) OnMarketTick(tick market.MarketTick) []PaperFill {
	if tick.Symbol != exchange.Symbol {
		return nil
	}
	price := tick.Price
	timestamp := time.UnixMilli(tick.TradeTime).UTC()
	exchange.latestPrice = &price
	exchange.latestTimestamp = timestamp

	fills := make([]PaperFill, 0)
	for _, order := range exchange.Orders {
		if order.Status != OrderStatusNew || order.OrderType != OrderTypeLimit || order.LimitPrice == nil {
			continue
		}
		marketable := false
		if order.Side == OrderSideBuy {
			marketable = !greater(tick.Price, *order.LimitPrice)
		} else {
			marketable = !less(tick.Price, *order.LimitPrice)
		}
		if marketable {
			if fill, ok := exchange.attemptFill(order, tick.Price, *order.LimitPrice, timestamp, zeroDecimal); ok {
				fills = append(fills, fill)
			}
		}
	}
	return fills
}

func (exchange *PaperExchange) SubmitOrder(order *PaperOrder) *PaperOrder {
	exchange.Orders[order.OrderID] = order
	if reason := exchange.validationError(order); reason != "" {
		exchange.reject(order, reason)
		return order
	}
	if order.OrderType == OrderTypeMarket {
		if exchange.latestPrice == nil {
			exchange.reject(order, "No market price is available")
			return order
		}
		executionPrice := exchange.marketExecutionPrice(order.Side, *exchange.latestPrice)
		_, _ = exchange.attemptFill(order, *exchange.latestPrice, executionPrice, exchange.latestTimestamp, exchange.SlippageRate)
	}
	return order
}

func (exchange *PaperExchange) AccountSnapshot() PaperAccountSnapshot {
	return exchange.Portfolio.Snapshot(exchange.latestPrice)
}

func (exchange *PaperExchange) validationError(order *PaperOrder) string {
	if order.Symbol != exchange.Symbol {
		return fmt.Sprintf("Unsupported symbol: %s", order.Symbol)
	}
	if !greater(order.Quantity, zeroDecimal) {
		return "Order quantity must be positive"
	}
	if order.OrderType == OrderTypeLimit {
		if order.LimitPrice == nil || !greater(*order.LimitPrice, zeroDecimal) {
			return "Limit orders require a positive limit_price"
		}
	} else if order.LimitPrice != nil {
		return "Market orders cannot specify a limit_price"
	}
	return ""
}

func (exchange *PaperExchange) marketExecutionPrice(side OrderSide, marketPrice market.Decimal) market.Decimal {
	if side == OrderSideBuy {
		return multiply(marketPrice, add(oneDecimal, exchange.SlippageRate))
	}
	return multiply(marketPrice, subtract(oneDecimal, exchange.SlippageRate))
}

func (exchange *PaperExchange) attemptFill(order *PaperOrder, marketPrice, executionPrice market.Decimal, timestamp time.Time, slippage market.Decimal) (PaperFill, bool) {
	fee := multiply(multiply(executionPrice, order.Quantity), exchange.FeeRate)
	if order.Side == OrderSideBuy {
		required := add(multiply(executionPrice, order.Quantity), fee)
		if greater(required, exchange.Portfolio.CashBalance) {
			exchange.reject(order, "Insufficient USDT balance")
			return PaperFill{}, false
		}
	} else if greater(order.Quantity, exchange.Portfolio.BTCQuantity) {
		exchange.reject(order, "Insufficient BTC balance")
		return PaperFill{}, false
	}

	provisional := PaperFill{
		OrderID:        order.OrderID,
		Timestamp:      timestamp,
		Symbol:         order.Symbol,
		Side:           order.Side,
		Quantity:       order.Quantity,
		MarketPrice:    marketPrice,
		ExecutionPrice: executionPrice,
		Fee:            fee,
		Slippage:       slippage,
		RealizedPnL:    zeroDecimal,
	}
	realizedPnL, err := exchange.Portfolio.ApplyFill(provisional)
	if err != nil {
		exchange.reject(order, err.Error())
		return PaperFill{}, false
	}
	provisional.RealizedPnL = realizedPnL
	exchange.Fills = append(exchange.Fills, provisional)
	order.Status = OrderStatusFilled
	return provisional, true
}

func (exchange *PaperExchange) reject(order *PaperOrder, reason string) {
	order.Status = OrderStatusRejected
	order.RejectionReason = reason
}
