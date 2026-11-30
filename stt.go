package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	sherpa "github.com/k2-fsa/sherpa-onnx-go-macos"
)

const sampleRate = 16000

// Engine wraps one sherpa-onnx offline recognizer. sherpa recognizers are not
// safe for concurrent Decode calls, so each engine serialises its own work.
type Engine struct {
	ID    string
	Label string

	mu   sync.Mutex
	rec  *sherpa.OfflineRecognizer
	cfg  sherpa.OfflineRecognizerConfig // kept so the language can be changed with SetConfig
	runs atomic.Int64                   // transcriptions since load; the first one is "cold"

	// SetsLanguage is true for models that accept a language hint (Whisper).
	// Parakeet has no language input; it detects the language by itself.
	SetsLanguage bool
}

// Language choices from the UI.
const (
	LangAutoEnPt = "auto" // detect, but only accept English or Portuguese
	LangEnglish  = "en"
	LangPortugue = "pt"
)

// Result is one transcription.
type Result struct {
	Text string
	Lang string
	// Detected is set when Whisper first detected a language other than English or
	// Portuguese and the clip was transcribed again with Lang forced.
	Detected string
	Took     time.Duration
}

// nearestEnPt maps a language Whisper detected to English or Portuguese.
// Accented Portuguese is most often mistaken for a related Romance language.
func nearestEnPt(lang string) string {
	switch lang {
	case "pt", "es", "gl", "ca", "it", "fr", "ro":
		return LangPortugue
	default:
		return LangEnglish
	}
}

func baseConfig() sherpa.OfflineRecognizerConfig {
	cfg := sherpa.OfflineRecognizerConfig{}
	cfg.FeatConfig.SampleRate = sampleRate
	cfg.FeatConfig.FeatureDim = 80 // NeMo and Whisper models override this from their own metadata
	cfg.ModelConfig.NumThreads = 4
	cfg.ModelConfig.Provider = "cpu"
	cfg.DecodingMethod = "greedy_search"
	return cfg
}

func requireFiles(paths ...string) error {
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			return fmt.Errorf("missing model file %s (run ./scripts/download-models.sh)", p)
		}
	}
	return nil
}

func LoadParakeet(modelsDir string) (*Engine, error) {
	dir := filepath.Join(modelsDir, "sherpa-onnx-nemo-parakeet-tdt-0.6b-v3-int8")
	cfg := baseConfig()
	cfg.ModelConfig.Transducer.Encoder = filepath.Join(dir, "encoder.int8.onnx")
	cfg.ModelConfig.Transducer.Decoder = filepath.Join(dir, "decoder.int8.onnx")
	cfg.ModelConfig.Transducer.Joiner = filepath.Join(dir, "joiner.int8.onnx")
	cfg.ModelConfig.Tokens = filepath.Join(dir, "tokens.txt")
	cfg.ModelConfig.ModelType = "nemo_transducer"

	if err := requireFiles(cfg.ModelConfig.Transducer.Encoder, cfg.ModelConfig.Transducer.Decoder,
		cfg.ModelConfig.Transducer.Joiner, cfg.ModelConfig.Tokens); err != nil {
		return nil, err
	}
	rec := sherpa.NewOfflineRecognizer(&cfg)
	if rec == nil {
		return nil, fmt.Errorf("sherpa-onnx failed to load Parakeet from %s", dir)
	}
	return &Engine{ID: "parakeet", Label: "NVIDIA Parakeet TDT 0.6B v3", rec: rec, cfg: cfg}, nil
}

func LoadWhisper(modelsDir string) (*Engine, error) {
	dir := filepath.Join(modelsDir, "sherpa-onnx-whisper-turbo")
	cfg := baseConfig()
	cfg.ModelConfig.Whisper.Encoder = filepath.Join(dir, "turbo-encoder.int8.onnx")
	cfg.ModelConfig.Whisper.Decoder = filepath.Join(dir, "turbo-decoder.int8.onnx")
	cfg.ModelConfig.Whisper.Language = "" // auto-detect
	cfg.ModelConfig.Whisper.Task = "transcribe"
	cfg.ModelConfig.Whisper.TailPaddings = -1 // sherpa default
	cfg.ModelConfig.Tokens = filepath.Join(dir, "turbo-tokens.txt")
	cfg.ModelConfig.ModelType = "whisper"

	if err := requireFiles(cfg.ModelConfig.Whisper.Encoder, cfg.ModelConfig.Whisper.Decoder,
		cfg.ModelConfig.Tokens); err != nil {
		return nil, err
	}
	rec := sherpa.NewOfflineRecognizer(&cfg)
	if rec == nil {
		return nil, fmt.Errorf("sherpa-onnx failed to load Whisper from %s", dir)
	}
	return &Engine{ID: "whisper", Label: "OpenAI Whisper large-v3-turbo", rec: rec, cfg: cfg, SetsLanguage: true}, nil
}

