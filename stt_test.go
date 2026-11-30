package main

import (
	"strings"
	"testing"
)

func TestWholeClipEnginesTranscribeTheBundledSamples(t *testing.T) {
	samples := map[string][]float32{
		"en.wav (Parakeet sample)": resampledTo16kMono(t, parakeetSampleWavs+"en.wav"),
		"es.wav (Parakeet sample)": resampledTo16kMono(t, parakeetSampleWavs+"es.wav"),
		"0.wav (Whisper sample)":   resampledTo16kMono(t, whisperSampleWavs+"0.wav"),
	}
	for id, load := range map[string]func(string) (*WholeClipEngine, error){"parakeet": LoadParakeet, "whisper": LoadWhisper} {
		if !modelEnabled(id) {
			continue
		}
		engine, err := load("models")
		if err != nil {
			t.Skip(err)
		}
		for name, audio := range samples {
			result := engine.Transcribe(audio, LangAutoEnglishOrPortuguese)
			t.Logf("%-8s %-24s %4.1fs audio -> %5dms lang=%q %q", id, name, float64(len(audio))/sampleRate, result.Took.Milliseconds(), result.Lang, result.Text)
			if result.Text == "" {
				t.Errorf("%s returned no text for %s", id, name)
			}
		}
		engine.Close()
	}
}

func TestBrazilianPortugueseIsTranscribedAsPortuguese(t *testing.T) {
	portuguese := spokenBrazilianPortuguese(t)
	if modelEnabled("whisper") {
		t.Run("whisper honours each language setting", func(t *testing.T) { whisperHonoursLanguageSetting(t, portuguese) })
	}
	if modelEnabled("nemotron") {
		t.Run("nemotron auto picks Portuguese not Spanish", func(t *testing.T) { nemotronAutoPicksPortuguese(t, portuguese) })
	}
	if modelEnabled("parakeet") {
		t.Run("parakeet detects Portuguese by itself", func(t *testing.T) { parakeetDetectsPortuguese(t, portuguese) })
	}
}

func whisperHonoursLanguageSetting(t *testing.T, portuguese []float32) {
	whisper, err := LoadWhisper("models")
	if err != nil {
		t.Skip(err)
	}
	defer whisper.Close()
	expectedLanguage := map[string]string{
		LangAutoEnglishOrPortuguese: LangPortuguese,
		LangPortuguese:              LangPortuguese,
		LangEnglish:                 LangEnglish,
	}
	for setting, want := range expectedLanguage {
		result := whisper.Transcribe(portuguese, setting)
		t.Logf("whisper %-4s -> lang=%s overridden=%q %dms %q", setting, result.Lang, result.OverriddenDetectedLang, result.Took.Milliseconds(), result.Text)
		if result.Lang != want {
			t.Errorf("whisper %s: lang %q, want %q", setting, result.Lang, want)
		}
	}
}

func parakeetDetectsPortuguese(t *testing.T, portuguese []float32) {
	parakeet, err := LoadParakeet("models")
	if err != nil {
		t.Skip(err)
	}
	defer parakeet.Close()
	result := parakeet.Transcribe(portuguese, LangEnglish)
	t.Logf("parakeet -> %q", result.Text)
	if !strings.Contains(strings.ToLower(result.Text), "tudo bem") {
		t.Errorf("parakeet did not transcribe Portuguese: %q", result.Text)
	}
}

func nemotronAutoPicksPortuguese(t *testing.T, portuguese []float32) {
	nemotron, err := LoadNemotron("models")
	if err != nil {
		t.Skip(err)
	}
	defer nemotron.Close()
	var final LiveEvent
	recording := newTestRecording(func(event LiveEvent) {
		if event.State == LiveFinal {
			final = event
		}
	})
	recording.audio.Append(portuguese)
	recording.stopForTest()
	streamAppendOnly(recording, nemotron, &LiveStats{})
	t.Logf("nemotron auto -> lang=%s %q", final.PickedLanguage, final.CommittedText)
	if final.PickedLanguage != LangPortuguese || !strings.Contains(strings.ToLower(final.CommittedText), "tudo bem") {
		t.Errorf("nemotron auto: lang %q text %q, want Portuguese", final.PickedLanguage, final.CommittedText)
	}
}
