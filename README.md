# Bemo - Local Real-time Voice Assistant

Bemo is an offline, low-latency, real-time voice assistant designed to run fully locally. Styled after BMO from Adventure Time, it features a terminal-based ASCII interface with dynamic face animations corresponding to Bemo's internal state (listening, thinking, speaking, idle).

Bemo leverages high-performance C++ inference engines via local background HTTP servers to achieve sub-second response times:
- **LLM (Brain)**: `llama.cpp` (`llama-server`) running lightweight GGUF models (e.g. Qwen2.5-1.5B/3B).
- **STT (Ears)**: `whisper.cpp` (`whisper-server`) transcribing live microphone input streamed from memory.
- **TTS (Voice)**: `piper` text-to-speech engine for ultra-fast, high-quality offline speech synthesis.

---

## Architecture & Optimizations

Unlike traditional CLI wrappers that invoke binary files on each turn—which forces the OS to reload ~500MB weights and results in 5–8 second latency per query—Bemo optimizes for real-time interactivity:
1. **Persistent Local Servers**: Both `llama-server` and `whisper-server` are spawned as background daemons on startup.
2. **In-Memory Streaming**: Audio is recorded from the microphone using `ffmpeg` and streamed directly to Go memory as raw 16kHz mono PCM. It is then dynamically wrapped in a WAV container in-memory and posted directly to `whisper-server`'s inference API. No slow disk writes or file reads are involved.
3. **OpenAI-Compatible APIs**: The Go orchestration layers communicate with the background servers over standard HTTP endpoints (`/v1/chat/completions` and `/inference`).
4. **Tool Calling**: Native Coinbase API integration detects questions about Bitcoin price and automatically embeds real-time spot price context into the conversation window.

---

## Dependencies

Bemo is configured with a Nix flake (`flake.nix`) providing all required runtimes and system packages.

### System Requirements:
- **OS**: Linux
- **Mic and Audio Devices**: Sound card configured with ALSA/PortAudio.
- **System Tools**:
  - `ffmpeg` (for capturing microphone audio stream)
  - `sox` (provides the `play` CLI command for audio playback)

---

## Getting Started

### 1. Enter the Nix Development Shell
Ensure you have the Nix package manager installed with Flakes enabled, then run:
```bash
nix develop
```
This loads Go, CMake, Ninja, GCC, FFmpeg, SoX, and `piper-tts` into your terminal session.

### 2. Build the Third-Party Inference Engines
Bemo relies on the submodules in `third_party/`. If you haven't built them yet:

#### Build llama-server:
```bash
cd third_party/llama.cpp
cmake -B build -F
cmake --build build --config Release --target llama-server
cd ../..
```

#### Build whisper-server:
```bash
cd third_party/whisper.cpp
cmake -B build
cmake --build build --config Release --target whisper-server
cd ../..
```

### 3. Download the Models
Download and place the required GGUF, GGML, and ONNX models into the `models/` directory structure. 

#### LLM (llama.cpp)
Download a GGUF model (e.g., Qwen2.5-1.5B-Instruct):
```bash
mkdir -p models/llm
wget -O models/llm/qwen2.5-1.5b-instruct-q4_k_m.gguf https://huggingface.co/Qwen/Qwen2.5-1.5B-Instruct-GGUF/resolve/main/qwen2.5-1.5b-instruct-q4_k_m.gguf
```

#### STT (whisper.cpp)
Download a GGML base/small Whisper model:
```bash
mkdir -p models/whisper
wget -O models/whisper/ggml-small.en.bin https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-small.en.bin
```

#### TTS (Piper)
Download a Piper voice ONNX model and its JSON configuration:
```bash
mkdir -p models/piper
wget -O models/piper/en_US-amy-medium.onnx https://huggingface.co/rhasspy/piper-voices/resolve/v1.0.0/en/en_US/amy/medium/en_US-amy-medium.onnx
wget -O models/piper/en_US-amy-medium.onnx.json https://huggingface.co/rhasspy/piper-voices/resolve/v1.0.0/en/en_US/amy/medium/en_US-amy-medium.onnx.json
```

---

## Running Bemo

To build and run Bemo:

1. **Compile Bemo**:
   ```bash
   go build -o bemo ./cmd/bemo
   ```
2. **Execute**:
   ```bash
   ./bemo
   ```

### Interaction:
- Bemo will initialize, boot up both the Whisper and LLM servers in the background, and greet you out loud: *"Beep Booop Beep Boop, Hello Rishi, alive?"*
- Press `[ENTER]` to start talking. Speak into your microphone.
- Press `[ENTER]` again to stop recording.
- Bemo will instantly transcribe your audio, process the query, show a thinking animation, and speak the reply back to you.
- To exit, say *"Goodbye"*, *"Exit"*, or press `Ctrl+C`.

---

## File Structure

```
├── cmd/
│   └── bemo/              # Main Bemo agent orchestration loop
├── internal/
│   ├── audio/             # Live FFmpeg mic capture and PCM-to-WAV formatting
│   ├── llm/               # llama-server manager and Chat Completions client
│   ├── stt/               # whisper-server manager and inference POST client
│   ├── tts/               # Piper CLI wrapper for offline audio synthesis
│   └── tools/             # Real-time Bitcoin spot price retriever tool
├── third_party/           # Submodules (llama.cpp, whisper.cpp, piper)
├── models/                # Ignored directory for downloaded weights
├── flake.nix              # Nix environment configuration
└── go.mod                 # Go module definition
```
