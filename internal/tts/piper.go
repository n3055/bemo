package tts

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// Piper represents the Piper text-to-speech engine wrapper.
type Piper struct {
	Binary string // Path or command name for piper CLI (defaults to "piper")
	Model  string // Path to the ONNX model file
	Config string // Path to the model configuration JSON file (optional)
}

// New creates a new Piper TTS instance.
func New(binary, model, config string) *Piper {
	if binary == "" {
		binary = "piper"
	}
	return &Piper{
		Binary: binary,
		Model:  model,
		Config: config,
	}
}

// Synthesize generates raw/wav speech audio for the given text and saves it to outputPath.
func (p *Piper) Synthesize(ctx context.Context, text, outputPath string) error {
	if strings.TrimSpace(text) == "" {
		return nil // Avoid synthesizing empty text which causes Piper CLI to error out
	}

	args := []string{"-m", p.Model, "-f", outputPath}
	if p.Config != "" {
		args = append(args, "-c", p.Config)
	}

	cmd := exec.CommandContext(ctx, p.Binary, args...)

	// Capture stderr for easier debugging
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}

	if err := cmd.Start(); err != nil {
		return err
	}

	// Write text to stdin and close it so Piper knows we are done inputting text.
	if _, err := io.WriteString(stdin, text); err != nil {
		stdin.Close()
		return err
	}
	stdin.Close()

	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("piper execution failed: %w (stderr: %s)", err, stderr.String())
	}
	return nil
}
