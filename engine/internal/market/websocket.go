package market

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const DefaultBTCUSDTAggregateTradeURL = "wss://stream.binance.com:9443/ws/btcusdt@aggTrade"

type WebSocketConnection interface {
	ReadMessage() (messageType int, payload []byte, err error)
	Close() error
}

type WebSocketDialer interface {
	DialContext(ctx context.Context, url string) (WebSocketConnection, error)
}

type gorillaDialer struct {
	dialer *websocket.Dialer
}

func (dialer gorillaDialer) DialContext(
	ctx context.Context,
	url string,
) (WebSocketConnection, error) {
	connection, _, err := dialer.dialer.DialContext(
		ctx,
		url,
		http.Header{},
	)
	if err != nil {
		return nil, err
	}

	return connection, nil
}

type BackoffWaiter func(ctx context.Context, duration time.Duration) error

type Service struct {
	URL                   string
	Dialer                WebSocketDialer
	Logger                *slog.Logger
	InitialBackoff        time.Duration
	MaxBackoff            time.Duration
	StableConnectionAfter time.Duration
	Wait                  BackoffWaiter
	Now                   func() time.Time
	OnStateChange         ConnectionStateListener

	stateMu sync.RWMutex
	state   ConnectionState
}

func NewService(url string) *Service {
	if url == "" {
		url = DefaultBTCUSDTAggregateTradeURL
	}

	netDialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	wsDialer := *websocket.DefaultDialer
	wsDialer.NetDialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		return netDialer.DialContext(ctx, "tcp4", address)
	}

	return &Service{
		URL: url,
		Dialer: gorillaDialer{
			dialer: &wsDialer,
		},
		Logger:                slog.Default(),
		InitialBackoff:        time.Second,
		MaxBackoff:            30 * time.Second,
		StableConnectionAfter: 10 * time.Second,
		Wait:                  waitForBackoff,
		Now:                   time.Now,
	}
}

func (service *Service) Run(
	ctx context.Context,
	ticks chan<- MarketTick,
) {
	defer close(ticks)

	backoff := service.InitialBackoff

	for ctx.Err() == nil {
		service.updateState(func(state *ConnectionState) {
			state.ConnectionAttempts++
		})

		connection, err := service.Dialer.DialContext(
			ctx,
			service.URL,
		)

		if err != nil {
			service.Logger.Warn(
				"public WebSocket connection failed",
				"error",
				err,
				"retry_in",
				backoff,
			)

			service.updateState(func(state *ConnectionState) {
				state.Connected = false
				state.RetryIn = backoff
				state.LastError = err.Error()
			})

			if !service.wait(ctx, backoff) {
				service.updateState(func(state *ConnectionState) {
					state.RetryIn = 0
				})
				return
			}

			backoff = nextBackoff(
				backoff,
				service.MaxBackoff,
			)

			continue
		}

		connectedAt := service.Now()

		service.Logger.Info(
			"public WebSocket connection established",
			"url",
			service.URL,
		)

		service.updateState(func(state *ConnectionState) {
			state.Connected = true
			state.RetryIn = 0
			state.LastError = ""
			state.LastConnectedAt = connectedAt
		})

		err = service.readConnectionWithCancellation(
			ctx,
			connection,
			ticks,
		)

		_ = connection.Close()

		if ctx.Err() != nil {
			service.updateState(func(state *ConnectionState) {
				state.Connected = false
				state.RetryIn = 0
			})
			return
		}

		if service.Now().Sub(connectedAt) >= service.StableConnectionAfter {
			backoff = service.InitialBackoff
		} else {
			backoff = nextBackoff(
				backoff,
				service.MaxBackoff,
			)
		}

		service.Logger.Warn(
			"public WebSocket disconnected",
			"error",
			err,
			"retry_in",
			backoff,
		)

		service.updateState(func(state *ConnectionState) {
			state.Connected = false
			state.DisconnectCount++
			state.RetryIn = backoff
			state.LastError = err.Error()
			state.LastDisconnectedAt = service.Now()
		})

		if !service.wait(ctx, backoff) {
			service.updateState(func(state *ConnectionState) {
				state.RetryIn = 0
			})
			return
		}
	}
}

func (service *Service) readConnectionWithCancellation(
	ctx context.Context,
	connection WebSocketConnection,
	ticks chan<- MarketTick,
) error {
	closed := make(chan struct{})

	var closeOnce sync.Once
	closeConnection := func() {
		closeOnce.Do(func() {
			_ = connection.Close()
		})
	}

	go func() {
		select {
		case <-ctx.Done():
			closeConnection()

		case <-closed:
		}
	}()

	defer close(closed)

	return service.readConnection(
		ctx,
		connection,
		ticks,
	)
}

func (service *Service) readConnection(
	ctx context.Context,
	connection WebSocketConnection,
	ticks chan<- MarketTick,
) error {
	for {
		messageType, payload, err := connection.ReadMessage()

		if err != nil {
			return fmt.Errorf(
				"read public WebSocket message: %w",
				err,
			)
		}

		if messageType != websocket.TextMessage {
			service.Logger.Warn(
				"ignoring non-text public WebSocket message",
			)

			continue
		}

		tick, err := DecodeAggregateTrade(payload)

		if err != nil {
			service.Logger.Warn(
				"ignoring malformed public WebSocket message",
				"error",
				err,
			)

			continue
		}

		select {
		case ticks <- tick:

		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (service *Service) wait(
	ctx context.Context,
	duration time.Duration,
) bool {
	if duration <= 0 {
		return ctx.Err() == nil
	}

	if err := service.Wait(ctx, duration); err != nil {
		return !errors.Is(err, context.Canceled) &&
			ctx.Err() == nil
	}

	return ctx.Err() == nil
}

func waitForBackoff(
	ctx context.Context,
	duration time.Duration,
) error {
	timer := time.NewTimer(duration)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()

	case <-timer.C:
		return nil
	}
}

func nextBackoff(
	current time.Duration,
	maximum time.Duration,
) time.Duration {
	if current <= 0 {
		return time.Second
	}

	if maximum <= 0 {
		return current * 2
	}

	if current >= maximum/2 {
		return maximum
	}

	return current * 2
}

func (service *Service) Status() ConnectionState {
	service.stateMu.RLock()
	defer service.stateMu.RUnlock()
	return service.state
}

func (service *Service) updateState(update func(*ConnectionState)) {
	service.stateMu.Lock()
	update(&service.state)
	state := service.state
	service.stateMu.Unlock()

	if service.OnStateChange != nil {
		service.OnStateChange(state)
	}
}

type ConnectionState struct {
	Connected          bool
	ConnectionAttempts int
	DisconnectCount    int
	RetryIn            time.Duration
	LastError          string
	LastConnectedAt    time.Time
	LastDisconnectedAt time.Time
}

type ConnectionStateListener func(ConnectionState)

func init() {
	websocket.DefaultDialer.NetDial = func(network, addr string) (net.Conn, error) {
		return net.Dial("tcp4", addr)
	}
}
