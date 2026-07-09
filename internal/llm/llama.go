package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// Llama represents the wrapper around llama.cpp executables (llama-cli and llama-server).
type Llama struct {
	Binary    string    // Path to llama-server (or llama-cli for non-server usage)
	Model     string    // Path to the GGUF model file
	Port      int       // Port for llama-server (defaults to 8080)
	serverCmd *exec.Cmd // Keep track of the background llama-server process
}

// New creates a new Llama wrapper instance.
func New(binary, model string) *Llama {
	return &Llama{
		Binary: binary,
		Model:  model,
		Port:   8080,
	}
}

// StartServer starts the llama-server in the background on the configured Port.
// It blocks until the server health check is successful or the context is cancelled.
func (l *Llama) StartServer(ctx context.Context) error {
	// Clean up any orphaned llama-server processes from previous sessions
	_ = exec.Command("pkill", "llama-server").Run()
	time.Sleep(200 * time.Millisecond) // Give OS a moment to release the port

	fmt.Printf("Starting llama-server with model %s on port %d...\n", l.Model, l.Port)

	// Spawns llama-server in the background.
	// -c 2048 specifies context size, -t 12 sets 12 CPU threads (optimized for 20-core CPU).
	l.serverCmd = exec.Command(
		l.Binary,
		"-m", l.Model,
		"--port", fmt.Sprintf("%d", l.Port),
		"-c", "2048",
		"-t", "12",
		"--reasoning", "off",
	)

	// Suppress verbose model loading output to keep console tidy, or redirect to logs if needed.
	// We'll redirect to dev null, but write errors to stderr.
	l.serverCmd.Stderr = os.Stderr

	if err := l.serverCmd.Start(); err != nil {
		return fmt.Errorf("failed to start llama-server process: %w", err)
	}

	// Poll health check endpoint until it returns OK or timeout
	healthURL := fmt.Sprintf("http://127.0.0.1:%d/health", l.Port)
	client := http.Client{Timeout: 1 * time.Second}

	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	fmt.Print("Waiting for model to load in memory...")
	for {
		select {
		case <-ctx.Done():
			_ = l.StopServer()
			return ctx.Err()
		case <-ticker.C:
			// Check if process has died prematurely
			if l.serverCmd.ProcessState != nil && l.serverCmd.ProcessState.Exited() {
				return fmt.Errorf("llama-server exited prematurely during startup")
			}

			resp, err := client.Get(healthURL)
			if err == nil {
				defer resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					fmt.Println("\n✅ llama-server is ready and listening!")
					return nil
				}
			}
			fmt.Print(".")
		}
	}
}

// StopServer cleanly terminates the running llama-server process.
func (l *Llama) StopServer() error {
	if l.serverCmd == nil || l.serverCmd.Process == nil {
		return nil
	}

	fmt.Println("Shutting down llama-server...")
	// Send SIGINT for clean exit
	if err := l.serverCmd.Process.Signal(syscall.SIGINT); err != nil {
		_ = l.serverCmd.Process.Kill()
	}

	err := l.serverCmd.Wait()
	l.serverCmd = nil
	return err
}

// ChatMessage represents a single message in a chat completions prompt.
type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatRequest represents the payload for the OpenAI-compatible v1/chat/completions endpoint.
type ChatRequest struct {
	Messages    []ChatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
	MaxTokens   int           `json:"max_tokens"`
}

// ChatResponse represents the OpenAI-compatible chat completions response.
type ChatResponse struct {
	Choices []struct {
		Message ChatMessage `json:"message"`
	} `json:"choices"`
}

// GenerateChat calls the chat completions API on the locally running llama-server.
func (l *Llama) GenerateChat(ctx context.Context, messages []ChatMessage) (string, error) {
	url := fmt.Sprintf("http://127.0.0.1:%d/v1/chat/completions", l.Port)

	reqBody := ChatRequest{
		Messages:    messages,
		Temperature: 0.7,
		MaxTokens:   256,
	}

	jsonBytes, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonBytes))
	if err != nil {
		return "", fmt.Errorf("failed to create http request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("http request to llama-server failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("llama-server returned status: %d", resp.StatusCode)
	}

	var chatResp ChatResponse
	if err := json.NewDecoder(resp.Body).Decode(&chatResp); err != nil {
		return "", fmt.Errorf("failed to decode response: %w", err)
	}

	if len(chatResp.Choices) == 0 {
		return "", fmt.Errorf("empty choices in llama-server chat response")
	}

	return chatResp.Choices[0].Message.Content, nil
}

// Generate fallback to run via llama-cli if llama-server is not running.
func (l *Llama) Generate(ctx context.Context, prompt string) (string, error) {
	cmd := exec.CommandContext(
		ctx,
		l.Binary,
		"-m", l.Model,
		"-p", prompt,
		"-n", "256",
	)

	var out bytes.Buffer
	var err bytes.Buffer

	cmd.Stdout = &out
	cmd.Stderr = &err

	if e := cmd.Run(); e != nil {
		return "", fmt.Errorf("llama-cli execution error: %w (stderr: %s)", e, err.String())
	}

	return out.String(), nil
}
