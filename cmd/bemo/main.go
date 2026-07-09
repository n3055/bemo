package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/neoss/bemo/internal/audio"
	"github.com/neoss/bemo/internal/llm"
	"github.com/neoss/bemo/internal/stt"
	"github.com/neoss/bemo/internal/tools"
	"github.com/neoss/bemo/internal/tts"
)

var (
	lastUserSpeech   string
	lastBemoResponse string
	bmoMutex         sync.Mutex // Ensures thread-safe terminal re-rendering
)

// printBMO renders the BMO console character with dialogue history.
func printBMO(face, statusText string) {
	bmoMutex.Lock()
	defer bmoMutex.Unlock()

	// Clear terminal and reset cursor position
	fmt.Print("\033[H\033[2J")

	fmt.Println("    .-----------------.")
	fmt.Printf("    |   %s  .---. |\n", face)
	fmt.Println("    |           |   | |")
	fmt.Println("    |   B E M O '---' |")
	fmt.Println("    |-----------------|")
	fmt.Println("    |    _      - _ - |")
	fmt.Println("    |  _| |_     (o)  |")
	fmt.Println("    | |_   _|  O      |")
	fmt.Println("    |   |_|   o o   # |")
	fmt.Println("    '-----------------'")

	if statusText != "" {
		fmt.Printf("\n[Status]: %s\n", statusText)
	} else {
		fmt.Println()
	}

	if lastUserSpeech != "" {
		fmt.Printf("💬 You: %s\n", lastUserSpeech)
	}
	if lastBemoResponse != "" {
		fmt.Printf("🤖 Bemo: %s\n", lastBemoResponse)
	}
}

// BMOAnimation manages the state and control channel for background rendering.
type BMOAnimation struct {
	stopChan chan struct{}
	wg       sync.WaitGroup
}

// startAnimation begins a background ticker to animate the BMO ASCII art face.
func startAnimation(faceType, statusText string) *BMOAnimation {
	stopChan := make(chan struct{})
	anim := &BMOAnimation{stopChan: stopChan}

	anim.wg.Add(1)
	go func() {
		defer anim.wg.Done()
		ticker := time.NewTicker(450 * time.Millisecond)
		defer ticker.Stop()

		var frames []string
		switch faceType {
		case "think":
			frames = []string{"( ._.)", "( ._o)", "( o_.)", "( ._.)"}
		case "speak":
			frames = []string{"( =_=)", "( =o=)", "( =O=)", "( =o=)"}
		case "listen":
			frames = []string{"( O_O)", "( o_o)", "( O_O)", "( o_o)"}
		default: // idle
			frames = []string{"( ^_^)", "( ^_o)", "( ^_^)", "( o_^)"}
		}

		i := 0
		printBMO(frames[0], statusText)

		for {
			select {
			case <-stopChan:
				return
			case <-ticker.C:
				i++
				printBMO(frames[i%len(frames)], statusText)
			}
		}
	}()

	return anim
}

// Stop terminates the animation loop and blocks until the rendering routine finishes.
func (a *BMOAnimation) Stop() {
	close(a.stopChan)
	a.wg.Wait()
}

