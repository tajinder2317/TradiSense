package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"tradisense/engine/internal/backtest"
)

type importReport struct {
	SourceArchive string `json:"sourceArchive"`
	ArchiveSHA256 string `json:"archiveSha256"`
	OutputJSONL   string `json:"outputJsonl"`
	Symbol        string `json:"symbol"`
	AggregateRows uint64 `json:"aggregateTrades"`
	SourceFormat  string `json:"sourceFormat"`
	TimestampUnit string `json:"timestampUnit"`
}

func main() {
	inputPath := flag.String("input", "", "Binance Vision aggTrades ZIP file")
	outputPath := flag.String("output", "", "destination JSONL file")
	symbol := flag.String("symbol", "BTCUSDT", "market symbol in converted JSONL")
	flag.Parse()
	if *inputPath == "" || *outputPath == "" {
		fail("-input and -output are required")
	}

	archiveHash, err := hashFile(*inputPath)
	if err != nil {
		fail("hash source archive: %v", err)
	}
	archive, err := zip.OpenReader(*inputPath)
	if err != nil {
		fail("open source archive: %v", err)
	}
	defer archive.Close()

	var csvFile *zip.File
	for _, file := range archive.File {
		if !file.FileInfo().IsDir() && strings.EqualFold(filepath.Ext(file.Name), ".csv") {
			if csvFile != nil {
				fail("source archive contains multiple CSV files")
			}
			csvFile = file
		}
	}
	if csvFile == nil {
		fail("source archive contains no CSV file")
	}
	input, err := csvFile.Open()
	if err != nil {
		fail("open CSV inside archive: %v", err)
	}
	defer input.Close()

	output, err := os.Create(*outputPath)
	if err != nil {
		fail("create output file: %v", err)
	}
	rows, convertErr := backtest.ConvertBinanceVisionCSV(input, output, *symbol)
	closeErr := output.Close()
	if convertErr != nil {
		_ = os.Remove(*outputPath)
		fail("convert source CSV: %v", convertErr)
	}
	if closeErr != nil {
		_ = os.Remove(*outputPath)
		fail("close output file: %v", closeErr)
	}
	report := importReport{
		SourceArchive: *inputPath,
		ArchiveSHA256: archiveHash,
		OutputJSONL:   *outputPath,
		Symbol:        strings.ToUpper(*symbol),
		AggregateRows: rows,
		SourceFormat:  "Binance Vision Spot aggTrades CSV",
		TimestampUnit: "milliseconds (normalized; source may use milliseconds or microseconds)",
	}
	if err := json.NewEncoder(os.Stdout).Encode(report); err != nil {
		fail("encode import report: %v", err)
	}
}

func hashFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func fail(format string, values ...any) {
	_, _ = fmt.Fprintf(os.Stderr, format+"\n", values...)
	os.Exit(1)
}
