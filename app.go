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

const (
	envModelsDir                  = "PTT_MODELS_DIR"
	envIdleTimeBeforeUnload       = "PTT_MODEL_TTL"
	defaultIdleTimeBeforeUnload   = 30 * time.Minute
	loadWaitThatCountsAsColdStart = 50 * time.Millisecond
	sileroModelFile               = "silero_vad.onnx"
	modelThatMarksTheModelsDir    = "sherpa-onnx-whisper-turbo"
)

const (
	eventModelState   = "model"
	eventLiveText     = "live"
	eventMicLevel     = "level"
	eventProcessStats = "stats"
	eventRunFinished  = "run:done"
	eventOpenWebhook  = "webhook:configure"
	eventOpenOutbox   = "outbox:open"
)

var errOutboxUnavailable = errors.New("the outbox database could not be opened; see the log")

type transcriptDestination int

const (
	transcriptStaysInWindow transcriptDestination = iota
	transcriptTypedIntoFrontApp
	transcriptSentToWebhook
)

const (
	webhookTestText       = "This is a test from Push to Talk."
	webhookTestDeliveryID = "test"
	eventOutboxChanged    = "outbox"
)

var errNoMicrophone = errors.New("microphone is not available")

type ModelInfo struct {
	ID             string `json:"id"`
	ShortName      string `json:"name"`
	FullName       string `json:"label"`
	LiveTextMethod string `json:"method"`
}

var modelsInLoadingPriority = []ModelInfo{
	{ID: "nemotron", ShortName: "Nemotron", FullName: "NVIDIA Nemotron 3.5 Streaming", LiveTextMethod: "True streaming · text appended every 560 ms · Auto runs an English and a Portuguese pass and keeps the more confident one"},
	{ID: "parakeet", ShortName: "Parakeet", FullName: "NVIDIA Parakeet TDT 0.6B v3", LiveTextMethod: "Re-transcribes the sentence every 0.5 s · locks it in at each pause · can't be told the language (may hear Portuguese as Spanish)"},
	{ID: "whisper", ShortName: "Whisper", FullName: "OpenAI Whisper large-v3-turbo", LiveTextMethod: "Re-transcribes the sentence every 1.5 s · locks it in at each pause"},
}

var loaders = map[string]func(modelsDir string) (LoadedModel, error){
	"nemotron": func(dir string) (LoadedModel, error) { return LoadNemotron(dir) },
	"parakeet": func(dir string) (LoadedModel, error) { return LoadParakeet(dir) },
	"whisper":  func(dir string) (LoadedModel, error) { return LoadWhisper(dir) },
}

var provisionalTextInterval = map[string]time.Duration{
	"parakeet": 500 * time.Millisecond,
	"whisper":  1500 * time.Millisecond,
}

type LoadStats struct {
	DurationMs        int64   `json:"ms"`
	FootprintGrowthMB float64 `json:"memMB"`
}

type ModelEvent struct {
	ID              string     `json:"id"`
	State           ModelState `json:"state"`
	UnloadsAtUnixMs int64      `json:"expiresAt,omitempty"`
	Reason          string     `json:"reason,omitempty"`
	Load            *LoadStats `json:"load,omitempty"`
	Error           string     `json:"error,omitempty"`
}

type RunOptions struct {
	ModelIDs []string `json:"models"`
	Language string   `json:"language"`
}

type StartResult struct {
	Run      int64    `json:"run"`
	ModelIDs []string `json:"models"`
}

type StopResult struct {
	Run          int64   `json:"run"`
	AudioSeconds float64 `json:"audioSeconds"`
}

type ProcessStats struct {
	ActivityMonitorMB   float64 `json:"memMB"`
	ResidentMB          float64 `json:"residentMB"`
	CPUPercentOfOneCore float64 `json:"cpuPercent"`
}

type App struct {
	ctx                  context.Context
	recorder             *Recorder
	models               *ModelManager
	idleTimeBeforeUnload time.Duration
	sileroModelPath      string

	mu                  sync.Mutex
	recordingInProgress *liveRecording
	stopPumping         chan struct{}
	recordingsFinishing atomic.Int32
	lastRunNumber       atomic.Int64

	microphoneWarmedForTalkKey bool
	heldKeyRuns                map[transcriptDestination]int64
	talkKey                    *capsLockTalkKey
	modelsInstalledOnDisk      []ModelInfo
	talkKeyModelID             string
	webhook                    WebhookConfig
	webhookHotkeyID            string
	runShowingTheOverlay       int64
	outbox                     *outbox
	outboxWorker               *outboxWorker
}

