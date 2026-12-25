package dashboard

import (
	"encoding/json"
	"fmt"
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
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["ok"] != true || body["status"] != "healthy" {
		t.Fatalf("unexpected health payload: %v", body)
	}
}

func TestRootListsAPIEndpoints(t *testing.T) {
	runtime := testRuntime(t)
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()
	runtime.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	var body struct {
		Name      string            `json:"name"`
		Endpoints map[string]string `json:"endpoints"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Name != "TradiSense API" || body.Endpoints["health"] != "/api/health" {
		t.Fatalf("unexpected API index response: %+v", body)
	}
}

func TestReadyAndMetrics(t *testing.T) {
	runtime := testRuntime(t)

	readyRequest := httptest.NewRequest(http.MethodGet, "/api/ready", nil)
	readyResponse := httptest.NewRecorder()
	runtime.Handler().ServeHTTP(readyResponse, readyRequest)
	if readyResponse.Code != http.StatusServiceUnavailable {
		t.Fatalf("initial ready status = %d, want 503", readyResponse.Code)
	}

	metricsRequest := httptest.NewRequest(http.MethodGet, "/api/metrics", nil)
	metricsResponse := httptest.NewRecorder()
	runtime.Handler().ServeHTTP(metricsResponse, metricsRequest)
	if metricsResponse.Code != http.StatusOK {
		t.Fatalf("metrics status = %d, want 200", metricsResponse.Code)
	}
	var metrics map[string]any
	if err := json.Unmarshal(metricsResponse.Body.Bytes(), &metrics); err != nil {
		t.Fatal(err)
	}
	if metrics["connected"] != false || metrics["tickCount"] != float64(0) {
		t.Fatalf("unexpected metrics payload: %v", metrics)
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
	account, ok := body["account"].(map[string]any)
	if !ok {
		t.Fatalf("loading snapshot account is missing: %v", body)
	}
	if account["cashBalance"] != float64(10000) {
		t.Fatalf("unexpected loading cash balance: %v", account)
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

func TestAggregateTradeFeaturePaperDashboardIntegration(t *testing.T) {
	exchange, err := paper.NewPaperExchange()
	if err != nil {
		t.Fatal(err)
	}
	featureEngine, err := features.NewMarketFeatures()
	if err != nil {
		t.Fatal(err)
	}
	strategyEngine, err := strategy.NewBaselineStrategy()
	if err != nil {
		t.Fatal(err)
	}
	runtime := NewRuntime(exchange)

	baseTime := time.Unix(1735689600, 0).UnixMilli()
	for minute := 0; minute < 50; minute++ {
		payload := fmt.Sprintf(
			`{"e":"aggTrade","E":%d,"s":"BTCUSDT","a":%d,"p":"%d","q":"1","f":%d,"l":%d,"T":%d,"m":false}`,
			baseTime+int64(minute)*60_000,
			minute,
			100+minute,
			minute,
			minute,
			baseTime+int64(minute)*60_000,
		)
		tick, err := market.DecodeAggregateTrade([]byte(payload))
		if err != nil {
			t.Fatalf("decode tick %d: %v", minute, err)
		}
		exchange.OnMarketTick(tick)
		snapshot, err := featureEngine.Update(tick)
		if err != nil {
			t.Fatalf("update features %d: %v", minute, err)
		}
		signal := strategyEngine.Evaluate(snapshot)
		runtime.Update(tick, snapshot, signal)
	}

	dashboardRequest := httptest.NewRequest(http.MethodGet, "/api/dashboard", nil)
	dashboardResponse := httptest.NewRecorder()
	runtime.Handler().ServeHTTP(dashboardResponse, dashboardRequest)
	if dashboardResponse.Code != http.StatusOK {
		t.Fatalf("dashboard status = %d", dashboardResponse.Code)
	}

	var dashboardPayload map[string]any
	if err := json.Unmarshal(dashboardResponse.Body.Bytes(), &dashboardPayload); err != nil {
		t.Fatal(err)
	}
	if dashboardPayload["connected"] != true || dashboardPayload["tickCount"] != float64(50) {
		t.Fatalf("unexpected integration snapshot: %v", dashboardPayload)
	}

	orderRequest := httptest.NewRequest(http.MethodPost, "/api/orders", strings.NewReader(`{"side":"BUY","quantity":0.001}`))
	orderRequest.Header.Set("Content-Type", "application/json")
	orderResponse := httptest.NewRecorder()
	runtime.Handler().ServeHTTP(orderResponse, orderRequest)
	if orderResponse.Code != http.StatusOK {
		t.Fatalf("order status = %d; body=%s", orderResponse.Code, orderResponse.Body.String())
	}

	account := exchange.AccountSnapshot()
	if account.BTCQuantity == "0" || account.TradeCount != 1 {
		t.Fatalf("unexpected paper account after integration: %+v", account)
	}

	var orderPayload map[string]any
	if err := json.Unmarshal(orderResponse.Body.Bytes(), &orderPayload); err != nil {
		t.Fatal(err)
	}
	if orderPayload["status"] != "FILLED" {
		t.Fatalf("unexpected order response: %v", orderPayload)
	}
}

func TestConnectionStateIsExposed(t *testing.T) {
	runtime := testRuntime(t)
	runtime.SetMarketState(market.ConnectionState{
		Connected:          false,
		ConnectionAttempts: 3,
		DisconnectCount:    2,
		RetryIn:            8 * time.Second,
		LastError:          "dial timeout",
	})

	healthRequest := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	healthResponse := httptest.NewRecorder()
	runtime.Handler().ServeHTTP(healthResponse, healthRequest)

	var health map[string]any
	if err := json.Unmarshal(healthResponse.Body.Bytes(), &health); err != nil {
		t.Fatal(err)
	}
	if health["connected"] != false || health["connectionAttempts"] != float64(3) {
		t.Fatalf("unexpected health state: %v", health)
	}
	if health["disconnectCount"] != float64(2) || health["retryInSeconds"] != float64(8) {
		t.Fatalf("unexpected retry metrics: %v", health)
	}

	metricsRequest := httptest.NewRequest(http.MethodGet, "/api/metrics", nil)
	metricsResponse := httptest.NewRecorder()
	runtime.Handler().ServeHTTP(metricsResponse, metricsRequest)
	var metrics map[string]any
	if err := json.Unmarshal(metricsResponse.Body.Bytes(), &metrics); err != nil {
		t.Fatal(err)
	}
	if metrics["lastError"] != "dial timeout" {
		t.Fatalf("unexpected metrics payload: %v", metrics)
	}
}
