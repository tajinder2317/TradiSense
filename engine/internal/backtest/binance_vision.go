package backtest

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"tradisense/engine/internal/market"
)

// ConvertBinanceVisionCSV converts Spot aggTrades CSV rows into the Binance
// WebSocket-shaped JSONL consumed by the backtest and dataset inspector.
// Binance Vision uses microsecond timestamps for recent Spot files and
// millisecond timestamps for older files; the engine stores milliseconds.
func ConvertBinanceVisionCSV(input io.Reader, output io.Writer, symbol string) (uint64, error) {
	if strings.TrimSpace(symbol) == "" {
		return 0, fmt.Errorf("symbol is required")
	}
	reader := csv.NewReader(input)
	reader.FieldsPerRecord = -1
	reader.ReuseRecord = true
	encoder := json.NewEncoder(output)
	converted := uint64(0)
	line := 0
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		line++
		if err != nil {
			return converted, fmt.Errorf("CSV line %d: %w", line, err)
		}
		if len(row) > 0 && strings.Contains(strings.ToLower(row[0]), "agg_trade_id") {
			continue
		}
		if len(row) < 7 {
			return converted, fmt.Errorf("CSV line %d: expected at least 7 columns, got %d", line, len(row))
		}
		aggregateID, err := strconv.ParseInt(row[0], 10, 64)
		if err != nil {
			return converted, fmt.Errorf("CSV line %d: invalid aggregate trade ID: %w", line, err)
		}
		firstID, err := strconv.ParseInt(row[3], 10, 64)
		if err != nil {
			return converted, fmt.Errorf("CSV line %d: invalid first trade ID: %w", line, err)
		}
		lastID, err := strconv.ParseInt(row[4], 10, 64)
		if err != nil {
			return converted, fmt.Errorf("CSV line %d: invalid last trade ID: %w", line, err)
		}
		timestamp, err := strconv.ParseInt(row[5], 10, 64)
		if err != nil || timestamp <= 0 {
			return converted, fmt.Errorf("CSV line %d: invalid aggregate trade timestamp", line)
		}
		if timestamp >= 100_000_000_000_000 {
			timestamp /= 1000
		}
		buyerMaker, err := strconv.ParseBool(strings.ToLower(row[6]))
		if err != nil {
			return converted, fmt.Errorf("CSV line %d: invalid buyer-maker flag: %w", line, err)
		}
		if !validDecimal(market.Decimal(row[1]), true) || !validDecimal(market.Decimal(row[2]), true) {
			return converted, fmt.Errorf("CSV line %d: price and quantity must be positive decimal strings", line)
		}
		payload := map[string]any{
			"e": "aggTrade", "E": timestamp, "s": strings.ToUpper(symbol),
			"a": aggregateID, "p": row[1], "q": row[2], "f": firstID,
			"l": lastID, "T": timestamp, "m": buyerMaker,
		}
		if err := encoder.Encode(payload); err != nil {
			return converted, fmt.Errorf("CSV line %d: write JSONL: %w", line, err)
		}
		converted++
	}
	if converted == 0 {
		return 0, fmt.Errorf("CSV contained no aggregate trades")
	}
	return converted, nil
}