type WebhookSettingsView struct {
	Config      WebhookConfig `json:"config"`
	HotkeyTitle string        `json:"hotkey"`
	Methods     []string      `json:"methods"`
}

var selfTestHook func(*App)

func NewApp() *App { return &App{heldKeyRuns: map[transcriptDestination]int64{}} }

func locateModelsDir() string {
	if dir := os.Getenv(envModelsDir); dir != "" {
		return dir
	}
	if dir, found := modelsDirUnderWorkingDir(); found {
		return dir
	}
	if dir, found := modelsDirAboveExecutable(); found {
		return dir
	}
	if dir, found := modelsDirInApplicationSupport(); found {
		return dir
	}
	return "models"
}

func modelsDirUnderWorkingDir() (string, bool) {
	workingDir, err := os.Getwd()
	if err != nil {
		return "", false
	}
	dir := filepath.Join(workingDir, "models")
	_, err = os.Stat(dir)
	return dir, err == nil
}

func modelsDirAboveExecutable() (string, bool) {
	executable, err := os.Executable()
	if err != nil {
		return "", false
	}
	for dir := filepath.Dir(executable); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		candidate := filepath.Join(dir, "models")
		if _, err := os.Stat(filepath.Join(candidate, modelThatMarksTheModelsDir)); err == nil {
			return candidate, true
		}
	}
	return "", false
}

func modelsDirInApplicationSupport() (string, bool) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", false
	}
	dir := filepath.Join(home, "Library", "Application Support", "Push to Talk", "models")
	_, err = os.Stat(filepath.Join(dir, modelThatMarksTheModelsDir))
	return dir, err == nil
}

func idleTimeBeforeUnload() time.Duration {
	if value := os.Getenv(envIdleTimeBeforeUnload); value != "" {
		if duration, err := time.ParseDuration(value); err == nil && duration > 0 {
			return duration
		}
	}
	return defaultIdleTimeBeforeUnload
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	recorder, err := NewRecorder()
	if err != nil {
		runtime.LogErrorf(ctx, "audio init: %v", err)
	}
	a.recorder = recorder

	modelsDir := locateModelsDir()
	a.sileroModelPath = filepath.Join(modelsDir, sileroModelFile)
	a.idleTimeBeforeUnload = idleTimeBeforeUnload()
	a.models = NewModelManager(modelsDir, a.idleTimeBeforeUnload, a.publishModelEvent)
	runtime.LogInfof(ctx, "models load on first recording and unload after %s idle", a.idleTimeBeforeUnload)

	installMenuBarIcon(a.openWindow, a.showLogs, a.quit)
	settings := loadSettings()
	a.modelsInstalledOnDisk = installedModels(modelsDir)
	a.talkKeyModelID = chooseTalkKeyModel(settings.TalkKeyModel, a.modelsInstalledOnDisk)
	listModelsInMenuBar(a.modelsInstalledOnDisk, a.talkKeyModelID)
	onModelChosenFromMenuBar(a.useModelForTalkKey)
	runtime.LogInfof(ctx, "Caps Lock dictation uses %s", a.talkKeyModelID)
	go turnTalkKeyEdgesIntoGestures(talkKeyEdges, holdLongerThanThisToTalk, talkKeyGestures{
		pressed:     a.warmMicrophoneInCaseThisBecomesAHold,
		tapped:      a.discardWarmMicrophoneAndToggleCapsLock,
		holdStarted: func() { a.startHeldKeyRecording(transcriptTypedIntoFrontApp) },
		holdEnded:   func() { a.stopHeldKeyRecording(transcriptTypedIntoFrontApp) },
	})
	a.setUpWebhookKey(settings)
	a.talkKey = startCapsLockTalkKey(func(format string, args ...any) { runtime.LogInfof(ctx, format, args...) })

	go a.publishProcessStatsEverySecond()
	if selfTestHook != nil {
		go selfTestHook(a)
	}
}

