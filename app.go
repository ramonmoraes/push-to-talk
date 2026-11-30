package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Models are unloaded after sitting unused this long. Override with PTT_MODEL_TTL (e.g. "2m").
const defaultModelTTL = 30 * time.Minute

type ModelInfo struct {
	ID     string `json:"id"`
	Name   string `json:"name"`   // short name for buttons and table headers
	Label  string `json:"label"`  // full model name
	Method string `json:"method"` // how it produces live text
}

// allModels is every model the app knows, in loading-priority order.
var allModels = []ModelInfo{
	{ID: "nemotron", Name: "Nemotron", Label: "NVIDIA Nemotron 3.5 Streaming", Method: "True streaming · text appended every 560 ms · Auto runs an English and a Portuguese pass and keeps the more confident one"},
	{ID: "parakeet", Name: "Parakeet", Label: "NVIDIA Parakeet TDT 0.6B v3", Method: "Re-transcribes the sentence every 0.5 s · locks it in at each pause · can't be told the language (may hear Portuguese as Spanish)"},
	{ID: "whisper", Name: "Whisper", Label: "OpenAI Whisper large-v3-turbo", Method: "Re-transcribes the sentence every 1.5 s · locks it in at each pause"},
}

// Loading priority: the streaming model first, so live text appears soonest.
var loaders = map[string]func(string) (Model, error){
	"nemotron": func(d string) (Model, error) { return LoadNemotron(d) },
	"parakeet": func(d string) (Model, error) { return LoadParakeet(d) },
	"whisper":  func(d string) (Model, error) { return LoadWhisper(d) },
}

var partialInterval = map[string]time.Duration{
	"parakeet": 500 * time.Millisecond,
	"whisper":  1500 * time.Millisecond,
}

// LoadStats describes one cold load of a model into memory.
type LoadStats struct {
	Ms    int64   `json:"ms"`
	MemMB float64 `json:"memMB"` // process footprint growth while this model loaded
}

// ModelEvent is emitted on "model" when a model loads or unloads.
type ModelEvent struct {
	ID        string     `json:"id"`
	State     string     `json:"state"`               // unloaded | loading | ready | error
	ExpiresAt int64      `json:"expiresAt,omitempty"` // unix ms when the model unloads if unused
	Reason    string     `json:"reason,omitempty"`    // why it unloaded: idle | manual
	Load      *LoadStats `json:"load,omitempty"`
	Error     string     `json:"error,omitempty"`
}

// RunOptions are chosen on the page when recording starts.
type RunOptions struct {
	Models   []string `json:"models"`   // which models transcribe live
	Language string   `json:"language"` // auto | en | pt
}

type StartResult struct {
	Run    int64    `json:"run"`
	Models []string `json:"models"`
}

type StopResult struct {
	Run          int64   `json:"run"`
	AudioSeconds float64 `json:"audioSeconds"`
}

// ProcessStats is emitted on "stats" once a second.
type ProcessStats struct {
	MemMB      float64 `json:"memMB"`      // footprint (Activity Monitor "Memory")
	ResidentMB float64 `json:"residentMB"` // resident set size
	CPUPercent float64 `json:"cpuPercent"` // 100 = one full core
}

type App struct {
	ctx      context.Context
	recorder *Recorder
	models   *ModelManager
	ttl      time.Duration
	vadPath  string

	mu      sync.Mutex
	current *liveRun      // recording in progress, nil when idle
	stopRec chan struct{} // closes to stop the pump and level goroutines
	active  atomic.Int32  // recordings whose models are still finishing
	run     atomic.Int64
}

// selfTest is set by selftest.go when built with -tags selftest.
var selfTest func(*App)

func NewApp() *App { return &App{} }

func modelsDir() string {
	if d := os.Getenv("PTT_MODELS_DIR"); d != "" {
		return d
	}
	// `wails dev` runs from the project root.
	if wd, err := os.Getwd(); err == nil {
		if _, err := os.Stat(filepath.Join(wd, "models")); err == nil {
			return filepath.Join(wd, "models")
		}
	}
	// A locally built .app lives in build/bin inside the project, so walk up from the binary.
	if exe, err := os.Executable(); err == nil {
		for dir := filepath.Dir(exe); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
			candidate := filepath.Join(dir, "models")
			if _, err := os.Stat(filepath.Join(candidate, "sherpa-onnx-whisper-turbo")); err == nil {
				return candidate
			}
		}
	}
	return "models"
}

func modelTTL() time.Duration {
	if v := os.Getenv("PTT_MODEL_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			return d
		}
	}
	return defaultModelTTL
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	rec, err := NewRecorder()
	if err != nil {
		runtime.LogErrorf(ctx, "audio init: %v", err)
	}
	a.recorder = rec

	dir := modelsDir()
	a.vadPath = filepath.Join(dir, "silero_vad.onnx")
	a.ttl = modelTTL()
	a.models = NewModelManager(dir, a.ttl, func(ev ModelEvent) {
		switch ev.State {
		case "ready":
			if ev.Load != nil {
				runtime.LogInfof(ctx, "loaded %s in %dms (+%.0f MB)", ev.ID, ev.Load.Ms, ev.Load.MemMB)
			}
		case "unloaded":
			runtime.LogInfof(ctx, "unloaded %s (%s)", ev.ID, ev.Reason)
		}
		runtime.EventsEmit(ctx, "model", ev)
	})
	runtime.LogInfof(ctx, "models load on first recording and unload after %s idle", a.ttl)

	go a.reportProcessStats()
	if selfTest != nil {
		go selfTest(a)
	}
}

func (a *App) shutdown(_ context.Context) {
	if a.recorder != nil {
		a.recorder.Close()
	}
	if a.models != nil {
		a.models.Close()
	}
}

