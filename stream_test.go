package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	sherpa "github.com/k2-fsa/sherpa-onnx-go-macos"
)

// speech builds a test recording: a Brazilian Portuguese sentence (macOS `say`),
// a 1.2 s pause, then an English sentence from the Parakeet sample files.
func speech(t *testing.T) []float32 {
	tmp := t.TempDir()
	aiff, pt := filepath.Join(tmp, "pt.aiff"), filepath.Join(tmp, "pt.wav")
	en := filepath.Join(tmp, "en.wav")
	cmds := [][]string{
		{"say", "-v", "Luciana", "-o", aiff, "Oi, tudo bem? Hoje eu vou testar o reconhecimento de voz em português do Brasil."},
		{"afconvert", "-f", "WAVE", "-d", "LEI16@16000", "-c", "1", aiff, pt},
		{"afconvert", "-f", "WAVE", "-d", "LEI16@16000", "-c", "1", "models/sherpa-onnx-nemo-parakeet-tdt-0.6b-v3-int8/test_wavs/en.wav", en},
	}
	for _, c := range cmds {
		if b, err := exec.Command(c[0], c[1:]...).CombinedOutput(); err != nil {
			t.Skipf("%v: %v %s", c, err, b)
		}
	}
	out := append([]float32{}, sherpa.ReadWave(pt).Samples...)
	out = append(out, make([]float32, sampleRate*12/10)...)
	return append(out, sherpa.ReadWave(en).Samples...)
}

// Plays the recording into the selected models (PTT_MODELS) in real time, like the microphone would,
// starting with nothing loaded, and checks each produces live and final text.
func TestLiveStreamingAllModels(t *testing.T) {
	if testing.Short() {
		t.Skip("real-time test")
	}
	audio := speech(t)
	if err := requireFiles("models/silero_vad.onnx"); err != nil {
		t.Skip(err)
	}
	models := NewModelManager("models", time.Minute, func(ModelEvent) {})
	defer models.Close()

	var mu sync.Mutex
	finals := map[string]LiveEvent{}
	updates := map[string]int{}
	r := &liveRun{run: 1, language: LangAutoEnPt, buf: &audioBuffer{}, start: time.Now(), stopped: make(chan struct{}),
		emit: func(ev LiveEvent) {
			mu.Lock()
			defer mu.Unlock()
			switch ev.State {
			case "final":
				finals[ev.ID] = ev
			case "listening":
				updates[ev.ID]++
				if updates[ev.ID] <= 40 && (ev.Committed != "" || ev.Partial != "") {
					t.Logf("%-8s %s ‖ %s", ev.ID, ev.Committed, ev.Partial)
				}
			case "error":
				t.Errorf("%s: %s", ev.ID, ev.Error)
			}
		}}

	var wg sync.WaitGroup
	for _, m := range modelList {
		id := m.ID
		wg.Add(1)
		go func() {
			defer wg.Done()
			t0 := time.Now()
			m, err := models.Acquire(id)
			if err != nil {
				t.Error(err)
				return
			}
			defer models.Release(id)
			st := &LiveStats{LoadWaitMs: time.Since(t0).Milliseconds(), Cold: true}
			switch e := m.(type) {
			case *OnlineEngine:
				streamNemotron(r, e, st)
			case *Engine:
				streamSegmented(r, e, st, partialInterval[id], "models/silero_vad.onnx")
			}
		}()
	}

	// Feed audio at real-time speed in 50 ms pieces.
	for i := 0; i < len(audio); i += sampleRate / 20 {
		r.buf.Append(audio[i:min(i+sampleRate/20, len(audio))])
		time.Sleep(50 * time.Millisecond)
	}
	r.stopTime = time.Now()
	r.buf.Close()
	close(r.stopped)
	wg.Wait()

	for _, m := range modelList {
		id := m.ID
		f, ok := finals[id]
		if !ok {
			t.Errorf("%s sent no final text", id)
			continue
		}
		s := f.Stats
		t.Logf("%-8s first text %5dms (load wait %4dms) · final %4dms after stop · compute %5dms = %3.0f%% of real time · %2d decodes · %2d updates\n         %q",
			id, s.FirstTextMs, s.LoadWaitMs, s.FinalAfterStopMs, s.ComputeMs, 100*s.ComputeShare, s.Decodes, s.Updates, f.Committed)
		low := strings.ToLower(f.Committed)
		if !strings.Contains(low, "tudo bem") || !strings.Contains(low, "country") {
			t.Errorf("%s final text is missing a sentence: %q", id, f.Committed)
		}
		if updates[id] < 2 {
			t.Errorf("%s only updated %d times; expected live updates", id, updates[id])
		}
	}
}
