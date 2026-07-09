package audio

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"syscall"
)

// PCMToWav prepends a 44-byte WAV header to raw PCM data.
func PCMToWav(pcmData []byte, sampleRate int, numChannels int, bitsPerSample int) []byte {
	header := make([]byte, 44)

	// ChunkID: "RIFF"
	copy(header[0:4], "RIFF")

	// ChunkSize: 36 + SubChunk2Size
	fileSize := uint32(36 + len(pcmData))
	header[4] = byte(fileSize)
	header[5] = byte(fileSize >> 8)
	header[6] = byte(fileSize >> 16)
	header[7] = byte(fileSize >> 24)

	// Format: "WAVE"
	copy(header[8:12], "WAVE")

	// Subchunk1ID: "fmt "
	copy(header[12:16], "fmt ")

	// Subchunk1Size: 16
	header[16] = 16
	header[17] = 0
	header[18] = 0
	header[19] = 0

	// AudioFormat: 1 (PCM)
	header[20] = 1
	header[21] = 0

	// NumChannels: numChannels
	header[22] = byte(numChannels)
	header[23] = byte(numChannels >> 8)

	// SampleRate: sampleRate
	header[24] = byte(sampleRate)
	header[25] = byte(sampleRate >> 8)
	header[26] = byte(sampleRate >> 16)
	header[27] = byte(sampleRate >> 24)

	// ByteRate: SampleRate * NumChannels * BitsPerSample/8
	byteRate := uint32(sampleRate * numChannels * bitsPerSample / 8)
	header[28] = byte(byteRate)
	header[29] = byte(byteRate >> 8)
	header[30] = byte(byteRate >> 16)
	header[31] = byte(byteRate >> 24)

	// BlockAlign: NumChannels * BitsPerSample/8
	blockAlign := uint16(numChannels * bitsPerSample / 8)
	header[32] = byte(blockAlign)
	header[33] = byte(blockAlign >> 8)

	// BitsPerSample: bitsPerSample
	header[34] = byte(bitsPerSample)
	header[35] = byte(bitsPerSample >> 8)

	// Subchunk2ID: "data"
	copy(header[36:40], "data")

	// Subchunk2Size: len(pcmData)
	dataSize := uint32(len(pcmData))
	header[40] = byte(dataSize)
	header[41] = byte(dataSize >> 8)
	header[42] = byte(dataSize >> 16)
	header[43] = byte(dataSize >> 24)

	return append(header, pcmData...)
}

// StartRecording starts the ffmpeg tool in the background to capture mono 16kHz raw PCM audio.
// It redirects the raw PCM to the stdout pipe.
func StartRecording() (*exec.Cmd, io.ReadCloser, error) {
	// We use ffmpeg to record from alsa default source.
	// -y overwrites existing files, -f alsa captures default mic, -ar 16000 sets 16kHz rate,
	// -ac 1 sets to 1 mono channel, and -af highpass=f=80 adds a highpass filter.
	// We output raw s16le PCM to stdout.
	cmd := exec.Command("ffmpeg", "-y", "-f", "alsa", "-i", "default", "-ar", "16000", "-ac", "1", "-af", "highpass=f=80", "-f", "s16le", "-")

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get stdout pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, nil, fmt.Errorf("failed to start ffmpeg recording process: %w (ensure 'ffmpeg' is installed)", err)
	}
	return cmd, stdout, nil
}

// StopRecording gracefully terminates the background recording process by sending SIGINT.
// This allows SoX to write standard WAV headers before exiting.
func StopRecording(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}

	// Send SIGINT for graceful shutdown
	if err := cmd.Process.Signal(syscall.SIGINT); err != nil {
		_ = cmd.Process.Kill()
		return fmt.Errorf("failed to send SIGINT to recording process: %w", err)
	}

	// Wait for process completion
	_ = cmd.Wait()
	return nil
}

// Play plays a WAV audio file using the SoX 'play' command.
func Play(ctx context.Context, inputPath string) error {
	cmd := exec.CommandContext(ctx, "play", "-q", inputPath)
	return cmd.Run()
}
