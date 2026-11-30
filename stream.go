package main

import (
	"regexp"
	"strings"
	"sync"
	"time"

	sherpa "github.com/k2-fsa/sherpa-onnx-go-macos"
)

// Live transcription while recording.
//
// Nemotron is a true streaming model: audio goes in 560 ms chunks and text is only
// ever appended. Parakeet and Whisper only work on whole clips, so for them we do
// what most local dictation apps do: a voice-activity detector (Silero VAD) splits
// the audio at pauses; while you are mid-sentence the model re-transcribes the
// sentence so far every `interval` (provisional text), and when you pause it
// transcribes the finished sentence once more and commits it.

const (
	pollEvery      = 50 * time.Millisecond
	vadWindow      = 512                 // Silero VAD frame at 16 kHz (32 ms)
	vadPreroll     = sampleRate * 6 / 10 // VAD notices speech ~0.3–0.5 s late; start a bit earlier
	segmentPadding = sampleRate / 4      // context added around a finished segment
	maxBacklog     = sampleRate          // skip provisional re-decodes while more than 1 s behind
	nemotronTail   = sampleRate * 6 / 10 // silence fed at the end so the last chunk is decoded
	minPartialLen  = sampleRate / 2      // don't re-decode less than 0.5 s of speech
)

// audioBuffer holds one recording. The pump appends to it; workers read from it.
type audioBuffer struct {
	mu      sync.Mutex
	samples []float32
	done    bool
}

func (b *audioBuffer) Append(s []float32) {
	b.mu.Lock()
	b.samples = append(b.samples, s...)
	b.mu.Unlock()
}

func (b *audioBuffer) Close() {
	b.mu.Lock()
	b.done = true
	b.mu.Unlock()
}

func (b *audioBuffer) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.samples)
}

// Read returns a copy of everything after from, and whether the recording has ended.
// When done is true the returned samples are the last ones.
func (b *audioBuffer) Read(from int) ([]float32, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if from >= len(b.samples) {
		return nil, b.done
	}
	out := make([]float32, len(b.samples)-from)
	copy(out, b.samples[from:])
	return out, b.done
}

func (b *audioBuffer) Slice(from, to int) []float32 {
	b.mu.Lock()
	defer b.mu.Unlock()
	from, to = max(0, from), min(to, len(b.samples))
	if from >= to {
		return nil
	}
	out := make([]float32, to-from)
	copy(out, b.samples[from:to])
	return out
}

// LiveStats are the per-model measurements for one recording.
type LiveStats struct {
	FirstTextMs      int64   `json:"firstTextMs"`      // recording start → first words shown (0 = never)
	LoadWaitMs       int64   `json:"loadWaitMs"`       // time spent waiting for the model to load
	FinalAfterStopMs int64   `json:"finalAfterStopMs"` // recording stop → final text ready
	ComputeMs        int64   `json:"computeMs"`        // total time inside the model
	AudioSec         float64 `json:"audioSec"`
	ComputeShare     float64 `json:"computeShare"`   // ComputeMs / audio length; above 1 it cannot keep up
	Decodes          int     `json:"decodes"`        // model calls (chunks for Nemotron, re-decodes for the others)
	Updates          int     `json:"updates"`        // times the text on screen changed
	Cold             bool    `json:"cold"`           // the model had to load for this recording
	Lang             string  `json:"lang,omitempty"` // language picked in auto mode (Nemotron)
}

// LiveEvent is emitted on "live" whenever a model's text for the current recording changes.
type LiveEvent struct {
	ID        string     `json:"id"`
	Run       int64      `json:"run"`
	State     string     `json:"state"`          // waiting (model loading) | listening | final | error
	Committed string     `json:"committed"`      // text that will not change any more
	Partial   string     `json:"partial"`        // provisional text for the sentence in progress
	Lang      string     `json:"lang,omitempty"` // language currently picked (Nemotron in auto mode)
	Stats     *LiveStats `json:"stats,omitempty"`
	Error     string     `json:"error,omitempty"`
}

// liveRun is one recording shared by all model workers.
type liveRun struct {
	run      int64
	language string
	buf      *audioBuffer
	start    time.Time
	stopped  chan struct{} // closed when recording stops
	stopTime time.Time     // valid after stopped is closed
	emit     func(LiveEvent)
}

func (r *liveRun) sinceStop() int64 {
	select {
	case <-r.stopped:
		return time.Since(r.stopTime).Milliseconds()
	default:
		return 0
	}
}

func joinText(parts ...string) string {
	return strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
}

func (r *liveRun) finish(id string, st *LiveStats, committed string) {
	st.FinalAfterStopMs = r.sinceStop()
	st.AudioSec = float64(r.buf.Len()) / sampleRate
	if st.AudioSec > 0 {
		st.ComputeShare = float64(st.ComputeMs) / (st.AudioSec * 1000)
	}
	r.emit(LiveEvent{ID: id, Run: r.run, State: "final", Committed: committed, Lang: st.Lang, Stats: st})
}

