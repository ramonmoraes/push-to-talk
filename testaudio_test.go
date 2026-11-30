package main

import (
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	sherpa "github.com/k2-fsa/sherpa-onnx-go-macos"
)

const (
	brazilianPortugueseSentence = "Oi, tudo bem? Hoje eu vou testar o reconhecimento de voz em português do Brasil."
	brazilianPortugueseVoice    = "Luciana"
	parakeetSampleWavs          = "models/sherpa-onnx-nemo-parakeet-tdt-0.6b-v3-int8/test_wavs/"
	whisperSampleWavs           = "models/sherpa-onnx-whisper-turbo/test_wavs/"
	sileroModelForTests         = "models/" + sileroModelFile
)

func runOrSkip(t *testing.T, command ...string) {
	t.Helper()
	if output, err := exec.Command(command[0], command[1:]...).CombinedOutput(); err != nil {
		t.Skipf("%v: %v %s", command, err, output)
	}
}

func resampledTo16kMono(t *testing.T, wavPath string) []float32 {
	t.Helper()
	resampled := filepath.Join(t.TempDir(), filepath.Base(wavPath)+".16k.wav")
	runOrSkip(t, "afconvert", "-f", "WAVE", "-d", "LEI16@16000", "-c", "1", wavPath, resampled)
	return sherpa.ReadWave(resampled).Samples
}

func spokenBrazilianPortuguese(t *testing.T) []float32 {
	t.Helper()
	aiff := filepath.Join(t.TempDir(), "pt.aiff")
	runOrSkip(t, "say", "-v", brazilianPortugueseVoice, "-o", aiff, brazilianPortugueseSentence)
	return resampledTo16kMono(t, aiff)
}

func silence(duration time.Duration) []float32 {
	return make([]float32, int(duration.Seconds()*sampleRate))
}

func concat(parts ...[]float32) []float32 {
	var joined []float32
	for _, part := range parts {
		joined = append(joined, part...)
	}
	return joined
}

func newTestRecording(publish func(LiveEvent)) *liveRecording {
	return &liveRecording{
		number:    1,
		language:  LangAutoEnglishOrPortuguese,
		audio:     &recordingAudio{},
		startedAt: time.Now(),
		stopped:   make(chan struct{}),
		publish:   publish,
	}
}

func (r *liveRecording) stopForTest() {
	r.stoppedAt = time.Now()
	r.audio.End()
	close(r.stopped)
}
