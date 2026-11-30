package main

import (
	"path/filepath"
	"testing"
	"time"

	sherpa "github.com/k2-fsa/sherpa-onnx-go-macos"
)

func TestSavedRecordingReadsBackAsTheSameAudio(t *testing.T) {
	original := concat(silence(300*time.Millisecond), []float32{0.5, -0.5, 0.25, -1, 1})
	path := filepath.Join(t.TempDir(), "recording.wav")
	if err := writeMono16kWav(path, original); err != nil {
		t.Fatal(err)
	}
	wave := sherpa.ReadWave(path)
	if wave == nil || wave.SampleRate != sampleRate || len(wave.Samples) != len(original) {
		t.Fatalf("read back %+v", wave)
	}
	const sixteenBitRoundingError = 1.0 / largestInt16Sample * 2
	for i := range original {
		if diff := wave.Samples[i] - original[i]; diff > sixteenBitRoundingError || diff < -sixteenBitRoundingError {
			t.Fatalf("sample %d: wrote %v, read %v", i, original[i], wave.Samples[i])
		}
	}
}