// streamNemotron feeds audio to Nemotron as it arrives; text only ever grows.
//
// In auto mode it runs an English and a Portuguese stream side by side (each costs
// ~11% of real time) and shows whichever is more confident: Nemotron's built-in
// detection tends to hear Brazilian Portuguese as Spanish.
func streamNemotron(r *liveRun, e *OnlineEngine, st *LiveStats) {
	id := e.ID
	langs := []string{r.language}
	if r.language == LangAutoEnPt {
		langs = []string{LangEnglish, LangPortugue}
	}
	streams := make([]*sherpa.OnlineStream, len(langs))
	for i, l := range langs {
		streams[i] = e.NewStream(l)
		defer sherpa.DeleteOnlineStream(streams[i])
	}

	pos, last, lastLang := 0, "", ""
	for {
		chunk, done := r.buf.Read(pos)
		pos += len(chunk)
		t0 := time.Now()
		best, bestScore, bestLang := "", -1e9, ""
		for i, s := range streams {
			if len(chunk) > 0 {
				s.AcceptWaveform(sampleRate, chunk)
			}
			if done {
				s.AcceptWaveform(sampleRate, make([]float32, nemotronTail))
				s.InputFinished()
			}
			st.Decodes += e.DecodeReady(s)
			if text, score := e.Result(s); score > bestScore {
				best, bestScore, bestLang = text, score, langs[i]
			}
		}
		st.ComputeMs += time.Since(t0).Milliseconds()

		if best != last || bestLang != lastLang {
			last, lastLang = best, bestLang
			st.Updates++
			if st.FirstTextMs == 0 && best != "" {
				st.FirstTextMs = time.Since(r.start).Milliseconds()
			}
			if !done {
				r.emit(LiveEvent{ID: id, Run: r.run, State: "listening", Committed: best, Lang: bestLang})
			}
		}
		if done {
			st.Lang = lastLang
			r.finish(id, st, last)
			return
		}
		time.Sleep(pollEvery)
	}
}

// Whisper sometimes "hears" sound effects in noise: *music*, [Applause], (laughs).
var nonSpeech = regexp.MustCompile(`^[\s\*\[\(♪].*[\*\]\)♪]\s*$`)

// streamSegmented runs a whole-clip model (Parakeet, Whisper) live using VAD segments.
func streamSegmented(r *liveRun, e *Engine, st *LiveStats, interval time.Duration, vadPath string) {
	id := e.ID
	vad := sherpa.NewVoiceActivityDetector(&sherpa.VadModelConfig{
		SileroVad: sherpa.SileroVadModelConfig{
			Model:              vadPath,
			Threshold:          0.5,
			MinSilenceDuration: 0.5,  // a pause this long ends a sentence
			MinSpeechDuration:  0.25, // ignore clicks and short noises
			WindowSize:         vadWindow,
			MaxSpeechDuration:  20, // Whisper sees at most 30 s; cut long monologues earlier
		},
		SampleRate: sampleRate,
		NumThreads: 1,
	}, 60)
	if vad == nil {
		r.emit(LiveEvent{ID: id, Run: r.run, State: "error", Error: "could not load the voice activity detector (" + vadPath + ")"})
		return
	}
	defer sherpa.DeleteVoiceActivityDetector(vad)

	var committed []string
	partial := ""
	fed, read := 0, 0 // samples given to the VAD; samples read from the buffer
	var pending []float32
	uttStart, lastPartialAt := -1, 0

	decode := func(samples []float32) string {
		t0 := time.Now()
		res := e.Transcribe(samples, r.language)
		st.ComputeMs += time.Since(t0).Milliseconds()
		st.Decodes++
		if nonSpeech.MatchString(res.Text) {
			return ""
		}
		return res.Text
	}
	show := func() {
		text := joinText(append(committed, partial)...)
		st.Updates++
		if st.FirstTextMs == 0 && text != "" {
			st.FirstTextMs = time.Since(r.start).Milliseconds()
		}
		r.emit(LiveEvent{ID: id, Run: r.run, State: "listening", Committed: joinText(committed...), Partial: partial})
	}
	commitSegments := func(final bool) {
		for !vad.IsEmpty() {
			seg := vad.Front()
			vad.Pop()
			from, to := seg.Start-segmentPadding, seg.Start+len(seg.Samples)+segmentPadding
			if text := decode(r.buf.Slice(from, to)); text != "" {
				committed = append(committed, text)
			}
			partial, uttStart = "", -1
			if !final {
				show()
			}
		}
	}

	for {
		chunk, done := r.buf.Read(read)
		read += len(chunk)
		pending = append(pending, chunk...)
		for len(pending) >= vadWindow {
			vad.AcceptWaveform(pending[:vadWindow])
			pending = pending[vadWindow:]
			fed += vadWindow
			if uttStart < 0 && vad.IsSpeech() {
				uttStart, lastPartialAt = max(0, fed-vadPreroll), fed
			}
			commitSegments(false)
		}

		if done {
			if len(pending) > 0 {
				vad.AcceptWaveform(pending)
			}
			vad.Flush()
			commitSegments(true)
			r.finish(id, st, joinText(committed...))
			return
		}

		// Provisional text for the sentence in progress, unless we are still catching up.
		behind := r.buf.Len() - fed
		if uttStart >= 0 && behind < maxBacklog && fed-uttStart >= minPartialLen &&
			time.Duration(fed-lastPartialAt)*time.Second/sampleRate >= interval {
			lastPartialAt = fed
			if text := decode(r.buf.Slice(uttStart, fed)); text != partial {
				partial = text
				show()
			}
		}
		if behind < vadWindow*4 {
			time.Sleep(pollEvery)
		}
	}
}
