//go:build selftest

package main

import (
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	selfTestRounds           = 3
	selfTestRecordingLength  = 4 * time.Second
	longestTTLWorthWaitingOn = 2 * time.Minute
)

func init() {
	selfTestHook = recordFewClipsWithAllModelsThenWaitForIdleUnload
}

func recordFewClipsWithAllModelsThenWaitForIdleUnload(a *App) {
	for round := 0; round < selfTestRounds; round++ {
		started, err := a.StartRecording(RunOptions{ModelIDs: []string{"nemotron", "parakeet", "whisper"}, Language: LangAutoEnglishOrPortuguese})
		if err != nil {
			runtime.LogErrorf(a.ctx, "selftest start %d: %v", round, err)
			return
		}
		time.Sleep(selfTestRecordingLength)
		stopped := a.StopRecording()
		runtime.LogInfof(a.ctx, "selftest round %d: run=%d models=%v audio=%.2fs", round, started.Run, started.ModelIDs, stopped.AudioSeconds)
		for a.recordingsFinishing.Load() > 0 {
			time.Sleep(100 * time.Millisecond)
		}
	}
	if a.idleTimeBeforeUnload <= longestTTLWorthWaitingOn {
		runtime.LogInfof(a.ctx, "selftest waiting %s for idle unload", a.idleTimeBeforeUnload)
		time.Sleep(a.idleTimeBeforeUnload + 5*time.Second)
	}
	runtime.LogInfo(a.ctx, "selftest finished")
}