// Models returns each model's current load state (used when the page loads).
func (a *App) Models() []ModelEvent { return a.models.Status() }

func (a *App) ModelInfo() []ModelInfo { return modelList }

// IdleTimeoutSeconds is how long a model stays in memory after its last use.
func (a *App) IdleTimeoutSeconds() int64 { return int64(a.ttl.Seconds()) }

// UnloadModels frees all models now; they load again on the next recording.
func (a *App) UnloadModels() { a.models.UnloadAll("manual") }

func (a *App) reportProcessStats() {
	lastCPU, lastWall := cpuTime(), time.Now()
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for range t.C {
		cpu, now := cpuTime(), time.Now()
		f, r := memory()
		runtime.EventsEmit(a.ctx, "stats", ProcessStats{
			MemMB:      float64(f) / mb,
			ResidentMB: float64(r) / mb,
			CPUPercent: 100 * float64(cpu-lastCPU) / float64(now.Sub(lastWall)),
		})
		lastCPU, lastWall = cpu, now
	}
}

// StartRecording starts the microphone and the selected models right away. Text is
// streamed on "live" events while you talk. Models that are not loaded yet load in
// the background (streaming model first); audio is kept meanwhile and each model
// catches up once it is ready.
func (a *App) StartRecording(opts RunOptions) (StartResult, error) {
	if a.recorder == nil {
		return StartResult{}, errNoMic
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.current != nil {
		return StartResult{}, errors.New("already recording")
	}
	if a.active.Load() > 0 {
		return StartResult{}, errors.New("busy: the last recording is still being finalised")
	}

	var ids []string
	for _, m := range modelList { // keep loading priority order
		for _, want := range opts.Models {
			if want == m.ID {
				ids = append(ids, m.ID)
			}
		}
	}
	if len(ids) == 0 {
		return StartResult{}, errors.New("select at least one model")
	}
	language := opts.Language
	if language != LangEnglish && language != LangPortugue {
		language = LangAutoEnPt
	}

	if err := a.recorder.Start(); err != nil {
		return StartResult{}, err
	}
	r := &liveRun{
		run:      a.run.Add(1),
		language: language,
		buf:      &audioBuffer{},
		start:    time.Now(),
		stopped:  make(chan struct{}),
		emit: func(ev LiveEvent) {
			if ev.State == "final" && ev.Stats != nil {
				s := ev.Stats
				runtime.LogInfof(a.ctx, "run %d %s: first text %dms (load wait %dms), final %dms after stop, compute %dms (%.0f%% of real time): %q",
					ev.Run, ev.ID, s.FirstTextMs, s.LoadWaitMs, s.FinalAfterStopMs, s.ComputeMs, 100*s.ComputeShare, ev.Committed)
			}
			runtime.EventsEmit(a.ctx, "live", ev)
		},
	}
	a.current = r
	a.stopRec = make(chan struct{})
	a.models.Touch()
	a.active.Add(1)

	go a.pump(r, a.stopRec)
	go a.runModels(r, ids)
	return StartResult{Run: r.run, Models: ids}, nil
}

// pump copies new microphone audio into the recording buffer and drives the level meter.
// It never runs on the Core Audio thread.
func (a *App) pump(r *liveRun, stop chan struct{}) {
	t := time.NewTicker(pollEvery)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			r.buf.Append(a.recorder.SamplesSince(r.buf.Len()))
			runtime.EventsEmit(a.ctx, "level", a.recorder.Level())
		}
	}
}

// runModels starts one worker per model. Models are acquired in priority order so the
// streaming model loads first; each worker then runs on its own, catching up on the
// audio buffered while it loaded.
func (a *App) runModels(r *liveRun, ids []string) {
	defer a.active.Add(-1)
	var wg sync.WaitGroup
	prev := make(chan struct{})
	close(prev)
	for _, id := range ids {
		loaded := make(chan struct{})
		wg.Add(1)
		go func(prev <-chan struct{}) {
			defer wg.Done()
			r.emit(LiveEvent{ID: id, Run: r.run, State: "waiting"})
			<-prev // wait until the higher-priority model is loaded before loading this one
			t0 := time.Now()
			m, err := a.models.Acquire(id) // loads the model if needed
			close(loaded)
			if err != nil {
				r.emit(LiveEvent{ID: id, Run: r.run, State: "error", Error: err.Error()})
				return
			}
			defer a.models.Release(id)
			st := &LiveStats{LoadWaitMs: time.Since(t0).Milliseconds()}
			st.Cold = st.LoadWaitMs > 50
			r.emit(LiveEvent{ID: id, Run: r.run, State: "listening"})
			switch e := m.(type) {
			case *OnlineEngine:
				streamNemotron(r, e, st)
			case *Engine:
				streamSegmented(r, e, st, partialInterval[id], a.vadPath)
			}
		}(prev)
		prev = loaded
	}
	wg.Wait()
	runtime.EventsEmit(a.ctx, "run:done", r.run)
}

// StopRecording ends the capture. Each model finishes the last bit of audio and sends
// its final text as a "live" event with state "final"; then "run:done" is emitted.
func (a *App) StopRecording() StopResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	r := a.current
	if r == nil {
		return StopResult{}
	}
	a.current = nil
	close(a.stopRec)
	samples := a.recorder.Stop()
	if n := r.buf.Len(); n < len(samples) {
		r.buf.Append(samples[n:])
	}
	r.stopTime = time.Now()
	r.buf.Close()
	close(r.stopped)
	return StopResult{Run: r.run, AudioSeconds: float64(len(samples)) / sampleRate}
}

type appError string

func (e appError) Error() string { return string(e) }

const errNoMic = appError("microphone is not available")
