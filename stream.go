package main

import (
	"regexp"
	"strings"
	"sync"
	"time"

	sherpa "github.com/k2-fsa/sherpa-onnx-go-macos"
)

const (
	pollInterval                      = 50 * time.Millisecond
	sileroFrameSamples                = 512
	speechOnsetLookback               = sampleRate * 6 / 10
	contextAroundFinishedSentence     = sampleRate / 4
	maxLagBeforeSkippingProvisional   = sampleRate
	minSpeechForProvisionalText       = sampleRate / 2
	silenceThatFlushesLastStreamChunk = sampleRate * 6 / 10
	noSentenceInProgress              = -1
)

const (
	sileroSpeechProbabilityThreshold = 0.5
	pauseSecondsThatEndsSentence     = 0.5
	shortestSpeechSecondsNotNoise    = 0.25
	longestSentenceSecondsBeforeCut  = 20
	vadBufferSeconds                 = 60
)

type LiveState string

const (
	LiveWaitingForModel LiveState = "waiting"
	LiveListening       LiveState = "listening"
	LiveFinal           LiveState = "final"
	LiveFailed          LiveState = "error"
)

var whisperSoundEffectHallucination = regexp.MustCompile(`^[\s\*\[\(♪].*[\*\]\)♪]\s*$`)

type recordingAudio struct {
	mu      sync.Mutex
	samples []float32
	ended   bool
}

func (a *recordingAudio) Append(samples []float32) {
	a.mu.Lock()
	a.samples = append(a.samples, samples...)
	a.mu.Unlock()
}

func (a *recordingAudio) End() {
	a.mu.Lock()
	a.ended = true
	a.mu.Unlock()
}

func (a *recordingAudio) Len() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.samples)
}

func (a *recordingAudio) ReadFrom(from int) (newSamples []float32, recordingEnded bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if from >= len(a.samples) {
		return nil, a.ended
	}
	return append([]float32(nil), a.samples[from:]...), a.ended
}

func (a *recordingAudio) Slice(from, to int) []float32 {
	a.mu.Lock()
	defer a.mu.Unlock()
	from, to = max(0, from), min(to, len(a.samples))
	if from >= to {
		return nil
	}
	return append([]float32(nil), a.samples[from:to]...)
}

type LiveStats struct {
	FirstTextMs            int64   `json:"firstTextMs"`
	LoadWaitMs             int64   `json:"loadWaitMs"`
	FinalAfterStopMs       int64   `json:"finalAfterStopMs"`
	ComputeMs              int64   `json:"computeMs"`
	AudioSec               float64 `json:"audioSec"`
	ComputeShareOfRealTime float64 `json:"computeShare"`
	ModelCalls             int     `json:"decodes"`
	TextUpdates            int     `json:"updates"`
	HadToLoadModel         bool    `json:"cold"`
	PickedLanguage         string  `json:"lang,omitempty"`
}

type LiveEvent struct {
	ID              string     `json:"id"`
	Run             int64      `json:"run"`
	State           LiveState  `json:"state"`
	CommittedText   string     `json:"committed"`
	ProvisionalText string     `json:"partial"`
	PickedLanguage  string     `json:"lang,omitempty"`
	Stats           *LiveStats `json:"stats,omitempty"`
	Error           string     `json:"error,omitempty"`
}

type liveRecording struct {
	number    int64
	language  string
	audio     *recordingAudio
	startedAt time.Time
	stopped   chan struct{}
	stoppedAt time.Time
	publish   func(LiveEvent)

	destination        transcriptDestination
	typistIntoFrontApp *appendOnlyTypist
	transcriptMu       sync.Mutex
	transcript         string
	transcriptLanguage string
	transcriptModel    string
}

func (r *liveRecording) rememberTranscript(text, language, modelID string) {
	r.transcriptMu.Lock()
	r.transcript, r.transcriptLanguage, r.transcriptModel = text, language, modelID
	r.transcriptMu.Unlock()
}

func (r *liveRecording) finalTranscript() string {
	r.transcriptMu.Lock()
	defer r.transcriptMu.Unlock()
	return r.transcript
}

