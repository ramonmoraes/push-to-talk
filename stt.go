package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	sherpa "github.com/k2-fsa/sherpa-onnx-go-macos"
)

const sampleRate = 16000

const (
	LangAutoEnglishOrPortuguese = "auto"
	LangEnglish                 = "en"
	LangPortuguese              = "pt"
)

const (
	defaultFeatureDim         = 80
	wholeClipThreads          = 4
	streamingThreads          = 2
	whisperDetectsLanguage    = ""
	sherpaDefaultTailPadding  = -1
	nemotronLanguageOption    = "language"
	nemotronBuiltInAutoDetect = "auto"
)

var romanceLanguagesWhisperConfusesWithPortuguese = map[string]bool{
	"pt": true, "es": true, "gl": true, "ca": true, "it": true, "fr": true, "ro": true,
}

type LoadedModel interface{ Close() }

type Transcription struct {
	Text                   string
	Lang                   string
	OverriddenDetectedLang string
	Took                   time.Duration
}

type WholeClipEngine struct {
	ID                  string
	AcceptsLanguageHint bool

	mu     sync.Mutex
	rec    *sherpa.OfflineRecognizer
	config sherpa.OfflineRecognizerConfig
}

type StreamingEngine struct {
	ID string

	mu  sync.Mutex
	rec *sherpa.OnlineRecognizer
}

func isEnglishOrPortuguese(lang string) bool {
	return lang == LangEnglish || lang == LangPortuguese
}

func closestOfEnglishOrPortuguese(detected string) string {
	if romanceLanguagesWhisperConfusesWithPortuguese[detected] {
		return LangPortuguese
	}
	return LangEnglish
}

func wholeClipRecognizerDefaults() sherpa.OfflineRecognizerConfig {
	config := sherpa.OfflineRecognizerConfig{}
	config.FeatConfig.SampleRate = sampleRate
	config.FeatConfig.FeatureDim = defaultFeatureDim
	config.ModelConfig.NumThreads = wholeClipThreads
	config.ModelConfig.Provider = "cpu"
	config.DecodingMethod = "greedy_search"
	return config
}

var modelDirectoryName = map[string]string{
	"nemotron": "sherpa-onnx-nemotron-3.5-asr-streaming-0.6b-560ms-int8-2026-06-11",
	"parakeet": "sherpa-onnx-nemo-parakeet-tdt-0.6b-v3-int8",
	"whisper":  "sherpa-onnx-whisper-turbo",
}

func requireFiles(paths ...string) error {
	for _, path := range paths {
		if _, err := os.Stat(path); err != nil {
			return fmt.Errorf("missing model file %s (run make download-models)", path)
		}
	}
	return nil
}

func LoadParakeet(modelsDir string) (*WholeClipEngine, error) {
	dir := filepath.Join(modelsDir, modelDirectoryName["parakeet"])
	config := wholeClipRecognizerDefaults()
	config.ModelConfig.Transducer.Encoder = filepath.Join(dir, "encoder.int8.onnx")
	config.ModelConfig.Transducer.Decoder = filepath.Join(dir, "decoder.int8.onnx")
	config.ModelConfig.Transducer.Joiner = filepath.Join(dir, "joiner.int8.onnx")
	config.ModelConfig.Tokens = filepath.Join(dir, "tokens.txt")
	config.ModelConfig.ModelType = "nemo_transducer"

	if err := requireFiles(config.ModelConfig.Transducer.Encoder, config.ModelConfig.Transducer.Decoder,
		config.ModelConfig.Transducer.Joiner, config.ModelConfig.Tokens); err != nil {
		return nil, err
	}
	rec := sherpa.NewOfflineRecognizer(&config)
	if rec == nil {
		return nil, fmt.Errorf("sherpa-onnx failed to load Parakeet from %s", dir)
	}
	return &WholeClipEngine{ID: "parakeet", rec: rec, config: config}, nil
}

func LoadWhisper(modelsDir string) (*WholeClipEngine, error) {
	dir := filepath.Join(modelsDir, modelDirectoryName["whisper"])
	config := wholeClipRecognizerDefaults()
	config.ModelConfig.Whisper.Encoder = filepath.Join(dir, "turbo-encoder.int8.onnx")
	config.ModelConfig.Whisper.Decoder = filepath.Join(dir, "turbo-decoder.int8.onnx")
	config.ModelConfig.Whisper.Language = whisperDetectsLanguage
	config.ModelConfig.Whisper.Task = "transcribe"
	config.ModelConfig.Whisper.TailPaddings = sherpaDefaultTailPadding
	config.ModelConfig.Tokens = filepath.Join(dir, "turbo-tokens.txt")
	config.ModelConfig.ModelType = "whisper"

	if err := requireFiles(config.ModelConfig.Whisper.Encoder, config.ModelConfig.Whisper.Decoder,
		config.ModelConfig.Tokens); err != nil {
		return nil, err
	}
	rec := sherpa.NewOfflineRecognizer(&config)
	if rec == nil {
		return nil, fmt.Errorf("sherpa-onnx failed to load Whisper from %s", dir)
	}
	return &WholeClipEngine{ID: "whisper", rec: rec, config: config, AcceptsLanguageHint: true}, nil
}