// Transcribe runs the model on 16 kHz mono float32 samples.
//
// language is LangAutoEnPt, LangEnglish or LangPortugue. Models without a language
// input (Parakeet) ignore it. For Whisper, a forced language is passed straight
// through; in auto mode Whisper detects the language, and if it picks anything other
// than English or Portuguese the clip is transcribed again with the closer of the two.
func (e *Engine) Transcribe(samples []float32, language string) Result {
	e.mu.Lock()
	defer e.mu.Unlock()

	start := time.Now()
	if !e.SetsLanguage {
		text, lang := e.decode(samples)
		return Result{Text: text, Lang: lang, Took: time.Since(start)}
	}

	if language == LangEnglish || language == LangPortugue {
		e.setLanguage(language)
		text, _ := e.decode(samples)
		return Result{Text: text, Lang: language, Took: time.Since(start)}
	}

	e.setLanguage("")
	text, lang := e.decode(samples)
	if lang == LangEnglish || lang == LangPortugue || text == "" {
		return Result{Text: text, Lang: lang, Took: time.Since(start)}
	}
	forced := nearestEnPt(lang)
	e.setLanguage(forced)
	text, _ = e.decode(samples)
	return Result{Text: text, Lang: forced, Detected: lang, Took: time.Since(start)}
}

// setLanguage changes Whisper's language ("" = detect). Caller holds e.mu.
func (e *Engine) setLanguage(lang string) {
	if e.cfg.ModelConfig.Whisper.Language == lang {
		return
	}
	e.cfg.ModelConfig.Whisper.Language = lang
	e.rec.SetConfig(&e.cfg)
}

// decode runs one pass of the model. Caller holds e.mu.
func (e *Engine) decode(samples []float32) (text, lang string) {
	s := sherpa.NewOfflineStream(e.rec)
	defer sherpa.DeleteOfflineStream(s)
	s.AcceptWaveform(sampleRate, samples)
	e.rec.Decode(s)
	r := s.GetResult()
	return strings.TrimSpace(r.Text), r.Lang
}

func (e *Engine) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.rec != nil {
		sherpa.DeleteOfflineRecognizer(e.rec)
		e.rec = nil
	}
}

// Model is anything the ModelManager can load and unload.
type Model interface{ Close() }

// OnlineEngine wraps a streaming (cache-aware) sherpa-onnx recognizer: audio is fed
// in small pieces and text grows as you speak, without re-processing old audio.
type OnlineEngine struct {
	ID    string
	Label string

	mu  sync.Mutex
	rec *sherpa.OnlineRecognizer
}

func LoadNemotron(modelsDir string) (*OnlineEngine, error) {
	dir := filepath.Join(modelsDir, "sherpa-onnx-nemotron-3.5-asr-streaming-0.6b-560ms-int8-2026-06-11")
	cfg := sherpa.OnlineRecognizerConfig{}
	cfg.FeatConfig.SampleRate = sampleRate
	cfg.FeatConfig.FeatureDim = 80
	cfg.ModelConfig.Transducer.Encoder = filepath.Join(dir, "encoder.int8.onnx")
	cfg.ModelConfig.Transducer.Decoder = filepath.Join(dir, "decoder.int8.onnx")
	cfg.ModelConfig.Transducer.Joiner = filepath.Join(dir, "joiner.int8.onnx")
	cfg.ModelConfig.Tokens = filepath.Join(dir, "tokens.txt")
	cfg.ModelConfig.NumThreads = 2 // each 560 ms chunk takes ~45 ms; more threads buy little
	cfg.ModelConfig.Provider = "cpu"
	cfg.DecodingMethod = "greedy_search"

	if err := requireFiles(cfg.ModelConfig.Transducer.Encoder, cfg.ModelConfig.Transducer.Decoder,
		cfg.ModelConfig.Transducer.Joiner, cfg.ModelConfig.Tokens); err != nil {
		return nil, err
	}
	rec := sherpa.NewOnlineRecognizer(&cfg)
	if rec == nil {
		return nil, fmt.Errorf("sherpa-onnx failed to load Nemotron from %s", dir)
	}
	return &OnlineEngine{ID: "nemotron", Label: "NVIDIA Nemotron 3.5 ASR Streaming 0.6B", rec: rec}, nil
}

// NewStream starts a stream. language is LangAutoEnPt, LangEnglish or LangPortugue.
// Nemotron's own "auto" often mistakes Brazilian Portuguese for Spanish, so for
// English/Portuguese auto-detection the caller runs one "en" and one "pt" stream instead.
func (e *OnlineEngine) NewStream(language string) *sherpa.OnlineStream {
	s := sherpa.NewOnlineStream(e.rec)
	if language == LangEnglish || language == LangPortugue {
		s.SetOption("language", language)
	} else {
		s.SetOption("language", "auto")
	}
	return s
}

// DecodeReady decodes every complete chunk buffered in s and returns how many it decoded.
func (e *OnlineEngine) DecodeReady(s *sherpa.OnlineStream) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := 0
	for e.rec.IsReady(s) {
		e.rec.Decode(s)
		n++
	}
	return n
}

func (e *OnlineEngine) Text(s *sherpa.OnlineStream) string {
	text, _ := e.Result(s)
	return text
}

// Result returns the stream's text and a confidence score: the sum of (1 + log p) over
// the decoded tokens, i.e. roughly "how many tokens the model is sure about". A stream
// forced to the wrong language drops words and is less sure of the rest, so it scores lower.
func (e *OnlineEngine) Result(s *sherpa.OnlineStream) (text string, score float64) {
	e.mu.Lock()
	r := e.rec.GetResult(s)
	e.mu.Unlock()
	var j struct {
		YsProbs []float64 `json:"ys_probs"`
	}
	if json.Unmarshal([]byte(r.Json), &j) == nil {
		for _, p := range j.YsProbs {
			score += 1 + p
		}
	}
	return strings.Join(strings.Fields(r.Text), " "), score
}

func (e *OnlineEngine) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.rec != nil {
		sherpa.DeleteOnlineRecognizer(e.rec)
		e.rec = nil
	}
}