func main() {
	// 1. Define paths and models
	llamaServerBinary := "third_party/llama.cpp/build/bin/llama-server"
	llmModel := "models/llm/qwen2.5-1.5b-instruct-q4_k_m.gguf"
	whisperBinary := "third_party/whisper.cpp/build/bin/whisper-server"
	whisperModel := "models/whisper/ggml-small.en.bin"
	piperBinary := "piper"
	piperModel := "models/piper/en_US-amy-medium.onnx"
	piperConfig := "models/piper/en_US-amy-medium.onnx.json"

	// Ensure temp directory exists for session audio files
	_ = os.MkdirAll("tmp", 0755)

	// Create root context and signal handling
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigChan
		cancel()
	}()

	// 2. Initialize sub-packages
	brain := llm.New(llamaServerBinary, llmModel)
	ear := stt.New(whisperBinary, whisperModel)
	voice := tts.New(piperBinary, piperModel, piperConfig)

	// 3. Start llama-server (show BMO loading screen)
	initAnim := startAnimation("think", "Starting Bemo's brain (llama-server)...")
	if err := brain.StartServer(ctx); err != nil {
		initAnim.Stop()
		fmt.Printf("Error starting LLM server: %v\n", err)
		os.Exit(1)
	}
	initAnim.Stop()

	defer func() {
		_ = brain.StopServer()
	}()

	// Start whisper-server (show BMO loading screen)
	whisperAnim := startAnimation("think", "Starting Bemo's ears (whisper-server)...")
	if err := ear.StartServer(ctx); err != nil {
		whisperAnim.Stop()
		fmt.Printf("Error starting Whisper server: %v\n", err)
		os.Exit(1)
	}
	whisperAnim.Stop()

	defer func() {
		_ = ear.StopServer()
	}()

	// Initial welcome greeting
	welcomeText := "Beep Booop Beep Boop, Hello Rishi, alive?"
	lastBemoResponse = welcomeText
	speakAnim := startAnimation("speak", "Greeting...")
	speakText(ctx, voice, welcomeText)
	speakAnim.Stop()

	// Initialize chat messages history
	chatHistory := []llm.ChatMessage{
		{
			Role:    "system",
			Content: "You are Bemo, a helpful, friendly, and very concise local voice assistant. Answer user queries in exactly one or two short sentences, as your response will be spoken out loud. Keep answers brief and conversational.",
		},
	}

	reader := bufio.NewReader(os.Stdin)

	// 4. Main voice agent loop
	for {
		select {
		case <-ctx.Done():
			return
		default:
			// IDLE state - Waiting for user to start recording
			idleAnim := startAnimation("idle", "Press [ENTER] to start talking...")
			_, _ = reader.ReadString('\n')
			idleAnim.Stop()

			if ctx.Err() != nil {
				return
			}

			// START RECORDING
			cmd, stdout, err := audio.StartRecording()
			if err != nil {
				lastBemoResponse = fmt.Sprintf("Error starting audio: %v", err)
				printBMO("( X_X)", "Recording error")
				time.Sleep(2 * time.Second)
				continue
			}

			// Capture PCM data concurrently
			var pcmData bytes.Buffer
			var wg sync.WaitGroup
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, _ = io.Copy(&pcmData, stdout)
			}()

			// RECORDING state - Waiting for user to stop recording
			listenAnim := startAnimation("listen", "Recording... Press [ENTER] to stop.")
			_, _ = reader.ReadString('\n')
			listenAnim.Stop()

			// STOP RECORDING
			_ = audio.StopRecording(cmd)
			wg.Wait()

			if ctx.Err() != nil {
				return
			}

			// TRANSCRIBING state
			transcribeAnim := startAnimation("think", "Transcribing speech...")

			wavBytes := audio.PCMToWav(pcmData.Bytes(), 16000, 1, 16)
			transcription, err := ear.Transcribe(ctx, wavBytes)
			transcribeAnim.Stop()

			if err != nil {
				lastBemoResponse = fmt.Sprintf("Transcription error: %v", err)
				printBMO("( X_X)", "STT error")
				time.Sleep(2 * time.Second)
				continue
			}

			transcription = cleanTranscription(transcription)
			if transcription == "" || len(transcription) < 2 {
				lastBemoResponse = ""
				printBMO("( ._.)", "Did not catch that. Please speak again.")
				time.Sleep(1500 * time.Millisecond)
				continue
			}

			lastUserSpeech = transcription
			queryLower := strings.ToLower(transcription)

			// Exit condition
			if strings.Contains(queryLower, "exit") || strings.Contains(queryLower, "quit") || strings.Contains(queryLower, "goodbye") || strings.Contains(queryLower, "bye bye") {
				byeText := "Goodbye! Have a wonderful day!"
				lastBemoResponse = byeText
				speakAnim := startAnimation("speak", "Saying goodbye...")
				speakText(ctx, voice, byeText)
				speakAnim.Stop()
				return
			}

			// Coinbase BTC spot price API integration
			isBTCQuery := (strings.Contains(queryLower, "bitcoin") || strings.Contains(queryLower, "btc")) &&
				(strings.Contains(queryLower, "price") || strings.Contains(queryLower, "value") || strings.Contains(queryLower, "cost") || strings.Contains(queryLower, "today"))

			if isBTCQuery {
				btcPrice, err := tools.FetchBTCPrice()
				if err != nil {
					chatHistory = append(chatHistory, llm.ChatMessage{Role: "user", Content: transcription})
				} else {
					chatHistory = append(chatHistory, llm.ChatMessage{
						Role:    "user",
						Content: fmt.Sprintf("%s\n\n[System context: Coinbase reports the current price of Bitcoin is $%s USD today. State this exact price when answering the user's question, and keep your answer under two sentences.]", transcription, btcPrice),
					})
				}
			} else {
				chatHistory = append(chatHistory, llm.ChatMessage{Role: "user", Content: transcription})
			}

			// Keep context window brief: prune history if it gets too long
			if len(chatHistory) > 11 {
				newHistory := []llm.ChatMessage{chatHistory[0]}
				newHistory = append(newHistory, chatHistory[len(chatHistory)-6:]...)
				chatHistory = newHistory
			}

						// THINKING state
			thinkAnim := startAnimation("think", "Thinking...")
			reply, err := brain.GenerateChat(ctx, chatHistory)
			thinkAnim.Stop()

			if err != nil {
				lastBemoResponse = fmt.Sprintf("LLM error: %v", err)
				printBMO("( X_X)", "Brain error")
				time.Sleep(2 * time.Second)
				continue
			}

			reply = strings.TrimSpace(reply)
			if reply == "" {
				reply = "I'm sorry, I couldn't formulate an answer."
			}

			lastBemoResponse = reply
			chatHistory = append(chatHistory, llm.ChatMessage{Role: "assistant", Content: reply})

			// SPEAKING state
			speakAnim := startAnimation("speak", "Speaking response...")
			speakText(ctx, voice, reply)
			speakAnim.Stop()
		}
	}
}

// speakText synthesizes text to WAV and plays it out loud.
func speakText(ctx context.Context, voice *tts.Piper, text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	outWav := "tmp/output.wav"
	if err := voice.Synthesize(ctx, text, outWav); err != nil {
		fmt.Printf("TTS synthesis error: %v\n", err)
		return
	}
	if err := audio.Play(ctx, outWav); err != nil {
		fmt.Printf("Audio playback error: %v\n", err)
	}
}

// cleanTranscription filters out whisper spec/loading logs (e.g. read_audio_data) from stdout
func cleanTranscription(raw string) string {
	lines := strings.Split(raw, "\n")
	var cleaned []string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		// Skip whisper engine logs
		if strings.HasPrefix(line, "read_audio_data:") || strings.HasPrefix(line, "whisper_") {
			continue
		}
		cleaned = append(cleaned, line)
	}
	return strings.TrimSpace(strings.Join(cleaned, " "))
}
