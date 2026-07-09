# Plan - Realtime Transcription without Disk Writes

This plan details the steps to optimize the transcribing process in Bemo to run in realtime. Instead of spawning `whisper-cli` on every voice turn (which requires loading the ~460MB model each time) and writing audio to a disk file (`tmp/input.wav`), we will run `whisper-server` in the background (similar to `llama-server`) and stream microphone audio to memory.

## Context
Currently, each speech interaction writes recording data to `tmp/input.wav` and runs `whisper-cli`, which re-loads the model file on each execution. This creates a delay of several seconds per query. By running a persistent `whisper-server` and recording raw audio to memory, we can transcribe speech in milliseconds after the user stops recording.

## Approach
1. **In-Memory Recording**:
   - Update `internal/audio` to capture microphone input as raw 16kHz mono PCM (`s16le`) sent via a pipe to stdout.
   - Accumulate the audio stream in Go memory.
   - Provide a helper `PCMToWav` to prepend a standard 44-byte WAV header before sending it to the server.
2. **Persistent STT Server**:
   - Update `internal/stt` to wrap `whisper-server` instead of `whisper-cli`.
   - Start the server on startup (polling `/health` on port 8081).
   - Send transcription requests as in-memory WAV data to the `/inference` endpoint using `POST` multipart/form-data.

## Files to modify
- `internal/audio/audio.go`
- `internal/stt/whisper.go`
- `cmd/bemo/main.go`

## Reuse
- Reuse the server management pattern (StartServer, StopServer, polling health endpoint) from `internal/llm/llama.go`.

## Steps
- [ ] **Step 1**: Modify `internal/audio/audio.go`
  - Implement `PCMToWav` to build a valid WAV container in-memory.
  - Modify `StartRecording` to pipe ffmpeg stdout as `-f s16le -` and return the `*exec.Cmd` and stdout reader.
- [ ] **Step 2**: Modify `internal/stt/whisper.go`
  - Change `Whisper` struct to wrap `whisper-server` with `StartServer`, `StopServer`, and port `8081`.
  - Implement `Transcribe` using HTTP client to post multipart form data to `/inference` with `response_format=text`.
- [ ] **Step 3**: Modify `cmd/bemo/main.go`
  - Change the whisper binary config to `"third_party/whisper.cpp/build/bin/whisper-server"`.
  - Start `ear` server on startup and defer its shutdown.
  - Change recording process in the loop to read raw PCM from the pipe concurrently, then construct the WAV in memory and transcribe.
- [ ] **Step 4**: Verification
  - Compile the code inside the development nix shell: `go build -o tmp/bemo ./cmd/bemo`.
  - Verify that both LLM and STT servers launch successfully and respond rapidly to voice commands.