func (r *liveRecording) webhookMessage() WebhookMessage {
	r.transcriptMu.Lock()
	defer r.transcriptMu.Unlock()
	return WebhookMessage{
		Text:         strings.TrimSpace(r.transcript),
		Language:     r.transcriptLanguage,
		Model:        r.transcriptModel,
		AudioSeconds: float64(r.audio.Len()) / sampleRate,
		RecordedAt:   r.startedAt.Format(time.RFC3339),
	}
}

func (r *liveRecording) msSinceStopped() int64 {
	select {
	case <-r.stopped:
		return time.Since(r.stoppedAt).Milliseconds()
	default:
		return 0
	}
}

func (r *liveRecording) noteFirstText(stats *LiveStats, text string) {
	if stats.FirstTextMs == 0 && text != "" {
		stats.FirstTextMs = time.Since(r.startedAt).Milliseconds()
	}
}

func (r *liveRecording) publishFinal(id string, stats *LiveStats, text string) {
	stats.FinalAfterStopMs = r.msSinceStopped()
	stats.AudioSec = float64(r.audio.Len()) / sampleRate
	if stats.AudioSec > 0 {
		stats.ComputeShareOfRealTime = float64(stats.ComputeMs) / (stats.AudioSec * 1000)
	}
	r.publish(LiveEvent{ID: id, Run: r.number, State: LiveFinal, CommittedText: text, PickedLanguage: stats.PickedLanguage, Stats: stats})
}

func joinWords(parts ...string) string {
	return strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
}

func nemotronLanguagesToRunSideBySide(choice string) []string {
	if choice == LangAutoEnglishOrPortuguese {
		return []string{LangEnglish, LangPortuguese}
	}
	return []string{choice}
}

func streamAppendOnly(r *liveRecording, engine *StreamingEngine, stats *LiveStats) {
	languages := nemotronLanguagesToRunSideBySide(r.language)
	streams := make([]*sherpa.OnlineStream, len(languages))
	for i, language := range languages {
		streams[i] = engine.NewStream(language)
		defer sherpa.DeleteOnlineStream(streams[i])
	}

	samplesRead, shownText, shownLanguage := 0, "", ""
	for {
		newSamples, recordingEnded := r.audio.ReadFrom(samplesRead)
		samplesRead += len(newSamples)

		computeStart := time.Now()
		mostConfidentText, highestConfidence, mostConfidentLanguage := "", -1e9, ""
		for i, stream := range streams {
			if len(newSamples) > 0 {
				stream.AcceptWaveform(sampleRate, newSamples)
			}
			if recordingEnded {
				stream.AcceptWaveform(sampleRate, make([]float32, silenceThatFlushesLastStreamChunk))
				stream.InputFinished()
			}
			stats.ModelCalls += engine.DecodeEveryReadyChunk(stream)
			if text, confidence := engine.TextWithConfidence(stream); confidence > highestConfidence {
				mostConfidentText, highestConfidence, mostConfidentLanguage = text, confidence, languages[i]
			}
		}
		stats.ComputeMs += time.Since(computeStart).Milliseconds()

		if mostConfidentText != shownText || mostConfidentLanguage != shownLanguage {
			shownText, shownLanguage = mostConfidentText, mostConfidentLanguage
			stats.TextUpdates++
			r.noteFirstText(stats, shownText)
			if !recordingEnded {
				r.publish(LiveEvent{ID: engine.ID, Run: r.number, State: LiveListening, CommittedText: shownText, PickedLanguage: shownLanguage})
			}
		}
		if recordingEnded {
			stats.PickedLanguage = shownLanguage
			r.publishFinal(engine.ID, stats, shownText)
			return
		}
		time.Sleep(pollInterval)
	}
}

func newSentenceDetector(sileroModelPath string) *sherpa.VoiceActivityDetector {
	return sherpa.NewVoiceActivityDetector(&sherpa.VadModelConfig{
		SileroVad: sherpa.SileroVadModelConfig{
			Model:              sileroModelPath,
			Threshold:          sileroSpeechProbabilityThreshold,
			MinSilenceDuration: pauseSecondsThatEndsSentence,
			MinSpeechDuration:  shortestSpeechSecondsNotNoise,
			WindowSize:         sileroFrameSamples,
			MaxSpeechDuration:  longestSentenceSecondsBeforeCut,
		},
		SampleRate: sampleRate,
		NumThreads: 1,
	}, vadBufferSeconds)
}

