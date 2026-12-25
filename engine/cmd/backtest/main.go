package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"tradisense/engine/internal/backtest"
	"tradisense/engine/internal/market"
)

func main() {
	inputPath := flag.String("input", "-", "JSONL file of Binance aggTrade payloads, or - for stdin")
	startingUSDT := flag.String("start-usdt", "10000", "starting paper cash balance")
	positionQuantity := flag.String("position-btc", "0.001", "BTC quantity used for each baseline entry")
	feeRate := flag.String("fee-rate", "0.001", "paper fee rate (0.001 = 0.10%)")
	slippageRate := flag.String("slippage-rate", "0.0002", "market-order slippage rate (0.0002 = 0.02%)")
	flag.Parse()

	config := backtest.DefaultConfig()
	config.StartingUSDT = market.Decimal(*startingUSDT)
	config.PositionQuantity = market.Decimal(*positionQuantity)
	config.FeeRate = market.Decimal(*feeRate)
	config.SlippageRate = market.Decimal(*slippageRate)
	engine, err := backtest.New(config)
	if err != nil {
		fail("invalid backtest configuration: %v", err)
	}

	input, closeInput, err := openInput(*inputPath)
	if err != nil {
		fail("open input: %v", err)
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
			fail("line %d: decode aggregate trade: %v", lineNumber, err)
		}
		if _, _, err := engine.Update(tick); err != nil {
			fail("line %d: process aggregate trade: %v", lineNumber, err)
		}
	}
	if err := scanner.Err(); err != nil {
		fail("read input: %v", err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(engine.Report()); err != nil {
		fail("encode report: %v", err)
	}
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
