#!/usr/bin/env bash
set -euo pipefail

MODEL_DIR="models/piper"
OUT_DIR="tmp/piper_tests"
mkdir -p "$MODEL_DIR" "$OUT_DIR"

# Array of voices and their download URLs
# Format: "voice_name|onnx_url|json_url"
VOICES=(
  "en_US-lessac-medium|https://huggingface.co/rhasspy/piper-voices/resolve/v1.0.0/en/en_US/lessac/medium/en_US-lessac-medium.onnx|https://huggingface.co/rhasspy/piper-voices/resolve/v1.0.0/en/en_US/lessac/medium/en_US-lessac-medium.onnx.json"
  "en_US-amy-medium|https://huggingface.co/rhasspy/piper-voices/resolve/v1.0.0/en/en_US/amy/medium/en_US-amy-medium.onnx|https://huggingface.co/rhasspy/piper-voices/resolve/v1.0.0/en/en_US/amy/medium/en_US-amy-medium.onnx.json"
  "en_US-ryan-medium|https://huggingface.co/rhasspy/piper-voices/resolve/v1.0.0/en/en_US/ryan/medium/en_US-ryan-medium.onnx|https://huggingface.co/rhasspy/piper-voices/resolve/v1.0.0/en/en_US/ryan/medium/en_US-ryan-medium.onnx.json"
  "en_GB-jenny_dioco-medium|https://huggingface.co/rhasspy/piper-voices/resolve/v1.0.0/en/en_GB/jenny_dioco/medium/en_GB-jenny_dioco-medium.onnx|https://huggingface.co/rhasspy/piper-voices/resolve/v1.0.0/en/en_GB/jenny_dioco/medium/en_GB-jenny_dioco-medium.onnx.json"
)

TEST_TEXT="Hello! I am your local voice assistant, powered by Piper text-to-speech. Which of my voices do you prefer?"

echo "=== Piper TTS Tester ==="
for entry in "${VOICES[@]}"; do
  IFS="|" read -r name onnx_url json_url <<< "$entry"
  
  ONNX_FILE="$MODEL_DIR/$name.onnx"
  JSON_FILE="$MODEL_DIR/$name.onnx.json"
  
  echo ""
  echo "--- Voice: $name ---"
  
  # Download ONNX if missing
  if [ ! -f "$ONNX_FILE" ]; then
    echo "Downloading $name ONNX model..."
    curl -L -o "$ONNX_FILE" "$onnx_url"
  else
    echo "ONNX model already exists."
  fi
  
  # Download JSON config if missing
  if [ ! -f "$JSON_FILE" ]; then
    echo "Downloading $name config..."
    curl -L -o "$JSON_FILE" "$json_url"
  else
    echo "Config already exists."
  fi
  
  # Synthesize test audio
  OUT_FILE="$OUT_DIR/$name.wav"
  echo "Generating test audio to $OUT_FILE..."
  echo "$TEST_TEXT" | piper -m "$ONNX_FILE" -c "$JSON_FILE" -f "$OUT_FILE"
  echo "Audio generated successfully."
done

echo ""
echo "=== Generation Complete! ==="
echo "You can play the generated audio files in $OUT_DIR using 'play' or 'aplay':"
for entry in "${VOICES[@]}"; do
  IFS="|" read -r name _ _ <<< "$entry"
  echo "  - $name: play $OUT_DIR/$name.wav"
done
