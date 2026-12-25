// Package dashboard exposes the Go trading runtime over HTTP and SSE.
package dashboard

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"tradisense/engine/internal/features"
	"tradisense/engine/internal/market"
	"tradisense/engine/internal/paper"
	"tradisense/engine/internal/strategy"
)

type Runtime struct {
	mu          sync.RWMutex
	snapshot    map[string]any
	history     []ChartPoint
	connected   bool
	tickCount   int
	startedAt   time.Time
	exchange    *paper.PaperExchange
	marketState market.ConnectionState
}

type ChartPoint struct {
	Timestamp string  `json:"timestamp"`
	Price     float64 `json:"price"`
}

func NewRuntime(exchange *paper.PaperExchange) *Runtime {
	return &Runtime{
		history:   make([]ChartPoint, 0, 720),
		startedAt: time.Now().UTC(),
		exchange:  exchange,
	}
}

func (runtime *Runtime) Update(tick market.MarketTick, snapshot features.MarketFeatureSnapshot, signal strategy.Signal) {
	account := runtime.exchange.AccountSnapshot()
	price := decimalFloat(snapshot.Price)

	runtime.mu.Lock()
	defer runtime.mu.Unlock()

	runtime.connected = true
	runtime.tickCount++
	runtime.history = append(runtime.history, ChartPoint{
		Timestamp: time.UnixMilli(tick.TradeTime).UTC().Format(time.RFC3339Nano),
		Price:     price,
	})
	if len(runtime.history) > 720 {
		runtime.history = append([]ChartPoint(nil), runtime.history[len(runtime.history)-720:]...)
	}

	historyCopy := append([]ChartPoint(nil), runtime.history...)
	runtime.snapshot = map[string]any{
		"symbol":    snapshot.Symbol,
		"timestamp": snapshot.Timestamp.Format(time.RFC3339Nano),
		"price":     price,
		"connected": true,
		"tickCount": runtime.tickCount,
		"features": map[string]any{
			"return1m":           decimalPointerFloat(snapshot.Return1m),
			"return5m":           decimalPointerFloat(snapshot.Return5m),
			"volumeRatio":        decimalPointerFloat(snapshot.VolumeRatio),
			"rsi":                decimalPointerFloat(snapshot.RSI14),
			"sma20":              decimalPointerFloat(snapshot.SMA20),
			"sma50":              decimalPointerFloat(snapshot.SMA50),
			"vwap":               decimalPointerFloat(snapshot.VWAP),
			"priceDistanceVwap":  decimalPointerFloat(snapshot.PriceDistanceVWAP),
			"buySellVolumeRatio": decimalPointerFloat(snapshot.BuySellVolumeRatio),
			"volatility":         decimalPointerFloat(snapshot.ReturnVolatility20),
			"atr":                decimalPointerFloat(snapshot.ATR14),
			"currentVolume":      decimalFloat(snapshot.Current1mVolume),
			"tradeCount":         snapshot.NumberOfTrades,
		},
		"signal": map[string]any{
			"action":      signal.Action,
			"marketState": signal.MarketState,
			"strength":    signal.SignalStrength,
			"score":       signal.Score,
			"maxScore":    signal.MaxScore,
			"actionable":  signal.IsActionable,
			"reasons":     signal.Reasons,
		},
		"account": map[string]any{
			"cashBalance":       decimalFloat(account.CashBalance),
			"btcQuantity":       decimalFloat(account.BTCQuantity),
			"averageEntryPrice": decimalPointerFloat(account.AverageEntryPrice),
			"realizedPnl":       decimalFloat(account.RealizedPnL),
			"unrealizedPnl":     decimalFloat(account.UnrealizedPnL),
			"totalEquity":       decimalFloat(account.TotalEquity),
			"openPosition":      account.OpenPosition,
			"tradeCount":        account.TradeCount,
		},
		"history": historyCopy,
	}
}

func (runtime *Runtime) Snapshot() map[string]any {
	runtime.mu.RLock()
	defer runtime.mu.RUnlock()
	if runtime.snapshot != nil {
		copy := make(map[string]any, len(runtime.snapshot))
		for key, value := range runtime.snapshot {
			copy[key] = value
		}
		return copy
	}
	account := runtime.exchange.AccountSnapshot()
	return map[string]any{
		"connected": false,
		"loading":   true,
		"symbol":    "BTCUSDT",
		"price":     nil,
		"tickCount": runtime.tickCount,
		"features":  map[string]any{},
		"signal":    nil,
		"account": map[string]any{
			"cashBalance":       decimalFloat(account.CashBalance),
			"btcQuantity":       decimalFloat(account.BTCQuantity),
			"averageEntryPrice": decimalPointerFloat(account.AverageEntryPrice),
			"realizedPnl":       decimalFloat(account.RealizedPnL),
			"unrealizedPnl":     decimalFloat(account.UnrealizedPnL),
			"totalEquity":       decimalFloat(account.TotalEquity),
			"openPosition":      account.OpenPosition,
			"tradeCount":        account.TradeCount,
		},
		"history": []ChartPoint{},
	}
}

func (runtime *Runtime) SetMarketState(state market.ConnectionState) {
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	runtime.connected = state.Connected
	runtime.marketState = state
	if runtime.snapshot != nil {
		runtime.snapshot["connected"] = state.Connected
	}
}

