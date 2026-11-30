package main

import (
	"testing"
	"time"
)

func TestRecorderCapturesAudioAcrossRepeatedStartStopWithoutCrashing(t *testing.T) {
	recorder, err := NewRecorder()
	if err != nil {
		t.Skip(err)
	}
	defer recorder.Close()
	for round := 0; round < 4; round++ {
		if err := recorder.Start(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(700 * time.Millisecond)
		captured := recorder.Stop()
		t.Logf("round %d: %d samples (%.2fs)", round, len(captured), float64(len(captured))/sampleRate)
		if len(captured) == 0 {
			t.Errorf("round %d: no samples captured", round)
		}
		time.Sleep(300 * time.Millisecond)
	}
}