func (e *WholeClipEngine) Transcribe(samples []float32, language string) Transcription {
	e.mu.Lock()
	defer e.mu.Unlock()

	start := time.Now()
	var result Transcription
	switch {
	case !e.AcceptsLanguageHint:
		result = e.transcribeLettingModelDetectLocked(samples)
	case isEnglishOrPortuguese(language):
		result = e.transcribeInLanguageLocked(samples, language)
	default:
		result = e.transcribeAsEnglishOrPortugueseLocked(samples)
	}
	result.Took = time.Since(start)
	return result
}

func (e *WholeClipEngine) transcribeLettingModelDetectLocked(samples []float32) Transcription {
	text, lang := e.decodeLocked(samples)
	return Transcription{Text: text, Lang: lang}
}

func (e *WholeClipEngine) transcribeInLanguageLocked(samples []float32, language string) Transcription {
	e.setLanguageLocked(language)
	text, _ := e.decodeLocked(samples)
	return Transcription{Text: text, Lang: language}
}

func (e *WholeClipEngine) transcribeAsEnglishOrPortugueseLocked(samples []float32) Transcription {
	e.setLanguageLocked(whisperDetectsLanguage)
	text, detected := e.decodeLocked(samples)
	if isEnglishOrPortuguese(detected) || text == "" {
		return Transcription{Text: text, Lang: detected}
	}
	redo := e.transcribeInLanguageLocked(samples, closestOfEnglishOrPortuguese(detected))
	redo.OverriddenDetectedLang = detected
	return redo
}

func (e *WholeClipEngine) setLanguageLocked(lang string) {
	if e.config.ModelConfig.Whisper.Language == lang {
		return
	}
	e.config.ModelConfig.Whisper.Language = lang
	e.rec.SetConfig(&e.config)
}

func (e *WholeClipEngine) decodeLocked(samples []float32) (text, lang string) {
	stream := sherpa.NewOfflineStream(e.rec)
	defer sherpa.DeleteOfflineStream(stream)
	stream.AcceptWaveform(sampleRate, samples)
	e.rec.Decode(stream)
	result := stream.GetResult()
	return strings.TrimSpace(result.Text), result.Lang
}

func (e *WholeClipEngine) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.rec != nil {
		sherpa.DeleteOfflineRecognizer(e.rec)
		e.rec = nil
	}
}

func LoadNemotron(modelsDir string) (*StreamingEngine, error) {
	dir := filepath.Join(modelsDir, modelDirectoryName["nemotron"])
	config := sherpa.OnlineRecognizerConfig{}
	config.FeatConfig.SampleRate = sampleRate
	config.FeatConfig.FeatureDim = defaultFeatureDim
	config.ModelConfig.Transducer.Encoder = filepath.Join(dir, "encoder.int8.onnx")
	config.ModelConfig.Transducer.Decoder = filepath.Join(dir, "decoder.int8.onnx")
	config.ModelConfig.Transducer.Joiner = filepath.Join(dir, "joiner.int8.onnx")
	config.ModelConfig.Tokens = filepath.Join(dir, "tokens.txt")
	config.ModelConfig.NumThreads = streamingThreads
	config.ModelConfig.Provider = "cpu"
	config.DecodingMethod = "greedy_search"

	if err := requireFiles(config.ModelConfig.Transducer.Encoder, config.ModelConfig.Transducer.Decoder,
		config.ModelConfig.Transducer.Joiner, config.ModelConfig.Tokens); err != nil {
		return nil, err
	}
	rec := sherpa.NewOnlineRecognizer(&config)
	if rec == nil {
		return nil, fmt.Errorf("sherpa-onnx failed to load Nemotron from %s", dir)
	}
	return &StreamingEngine{ID: "nemotron", rec: rec}, nil
}

func (e *StreamingEngine) NewStream(language string) *sherpa.OnlineStream {
	stream := sherpa.NewOnlineStream(e.rec)
	if isEnglishOrPortuguese(language) {
		stream.SetOption(nemotronLanguageOption, language)
	} else {
		stream.SetOption(nemotronLanguageOption, nemotronBuiltInAutoDetect)
	}
	return stream
}

func (e *StreamingEngine) DecodeEveryReadyChunk(stream *sherpa.OnlineStream) (chunksDecoded int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for e.rec.IsReady(stream) {
		e.rec.Decode(stream)
		chunksDecoded++
	}
	return chunksDecoded
}

func (e *StreamingEngine) TextWithConfidence(stream *sherpa.OnlineStream) (text string, confidence float64) {
	e.mu.Lock()
	result := e.rec.GetResult(stream)
	e.mu.Unlock()
	var parsed struct {
		TokenLogProbs []float64 `json:"ys_probs"`
	}
	if json.Unmarshal([]byte(result.Json), &parsed) == nil {
		confidence = expectedCorrectTokens(parsed.TokenLogProbs)
	}
	return joinWords(result.Text), confidence
}

func expectedCorrectTokens(tokenLogProbs []float64) float64 {
	total := 0.0
	for _, logProb := range tokenLogProbs {
		total += 1 + logProb
	}
	return total
}

func (e *StreamingEngine) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.rec != nil {
		sherpa.DeleteOnlineRecognizer(e.rec)
		e.rec = nil
	}
}
