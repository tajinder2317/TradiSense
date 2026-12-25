package backtest

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"math/big"
	"time"

	"tradisense/engine/internal/market"
)

type DatasetManifest struct {
	Source             string         `json:"source"`
	SHA256             string         `json:"sha256"`
	Symbol             string         `json:"symbol"`
	AggregateTrades    uint64         `json:"aggregateTrades"`
	FirstTradeAt       time.Time      `json:"firstTradeAt"`
	LastTradeAt        time.Time      `json:"lastTradeAt"`
	DurationSeconds    int64          `json:"durationSeconds"`
	MinimumPrice       market.Decimal `json:"minimumPrice"`
	MaximumPrice       market.Decimal `json:"maximumPrice"`
	MissingMinuteCount uint64         `json:"missingMinuteCount"`
	MinuteGapCount     uint64         `json:"minuteGapCount"`
}

// Inspect validates a JSONL aggregate-trade dataset and returns metadata for
// reproducing and reviewing later backtest runs.
func Inspect(input io.Reader, source string) (DatasetManifest, error) {
	hasher := sha256.New()
	scanner := bufio.NewScanner(io.TeeReader(input, hasher))
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	manifest := DatasetManifest{Source: source}
	var previousAt time.Time
	var previousID int64
	var previousMinute int64
	for line := 1; scanner.Scan(); line++ {
		payload := scanner.Bytes()
		if len(payload) == 0 {
			continue
		}
		tick, err := market.DecodeAggregateTrade(payload)
		if err != nil {
			return DatasetManifest{}, fmt.Errorf("line %d: decode aggregate trade: %w", line, err)
		}
		tradeAt := time.UnixMilli(tick.TradeTime).UTC()
		if !previousAt.IsZero() && (tradeAt.Before(previousAt) ||
			(tradeAt.Equal(previousAt) && tick.AggregateTradeID <= previousID)) {
			return DatasetManifest{}, fmt.Errorf("line %d: trades are not strictly ordered by trade time and aggregate trade ID", line)
		}
		if manifest.AggregateTrades > 0 && tick.Symbol != manifest.Symbol {
			return DatasetManifest{}, fmt.Errorf("line %d: symbol %q differs from dataset symbol %q", line, tick.Symbol, manifest.Symbol)
		}
		if manifest.AggregateTrades == 0 {
			manifest.Symbol = tick.Symbol
			manifest.FirstTradeAt = tradeAt
			manifest.MinimumPrice = tick.Price
			manifest.MaximumPrice = tick.Price
		} else {
			if decimalRat(tick.Price).Cmp(decimalRat(manifest.MinimumPrice)) < 0 {
				manifest.MinimumPrice = tick.Price
			}
			if decimalRat(tick.Price).Cmp(decimalRat(manifest.MaximumPrice)) > 0 {
				manifest.MaximumPrice = tick.Price
			}
		}
		minute := tick.TradeTime / int64(time.Minute/time.Millisecond)
		if manifest.AggregateTrades > 0 && minute > previousMinute+1 {
			manifest.MinuteGapCount++
			manifest.MissingMinuteCount += uint64(minute - previousMinute - 1)
		}
		manifest.AggregateTrades++
		manifest.LastTradeAt = tradeAt
		previousAt = tradeAt
		previousID = tick.AggregateTradeID
		previousMinute = minute
	}
	if err := scanner.Err(); err != nil {
		return DatasetManifest{}, fmt.Errorf("read aggregate-trade dataset: %w", err)
	}
	if manifest.AggregateTrades == 0 {
		return DatasetManifest{}, fmt.Errorf("dataset contains no aggregate trades")
	}
	manifest.SHA256 = hex.EncodeToString(hasher.Sum(nil))
	manifest.DurationSeconds = int64(manifest.LastTradeAt.Sub(manifest.FirstTradeAt).Seconds())
	return manifest, nil
}

func decimalRat(value market.Decimal) *big.Rat {
	parsed, _ := new(big.Rat).SetString(string(value))
	if parsed == nil {
		return new(big.Rat)
	}
	return parsed
}