func streamSentenceBySentence(r *liveRecording, engine *WholeClipEngine, stats *LiveStats, provisionalEvery time.Duration, sileroModelPath string) {
	detector := newSentenceDetector(sileroModelPath)
	if detector == nil {
		r.publish(LiveEvent{ID: engine.ID, Run: r.number, State: LiveFailed, Error: "could not load the voice activity detector (" + sileroModelPath + ")"})
		return
	}
	defer sherpa.DeleteVoiceActivityDetector(detector)

	var committedSentences []string
	provisionalSentence := ""
	samplesRead, samplesSeenByDetector := 0, 0
	var leftoverBelowOneFrame []float32
	sentenceStart, lastProvisionalAt := noSentenceInProgress, 0

	transcribeSpeechOnly := func(samples []float32) string {
		computeStart := time.Now()
		result := engine.Transcribe(samples, r.language)
		stats.ComputeMs += time.Since(computeStart).Milliseconds()
		stats.ModelCalls++
		if whisperSoundEffectHallucination.MatchString(result.Text) {
			return ""
		}
		return result.Text
	}
	publishCurrentText := func() {
		stats.TextUpdates++
		r.noteFirstText(stats, joinWords(append(committedSentences, provisionalSentence)...))
		r.publish(LiveEvent{ID: engine.ID, Run: r.number, State: LiveListening,
			CommittedText: joinWords(committedSentences...), ProvisionalText: provisionalSentence})
	}
	commitFinishedSentences := func(publish bool) {
		for !detector.IsEmpty() {
			sentence := detector.Front()
			detector.Pop()
			from := sentence.Start - contextAroundFinishedSentence
			to := sentence.Start + len(sentence.Samples) + contextAroundFinishedSentence
			if text := transcribeSpeechOnly(r.audio.Slice(from, to)); text != "" {
				committedSentences = append(committedSentences, text)
			}
			provisionalSentence, sentenceStart = "", noSentenceInProgress
			if publish {
				publishCurrentText()
			}
		}
	}

	for {
		newSamples, recordingEnded := r.audio.ReadFrom(samplesRead)
		samplesRead += len(newSamples)
		unseen := append(leftoverBelowOneFrame, newSamples...)
		for len(unseen) >= sileroFrameSamples {
			detector.AcceptWaveform(unseen[:sileroFrameSamples])
			unseen = unseen[sileroFrameSamples:]
			samplesSeenByDetector += sileroFrameSamples
			if sentenceStart == noSentenceInProgress && detector.IsSpeech() {
				sentenceStart = max(0, samplesSeenByDetector-speechOnsetLookback)
				lastProvisionalAt = samplesSeenByDetector
			}
			commitFinishedSentences(true)
		}
		leftoverBelowOneFrame = unseen

		if recordingEnded {
			if len(leftoverBelowOneFrame) > 0 {
				detector.AcceptWaveform(leftoverBelowOneFrame)
			}
			detector.Flush()
			commitFinishedSentences(false)
			r.publishFinal(engine.ID, stats, joinWords(committedSentences...))
			return
		}

		lag := r.audio.Len() - samplesSeenByDetector
		sentenceInProgress := sentenceStart != noSentenceInProgress
		caughtUp := lag < maxLagBeforeSkippingProvisional
		longEnough := samplesSeenByDetector-sentenceStart >= minSpeechForProvisionalText
		dueForProvisional := time.Duration(samplesSeenByDetector-lastProvisionalAt)*time.Second/sampleRate >= provisionalEvery
		if sentenceInProgress && caughtUp && longEnough && dueForProvisional {
			lastProvisionalAt = samplesSeenByDetector
			if text := transcribeSpeechOnly(r.audio.Slice(sentenceStart, samplesSeenByDetector)); text != provisionalSentence {
				provisionalSentence = text
				publishCurrentText()
			}
		}
		if lag < 4*sileroFrameSamples {
			time.Sleep(pollInterval)
		}
	}
}
