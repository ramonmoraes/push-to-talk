package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sherpa "github.com/k2-fsa/sherpa-onnx-go-macos"
)

// Loads both models and transcribes the sample WAVs shipped with them.
// Skipped when models are not downloaded.
func TestEnginesTranscribeSamples(t *testing.T) {
	wavs := []string{
		"models/sherpa-onnx-nemo-parakeet-tdt-0.6b-v3-int8/test_wavs/en.wav",
		"models/sherpa-onnx-nemo-parakeet-tdt-0.6b-v3-int8/test_wavs/es.wav",
		"models/sherpa-onnx-whisper-turbo/test_wavs/0.wav",
	}
	// The sample files use mixed sample rates; resample to 16 kHz like the mic recorder does.
	tmp := t.TempDir()
	for i, p := range wavs {
		out := filepath.Join(tmp, filepath.Base(filepath.Dir(filepath.Dir(p)))+"-"+filepath.Base(p))
		if b, err := exec.Command("afconvert", "-f", "WAVE", "-d", "LEI16@16000", "-c", "1", p, out).CombinedOutput(); err != nil {
			t.Skipf("afconvert %s: %v %s", p, err, b)
		}
		wavs[i] = out
	}
	for id, load := range map[string]func(string) (*Engine, error){"parakeet": LoadParakeet, "whisper": LoadWhisper} {
		if !modelEnabled(id) {
			continue
		}
		e, err := load("models")
		if err != nil {
			t.Skip(err)
		}
		for _, p := range wavs {
			w := sherpa.ReadWave(p)
			if w == nil || w.SampleRate != sampleRate {
				t.Fatalf("bad wav %s", p)
			}
			r := e.Transcribe(w.Samples, LangAutoEnPt)
			text, lang, took := r.Text, r.Lang, r.Took
			secs := float64(len(w.Samples)) / sampleRate
			t.Logf("%-8s %4.1fs audio -> %5dms  lang=%q  %q", e.ID, secs, took.Milliseconds(), lang, text)
			if text == "" {
				t.Errorf("%s returned empty text for %s", e.ID, p)
			}
		}
		e.Close()
	}
}

// Synthesises a Brazilian Portuguese clip with macOS `say` and checks each language mode.
func TestLanguageModes(t *testing.T) {
	tmp := t.TempDir()
	aiff, wav := filepath.Join(tmp, "pt.aiff"), filepath.Join(tmp, "pt.wav")
	if b, err := exec.Command("say", "-v", "Luciana", "-o", aiff,
		"Oi, tudo bem? Hoje eu vou testar o reconhecimento de voz em português do Brasil.").CombinedOutput(); err != nil {
		t.Skipf("say: %v %s", err, b)
	}
	if b, err := exec.Command("afconvert", "-f", "WAVE", "-d", "LEI16@16000", "-c", "1", aiff, wav).CombinedOutput(); err != nil {
		t.Skipf("afconvert: %v %s", err, b)
	}
	samples := sherpa.ReadWave(wav).Samples

	if modelEnabled("whisper") {
		t.Run("whisper", func(t *testing.T) { testWhisperLanguages(t, samples) })
	}
	if modelEnabled("nemotron") {
		t.Run("nemotron", func(t *testing.T) { testNemotronLanguages(t, samples) })
	}
	if modelEnabled("parakeet") {
		t.Run("parakeet", func(t *testing.T) { testParakeetPortuguese(t, samples) })
	}
}

func testWhisperLanguages(t *testing.T, samples []float32) {
	w, err := LoadWhisper("models")
	if err != nil {
		t.Skip(err)
	}
	defer w.Close()
	for _, lang := range []string{LangAutoEnPt, LangPortugue, LangEnglish} {
		r := w.Transcribe(samples, lang)
		t.Logf("whisper %-4s -> lang=%s detected=%q %dms %q", lang, r.Lang, r.Detected, r.Took.Milliseconds(), r.Text)
		want := map[string]string{LangAutoEnPt: "pt", LangPortugue: "pt", LangEnglish: "en"}[lang]
		if r.Lang != want {
			t.Errorf("whisper %s: lang %q, want %q", lang, r.Lang, want)
		}
	}
}

func testParakeetPortuguese(t *testing.T, samples []float32) {
	p, err := LoadParakeet("models")
	if err != nil {
		t.Skip(err)
	}
	defer p.Close()
	r := p.Transcribe(samples, LangEnglish) // Parakeet ignores the setting
	t.Logf("parakeet -> %q", r.Text)
	if !strings.Contains(strings.ToLower(r.Text), "tudo bem") {
		t.Errorf("parakeet did not transcribe Portuguese: %q", r.Text)
	}
}

// Nemotron in auto mode must pick Portuguese for a Brazilian Portuguese clip
// (its own detector tends to hear Spanish).
func testNemotronLanguages(t *testing.T, samples []float32) {
	e, err := LoadNemotron("models")
	if err != nil {
		t.Skip(err)
	}
	defer e.Close()
	r := &liveRun{run: 1, language: LangAutoEnPt, buf: &audioBuffer{}, start: time.Now(), stopped: make(chan struct{})}
	var final LiveEvent
	r.emit = func(ev LiveEvent) {
		if ev.State == "final" {
			final = ev
		}
	}
	r.buf.Append(samples)
	r.stopTime = time.Now()
	r.buf.Close()
	close(r.stopped)
	streamNemotron(r, e, &LiveStats{})
	t.Logf("nemotron auto -> lang=%s %q", final.Lang, final.Committed)
	if final.Lang != LangPortugue || !strings.Contains(strings.ToLower(final.Committed), "tudo bem") {
		t.Errorf("nemotron auto: lang %q text %q, want Portuguese", final.Lang, final.Committed)
	}
}
