package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"tradisense/engine/internal/backtest"
)

func main() {
	inputPath := flag.String("input", "-", "JSONL file of Binance aggTrade payloads, or - for stdin")
	flag.Parse()

	input, closeInput, err := openInput(*inputPath)
	if err != nil {
		fail("open input: %v", err)
	}
	if closeInput != nil {
		defer closeInput()
	}
	source := *inputPath
	if source == "-" {
		source = "stdin"
	}
	manifest, err := backtest.Inspect(input, source)
	if err != nil {
		fail("inspect dataset: %v", err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(manifest); err != nil {
		fail("encode manifest: %v", err)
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