func (a *App) publishModelEvent(event ModelEvent) {
	switch {
	case event.State == ModelReady && event.Load != nil:
		runtime.LogInfof(a.ctx, "loaded %s in %dms (+%.0f MB)", event.ID, event.Load.DurationMs, event.Load.FootprintGrowthMB)
	case event.State == ModelUnloaded:
		runtime.LogInfof(a.ctx, "unloaded %s (%s)", event.ID, event.Reason)
	}
	runtime.EventsEmit(a.ctx, eventModelState, event)
}

func (a *App) publishLiveEvent(event LiveEvent) {
	if event.State == LiveFinal && event.Stats != nil {
		s := event.Stats
		runtime.LogInfof(a.ctx, "run %d %s: first text %dms (load wait %dms), final %dms after stop, compute %dms (%.0f%% of real time): %q",
			event.Run, event.ID, s.FirstTextMs, s.LoadWaitMs, s.FinalAfterStopMs, s.ComputeMs, 100*s.ComputeShareOfRealTime, event.CommittedText)
	}
	runtime.EventsEmit(a.ctx, eventLiveText, event)
}

func (a *App) shutdown(_ context.Context) {
	if a.talkKey != nil {
		a.talkKey.Release()
	}
	a.closeOutbox()
	if a.recorder != nil {
		a.recorder.Close()
	}
	if a.models != nil {
		a.models.Close()
	}
}

func (a *App) Models() []ModelEvent { return a.models.Status() }

func (a *App) ModelInfo() []ModelInfo { return enabledModelList }

func (a *App) IdleTimeoutSeconds() int64 { return int64(a.idleTimeBeforeUnload.Seconds()) }

func (a *App) UnloadModels() { a.models.UnloadAllNotInUse(UnloadedOnRequest) }

func (a *App) publishProcessStatsEverySecond() {
	previousCPU, previousWall := processCPUTimeAcrossAllThreads(), time.Now()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for range ticker.C {
		cpu, now := processCPUTimeAcrossAllThreads(), time.Now()
		footprint, resident := processMemory()
		runtime.EventsEmit(a.ctx, eventProcessStats, ProcessStats{
			ActivityMonitorMB:   float64(footprint) / bytesPerMB,
			ResidentMB:          float64(resident) / bytesPerMB,
			CPUPercentOfOneCore: 100 * float64(cpu-previousCPU) / float64(now.Sub(previousWall)),
		})
		previousCPU, previousWall = cpu, now
	}
}

func selectedInLoadingPriority(requested []string) []string {
	var ids []string
	for _, model := range enabledModelList {
		for _, id := range requested {
			if id == model.ID {
				ids = append(ids, model.ID)
			}
		}
	}
	return ids
}

func normalizedLanguage(choice string) string {
	if isEnglishOrPortuguese(choice) {
		return choice
	}
	return LangAutoEnglishOrPortuguese
}

func (a *App) StartRecording(options RunOptions) (StartResult, error) {
	return a.startRecording(options, transcriptStaysInWindow)
}

func (a *App) startRecording(options RunOptions, destination transcriptDestination) (StartResult, error) {
	if a.recorder == nil {
		return StartResult{}, errNoMicrophone
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.recordingInProgress != nil {
		return StartResult{}, errors.New("already recording")
	}
	if a.recordingsFinishing.Load() > 0 {
		return StartResult{}, errors.New("busy: the last recording is still being finalised")
	}
	ids := selectedInLoadingPriority(options.ModelIDs)
	if len(ids) == 0 {
		return StartResult{}, errors.New("select at least one model")
	}

	if a.microphoneWarmedForTalkKey {
		a.microphoneWarmedForTalkKey = false
	} else if err := a.recorder.Start(); err != nil {
		return StartResult{}, err
	}
	recording := &liveRecording{
		number:      a.lastRunNumber.Add(1),
		language:    normalizedLanguage(options.Language),
		audio:       &recordingAudio{},
		startedAt:   time.Now(),
		stopped:     make(chan struct{}),
		destination: destination,
	}
	showsLiveTextInOverlay := destination != transcriptStaysInWindow
	if destination == transcriptTypedIntoFrontApp {
		recording.typistIntoFrontApp = startAppendOnlyTypist(keystrokesIntoFrontApp{})
	}
	if showsLiveTextInOverlay {
		a.runShowingTheOverlay = recording.number
		showOverlay("", "")
	}
	recording.publish = func(event LiveEvent) {
		typist := recording.typistIntoFrontApp
		switch {
		case event.State == LiveFinal:
			recording.rememberTranscript(event.CommittedText, event.PickedLanguage, event.ID)
			if showsLiveTextInOverlay {
				showOverlay(lastPartThatFitsTheOverlay(event.CommittedText, ""))
			}
			if typist != nil {
				typist.FinishWith(event.CommittedText)
			}
		case event.State == LiveListening && showsLiveTextInOverlay:
			showOverlay(lastPartThatFitsTheOverlay(event.CommittedText, event.ProvisionalText))
			if typist != nil {
				typist.TypeFinishedPhrases(event.CommittedText)
			}
		}
		a.publishLiveEvent(event)
	}
	a.recordingInProgress = recording
	a.stopPumping = make(chan struct{})
	a.models.ResetIdleTimers()
	a.recordingsFinishing.Add(1)

	showIndicator(IndicatorRecording)
	go a.pumpMicrophoneIntoRecording(recording, a.stopPumping)
	go a.loadInPriorityOrderAndStream(recording, ids)
	return StartResult{Run: recording.number, ModelIDs: ids}, nil
}

func (a *App) pumpMicrophoneIntoRecording(recording *liveRecording, stop chan struct{}) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			recording.audio.Append(a.recorder.SamplesSince(recording.audio.Len()))
			runtime.EventsEmit(a.ctx, eventMicLevel, a.recorder.Level())
		}
	}
}

