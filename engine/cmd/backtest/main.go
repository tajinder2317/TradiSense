package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"tradisense/engine/internal/backtest"
	"tradisense/engine/internal/market"
)

func main() {
	var inputPaths stringList
	flag.Var(&inputPaths, "input", "JSONL input file (repeat for multiple ordered files; - means stdin)")
	startingUSDT := flag.String("start-usdt", "10000", "starting paper cash balance")
	positionQuantity := flag.String("position-btc", "0.001", "BTC quantity used for each baseline entry")
	feeRate := flag.String("fee-rate", "0.001", "paper fee rate (0.001 = 0.10%)")
	slippageRate := flag.String("slippage-rate", "0.0002", "market-order slippage rate (0.0002 = 0.02%)")
	fromText := flag.String("from", "", "inclusive evaluation start timestamp in RFC3339 format")
	toText := flag.String("to", "", "inclusive evaluation end timestamp in RFC3339 format")
	flag.Parse()

	config := backtest.DefaultConfig()
	config.StartingUSDT = market.Decimal(*startingUSDT)
	config.PositionQuantity = market.Decimal(*positionQuantity)
	config.FeeRate = market.Decimal(*feeRate)
	config.SlippageRate = market.Decimal(*slippageRate)
	var err error
	config.EvaluationStart, err = parseTimestamp(*fromText)
	if err != nil {
		fail("invalid -from timestamp: %v", err)
	}
	config.EvaluationEnd, err = parseTimestamp(*toText)
	if err != nil {
		fail("invalid -to timestamp: %v", err)
	}
	engine, err := backtest.New(config)
	if err != nil {
		fail("invalid backtest configuration: %v", err)
	}
	if len(inputPaths) == 0 {
		inputPaths = append(inputPaths, "-")
	}
	for _, inputPath := range inputPaths {
		complete, err := processInput(engine, inputPath)
		if err != nil {
			fail("input %q: %v", inputPath, err)
		}
		if complete {
			break
		}
	}
	if err := json.NewEncoder(os.Stdout).Encode(engine.Report()); err != nil {
		fail("encode report: %v", err)
	}
}

func processInput(engine *backtest.Engine, path string) (bool, error) {
	input, closeInput, err := openInput(path)
	if err != nil {
		return false, fmt.Errorf("open: %w", err)
	}
	if closeInput != nil {
		defer closeInput()
	}
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		tick, err := market.DecodeAggregateTrade(line)
		if err != nil {
			return false, fmt.Errorf("line %d: decode aggregate trade: %w", lineNumber, err)
		}
		if _, _, err := engine.Update(tick); errors.Is(err, backtest.ErrEvaluationComplete) {
			return true, nil
		} else if err != nil {
			return false, fmt.Errorf("line %d: process aggregate trade: %w", lineNumber, err)
		}
	}
	if err := scanner.Err(); err != nil {
		return false, fmt.Errorf("read: %w", err)
	}
	return false, nil
}

type stringList []string

func (values *stringList) String() string {
	return strings.Join(*values, ",")
}

func (values *stringList) Set(value string) error {
	*values = append(*values, value)
	return nil
}

func parseTimestamp(value string) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, err
	}
	parsed = parsed.UTC()
	return &parsed, nil
}

func openInput(path string) (io.Reader, func(), error) {
	if path == "-" {
		return os.Stdin, nil, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	return file, func() { _ = file.Close() }, nil
}

func fail(format string, values ...any) {
	_, _ = fmt.Fprintf(os.Stderr, format+"\n", values...)
	os.Exit(1)
}