func (runtime *Runtime) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", runtime.index)
	mux.HandleFunc("/api/health", runtime.health)
	mux.HandleFunc("/api/ready", runtime.ready)
	mux.HandleFunc("/api/metrics", runtime.metrics)
	mux.HandleFunc("/api/dashboard", runtime.dashboard)
	mux.HandleFunc("/api/orders", runtime.orders)
	mux.HandleFunc("/api/dashboard/stream", runtime.dashboardStream)
	mux.HandleFunc("/api/events", runtime.events)

	return withCORS(mux)
}

func (runtime *Runtime) index(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"name": "TradiSense API",
		"endpoints": map[string]string{
			"health":          "/api/health",
			"ready":           "/api/ready",
			"metrics":         "/api/metrics",
			"dashboard":       "/api/dashboard",
			"dashboardStream": "/api/dashboard/stream",
			"orders":          "/api/orders",
		},
	})
}

func (runtime *Runtime) health(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	runtime.mu.RLock()
	connected := runtime.connected
	tickCount := runtime.tickCount
	marketState := runtime.marketState
	runtime.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                 true,
		"status":             "healthy",
		"connected":          connected,
		"tickCount":          tickCount,
		"connectionAttempts": marketState.ConnectionAttempts,
		"disconnectCount":    marketState.DisconnectCount,
		"retryInSeconds":     int64(marketState.RetryIn.Seconds()),
		"lastError":          marketState.LastError,
	})
}

func (runtime *Runtime) ready(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	runtime.mu.RLock()
	connected := runtime.connected
	runtime.mu.RUnlock()
	if !connected {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"ready":  false,
			"reason": "market data is not connected",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ready": true})
}

func (runtime *Runtime) metrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	runtime.mu.RLock()
	connected := runtime.connected
	tickCount := runtime.tickCount
	historyCount := len(runtime.history)
	startedAt := runtime.startedAt
	marketState := runtime.marketState
	runtime.mu.RUnlock()
	account := runtime.exchange.AccountSnapshot()
	writeJSON(w, http.StatusOK, map[string]any{
		"connected":          connected,
		"tickCount":          tickCount,
		"historyCount":       historyCount,
		"uptimeSeconds":      int64(time.Since(startedAt).Seconds()),
		"paperTradeCount":    account.TradeCount,
		"paperCashBalance":   decimalFloat(account.CashBalance),
		"paperBtcQuantity":   decimalFloat(account.BTCQuantity),
		"paperTotalEquity":   decimalFloat(account.TotalEquity),
		"connectionAttempts": marketState.ConnectionAttempts,
		"disconnectCount":    marketState.DisconnectCount,
		"retryInSeconds":     int64(marketState.RetryIn.Seconds()),
		"lastError":          marketState.LastError,
	})
}

func (runtime *Runtime) dashboard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, runtime.Snapshot())
}

type orderRequest struct {
	Side     string      `json:"side"`
	Quantity json.Number `json:"quantity"`
}

func (runtime *Runtime) orders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var request orderRequest
	decoder := json.NewDecoder(r.Body)
	decoder.UseNumber()
	if err := decoder.Decode(&request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"detail": "Invalid order request"})
		return
	}
	if runtime.Snapshot()["price"] == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"detail": "Market price is not available"})
		return
	}

	quantityText := request.Quantity.String()
	if _, err := strconv.ParseFloat(quantityText, 64); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"detail": "Quantity must be numeric"})
		return
	}
	quantity, err := strconv.ParseFloat(quantityText, 64)
	if err != nil || quantity <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"detail": "Quantity must be positive"})
		return
	}

	var side paper.OrderSide
	switch request.Side {
	case "BUY":
		side = paper.OrderSideBuy
	case "SELL":
		side = paper.OrderSideSell
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"detail": "Side must be BUY or SELL"})
		return
	}

	order := paper.NewPaperOrder("BTCUSDT", side, paper.OrderTypeMarket, market.Decimal(quantityText))
	result := runtime.exchange.SubmitOrder(&order)
	account := runtime.exchange.AccountSnapshot()
	writeJSON(w, http.StatusOK, map[string]any{
		"status":          result.Status,
		"rejectionReason": result.RejectionReason,
		"account": map[string]any{
			"cashBalance": decimalFloat(account.CashBalance),
			"btcQuantity": decimalFloat(account.BTCQuantity),
			"totalEquity": decimalFloat(account.TotalEquity),
			"tradeCount":  account.TradeCount,
		},
	})
}

func (runtime *Runtime) dashboardStream(w http.ResponseWriter, r *http.Request) {
	runtime.stream(w, r, time.Millisecond*250)
}

func (runtime *Runtime) events(w http.ResponseWriter, r *http.Request) {
	runtime.stream(w, r, time.Second)
}

func (runtime *Runtime) stream(w http.ResponseWriter, r *http.Request, interval time.Duration) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"detail": "Streaming unsupported"})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")

	var lastPayload string
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			snapshot := runtime.Snapshot()
			payload, err := json.Marshal(snapshot)
			if err != nil {
				continue
			}
			payloadText := string(payload)
			if payloadText == lastPayload {
				continue
			}
			lastPayload = payloadText
			fmt.Fprintf(w, "data: %s\n\n", payloadText)
			flusher.Flush()
		}
	}
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "http://localhost:5173")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func decimalFloat(value market.Decimal) float64 {
	parsed, err := strconv.ParseFloat(string(value), 64)
	if err != nil {
		return 0
	}
	return parsed
}

func decimalPointerFloat(value *market.Decimal) any {
	if value == nil {
		return nil
	}
	return decimalFloat(*value)
}