func (a *App) loadInPriorityOrderAndStream(recording *liveRecording, ids []string) {
	defer a.recordingsFinishing.Add(-1)
	var workers sync.WaitGroup
	higherPriorityLoaded := closedChannel()
	for _, id := range ids {
		thisLoaded := make(chan struct{})
		workers.Add(1)
		go func(higherPriorityLoaded <-chan struct{}) {
			defer workers.Done()
			a.streamWithModel(recording, id, higherPriorityLoaded, thisLoaded)
		}(higherPriorityLoaded)
		higherPriorityLoaded = thisLoaded
	}
	workers.Wait()
	a.finishTypingIfLive(recording)
	a.sendToWebhookIfAsked(recording)
	showIndicator(IndicatorIdle)
	runtime.EventsEmit(a.ctx, eventRunFinished, recording.number)
}

func (a *App) streamWithModel(recording *liveRecording, id string, higherPriorityLoaded <-chan struct{}, thisLoaded chan<- struct{}) {
	recording.publish(LiveEvent{ID: id, Run: recording.number, State: LiveWaitingForModel})
	<-higherPriorityLoaded
	waitStart := time.Now()
	model, err := a.models.Acquire(id)
	close(thisLoaded)
	if err != nil {
		recording.publish(LiveEvent{ID: id, Run: recording.number, State: LiveFailed, Error: err.Error()})
		return
	}
	defer a.models.Release(id)

	loadWait := time.Since(waitStart)
	stats := &LiveStats{LoadWaitMs: loadWait.Milliseconds(), HadToLoadModel: loadWait > loadWaitThatCountsAsColdStart}
	recording.publish(LiveEvent{ID: id, Run: recording.number, State: LiveListening})
	switch engine := model.(type) {
	case *StreamingEngine:
		streamAppendOnly(recording, engine, stats)
	case *WholeClipEngine:
		streamSentenceBySentence(recording, engine, stats, provisionalTextInterval[id], a.sileroModelPath)
	}
}

func closedChannel() chan struct{} {
	ch := make(chan struct{})
	close(ch)
	return ch
}

func (a *App) StopRecording() StopResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	recording := a.recordingInProgress
	if recording == nil {
		return StopResult{}
	}
	a.recordingInProgress = nil
	close(a.stopPumping)
	everythingRecorded := a.recorder.Stop()
	if alreadyPumped := recording.audio.Len(); alreadyPumped < len(everythingRecorded) {
		recording.audio.Append(everythingRecorded[alreadyPumped:])
	}
	showIndicator(IndicatorTranscribing)
	recording.stoppedAt = time.Now()
	recording.audio.End()
	close(recording.stopped)
	return StopResult{Run: recording.number, AudioSeconds: float64(len(everythingRecorded)) / sampleRate}
}

func (a *App) openWindow() {
	bringAppToFront()
	runtime.WindowShow(a.ctx)
	runtime.WindowUnminimise(a.ctx)
}

