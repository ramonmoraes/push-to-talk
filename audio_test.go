package main

import (
	"testing"
	"time"
)

// Starts and stops the microphone several times, like repeated recordings in the UI.
func TestRecorderStartStop(t *testing.T) {
	r, err := NewRecorder()
	if err != nil {
		t.Skip(err)
	}
	defer r.Close()
	for i := 0; i < 4; i++ {
		if err := r.Start(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(700 * time.Millisecond)
		s := r.Stop()
		t.Logf("round %d: %d samples (%.2fs)", i, len(s), float64(len(s))/sampleRate)
		if len(s) == 0 {
			t.Errorf("round %d: no samples captured", i)
		}
		time.Sleep(300 * time.Millisecond)
	}
}
