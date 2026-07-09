package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/neoss/bemo/internal/tts"
)

func main() {
	modelPath := "models/piper/en_US-lessac-medium.onnx"
	configPath := "models/piper/en_US-lessac-medium.onnx.json"
	outputPath := "tmp/piper_tests/go_lessac_test.wav"

	// Ensure output directory exists
	if err := os.MkdirAll(filepath.Dir(outputPath), 0755); err != nil {
		fmt.Printf("Failed to create output directory: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Initializing Piper with model: %s\n", modelPath)
	piper := tts.New("piper", modelPath, configPath)

	text := "Hello! This audio is generated from the Go package integration. The Go integration works successfully!"
	fmt.Printf("Synthesizing: %q\n", text)
	fmt.Printf("Output file: %s\n", outputPath)

	err := piper.Synthesize(context.Background(), text, outputPath)
	if err != nil {
		fmt.Printf("Synthesis failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Success! Audio synthesized successfully.")
}
