package dashboard

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tradisense/engine/internal/features"
	"tradisense/engine/internal/market"
	"tradisense/engine/internal/paper"
	"tradisense/engine/internal/strategy"
)

func testRuntime(t *testing.T) *Runtime {
	t.Helper()
	exchange, err := paper.NewPaperExchange()
	if err != nil {
		t.Fatal(err)
	}
	return NewRuntime(exchange)
}

func TestHealth(t *testing.T) {
	runtime := testRuntime(t)
	request := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	response := httptest.NewRecorder()
	runtime.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	var body map[string]bool
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !body["ok"] {
		t.Fatal("health should report ok")
	}
}

func TestDashboardLoadingState(t *testing.T) {
	runtime := testRuntime(t)
	request := httptest.NewRequest(http.MethodGet, "/api/dashboard", nil)
	response := httptest.NewRecorder()
	runtime.Handler().ServeHTTP(response, request)
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["loading"] != true || body["connected"] != false {
		t.Fatalf("unexpected loading snapshot: %v", body)
	}
}

func TestDashboardSnapshotAndOrder(t *testing.T) {
	runtime := testRuntime(t)
	tick := market.MarketTick{
		EventType: "aggTrade",
		EventTime: time.Now().UnixMilli(),
		Symbol:    "BTCUSDT",
		Price:     "100",
		Quantity:  "1",
		TradeTime: time.Now().UnixMilli(),
	}
	runtime.exchange.OnMarketTick(tick)
	snapshot := features.MarketFeatureSnapshot{
		Timestamp: time.UnixMilli(tick.TradeTime).UTC(),
		Symbol:    "BTCUSDT",
		Price:     "100",
	}
	signal := strategy.Signal{
		Timestamp:   snapshot.Timestamp,
		Symbol:      snapshot.Symbol,
		Action:      strategy.SignalHold,
		MarketState: strategy.MarketNeutral,
		Score:       0,
		MaxScore:    5,
		Reasons:     []string{"waiting for history"},
	}
	runtime.Update(tick, snapshot, signal)

	getRequest := httptest.NewRequest(http.MethodGet, "/api/dashboard", nil)
	getResponse := httptest.NewRecorder()
	runtime.Handler().ServeHTTP(getResponse, getRequest)
	if getResponse.Code != http.StatusOK {
		t.Fatalf("dashboard status = %d", getResponse.Code)
	}

	orderRequest := httptest.NewRequest(http.MethodPost, "/api/orders", strings.NewReader(`{"side":"BUY","quantity":0.001}`))
	orderRequest.Header.Set("Content-Type", "application/json")
	orderResponse := httptest.NewRecorder()
	runtime.Handler().ServeHTTP(orderResponse, orderRequest)
	if orderResponse.Code != http.StatusOK {
		t.Fatalf("order status = %d; body=%s", orderResponse.Code, orderResponse.Body.String())
	}
}

func TestOrderRejectedBeforeSnapshot(t *testing.T) {
	runtime := testRuntime(t)
	request := httptest.NewRequest(http.MethodPost, "/api/orders", strings.NewReader(`{"side":"BUY","quantity":0.001}`))
	response := httptest.NewRecorder()
	runtime.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", response.Code)
	}
}
