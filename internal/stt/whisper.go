package stt

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// Whisper wraps the whisper-server command-line engine for transcription.
type Whisper struct {
	Binary    string    // Path or command name for whisper-server (defaults to "whisper-server")
	Model     string    // Path to the ggml-base.en.bin model file
	Port      int       // Port for whisper-server (defaults to 8081)
	serverCmd *exec.Cmd // Keep track of the background whisper-server process
}

// New creates a new Whisper instance.
func New(binary, model string) *Whisper {
	if binary == "" {
		binary = "whisper-server"
	}
	return &Whisper{
		Binary: binary,
		Model:  model,
		Port:   8081,
	}
}

// StartServer starts the whisper-server in the background on the configured Port.
// It blocks until the server health check is successful or the context is cancelled.
func (w *Whisper) StartServer(ctx context.Context) error {
	// Clean up any orphaned whisper-server processes from previous sessions
	_ = exec.Command("pkill", "whisper-server").Run()
	time.Sleep(200 * time.Millisecond) // Give OS a moment to release the port

	fmt.Printf("Starting whisper-server with model %s on port %d...\n", w.Model, w.Port)

	// Spawns whisper-server in the background.
	// -t 12 sets 12 CPU threads (optimized for 20-core CPU).
	w.serverCmd = exec.Command(
		w.Binary,
		"-m", w.Model,
		"--port", fmt.Sprintf("%d", w.Port),
		"-t", "12",
	)

	// Suppress verbose model loading output to keep console tidy.
	// We'll redirect to dev null, but write errors to stderr.
	w.serverCmd.Stderr = os.Stderr

	if err := w.serverCmd.Start(); err != nil {
		return fmt.Errorf("failed to start whisper-server process: %w", err)
	}

	// Poll health check endpoint until it returns OK or timeout
	healthURL := fmt.Sprintf("http://127.0.0.1:%d/health", w.Port)
	client := http.Client{Timeout: 1 * time.Second}

	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	fmt.Print("Waiting for whisper-server to load in memory...")
	for {
		select {
		case <-ctx.Done():
			_ = w.StopServer()
			return ctx.Err()
		case <-ticker.C:
			// Check if process has died prematurely
			if w.serverCmd.ProcessState != nil && w.serverCmd.ProcessState.Exited() {
				return fmt.Errorf("whisper-server exited prematurely during startup")
			}

			resp, err := client.Get(healthURL)
			if err == nil {
				defer resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					fmt.Println("\n✅ whisper-server is ready and listening!")
					return nil
				}
			}
			fmt.Print(".")
		}
	}
}

// StopServer cleanly terminates the running whisper-server process.
func (w *Whisper) StopServer() error {
	if w.serverCmd == nil || w.serverCmd.Process == nil {
		return nil
	}

	fmt.Println("Shutting down whisper-server...")
	// Send SIGINT for clean exit
	if err := w.serverCmd.Process.Signal(syscall.SIGINT); err != nil {
		_ = w.serverCmd.Process.Kill()
	}

	err := w.serverCmd.Wait()
	w.serverCmd = nil
	return err
}

// Transcribe transcribes the raw WAV audio bytes using the running whisper-server.
func (w *Whisper) Transcribe(ctx context.Context, wavData []byte) (string, error) {
	url := fmt.Sprintf("http://127.0.0.1:%d/inference", w.Port)

	bodyBuf := &bytes.Buffer{}
	bodyWriter := multipart.NewWriter(bodyBuf)

	// Add response_format field to get plain text response
	if err := bodyWriter.WriteField("response_format", "text"); err != nil {
		return "", fmt.Errorf("failed to write response_format: %w", err)
	}

	// Create "file" form file field
	fileWriter, err := bodyWriter.CreateFormFile("file", "input.wav")
	if err != nil {
		return "", fmt.Errorf("failed to create form file: %w", err)
	}

	if _, err := fileWriter.Write(wavData); err != nil {
		return "", fmt.Errorf("failed to write wav bytes: %w", err)
	}

	if err := bodyWriter.Close(); err != nil {
		return "", fmt.Errorf("failed to close multipart writer: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, bodyBuf)
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", bodyWriter.FormDataContentType())

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("http request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("whisper-server returned status %d", resp.StatusCode)
	}

	// For response_format=text, the output is directly the transcribed text
	var respBuf bytes.Buffer
	if _, err := respBuf.ReadFrom(resp.Body); err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}

	return strings.TrimSpace(respBuf.String()), nil
}