func (a *App) showLogs() {
	if err := openLogInConsoleSoItUpdatesLive(); err != nil {
		runtime.LogErrorf(a.ctx, "could not open %s: %v", logFilePath(), err)
	}
}

func (a *App) quit() {
	a.StopRecording()
	runtime.Quit(a.ctx)
}

func (a *App) warmMicrophoneInCaseThisBecomesAHold() {
	a.mu.Lock()
	defer a.mu.Unlock()
	busy := a.recorder == nil || a.recordingInProgress != nil || a.recordingsFinishing.Load() > 0 || a.microphoneWarmedForTalkKey
	if busy {
		return
	}
	if err := a.recorder.Start(); err != nil {
		runtime.LogErrorf(a.ctx, "talk key: %v", err)
		return
	}
	a.microphoneWarmedForTalkKey = true
}

func (a *App) discardWarmMicrophoneAndToggleCapsLock() {
	runtime.LogInfo(a.ctx, "talk key: tap, toggling Caps Lock")
	toggleCapsLockLikeANormalPress()
	a.discardWarmMicrophone()
}

func (a *App) discardWarmMicrophone() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.microphoneWarmedForTalkKey {
		a.microphoneWarmedForTalkKey = false
		a.recorder.Stop()
	}
}

const preferredTalkKeyModel = "parakeet"

func (a *App) currentTalkKeyModel() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.talkKeyModelID
}

func (a *App) useModelForTalkKey(modelID string) {
	a.mu.Lock()
	a.talkKeyModelID = modelID
	a.mu.Unlock()
	listModelsInMenuBar(a.modelsInstalledOnDisk, modelID)
	if err := changeSettings(func(settings *savedSettings) { settings.TalkKeyModel = modelID }); err != nil {
		runtime.LogErrorf(a.ctx, "could not save the model choice: %v", err)
	}
	runtime.LogInfof(a.ctx, "Caps Lock dictation now uses %s, from the next hold", modelID)
}

func heldKeyName(destination transcriptDestination) string {
	if destination == transcriptSentToWebhook {
		return "webhook key"
	}
	return "talk key"
}

func (a *App) startHeldKeyRecording(destination transcriptDestination) {
	runtime.LogInfof(a.ctx, "%s: held, recording", heldKeyName(destination))
	started, err := a.startRecording(RunOptions{ModelIDs: []string{a.currentTalkKeyModel()}, Language: LangAutoEnglishOrPortuguese}, destination)
	if err != nil {
		runtime.LogInfof(a.ctx, "%s: not recording: %v", heldKeyName(destination), err)
		a.discardWarmMicrophone()
		return
	}
	a.mu.Lock()
	a.heldKeyRuns[destination] = started.Run
	a.mu.Unlock()
}

func (a *App) stopHeldKeyRecording(destination transcriptDestination) {
	a.mu.Lock()
	run := a.heldKeyRuns[destination]
	delete(a.heldKeyRuns, destination)
	stillOurRecording := run != 0 && a.recordingInProgress != nil && a.recordingInProgress.number == run
	a.mu.Unlock()
	if !stillOurRecording {
		return
	}
	stopped := a.StopRecording()
	runtime.LogInfof(a.ctx, "%s: released after %.1fs of audio, transcribing", heldKeyName(destination), stopped.AudioSeconds)
}

func (a *App) finishTypingIfLive(recording *liveRecording) {
	typist := recording.typistIntoFrontApp
	if typist == nil {
		return
	}
	typist.FinishWith(recording.finalTranscript())
	textChangedAfterTypingIt := typist.WaitUntilEverythingIsTyped()
	hideOverlay()
	a.saveRecordingForDiagnosis(recording)
	runtime.LogInfof(a.ctx, "run %d: typed %q into the front app", recording.number, recording.finalTranscript())
	if textChangedAfterTypingIt {
		runtime.LogInfof(a.ctx, "run %d: the model changed text that was already typed; the typed version was kept", recording.number)
	}
}

func (a *App) saveRecordingForDiagnosis(recording *liveRecording) {
	audio := recording.audio.Slice(0, recording.audio.Len())
	runtime.LogInfof(a.ctx, "run %d: loudness every 0.5s: %s", recording.number, loudnessEveryHalfSecond(audio))
	if err := writeMono16kWav(lastRecordingPath(), audio); err != nil {
		runtime.LogErrorf(a.ctx, "could not save %s: %v", lastRecordingPath(), err)
	}
}
