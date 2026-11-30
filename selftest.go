//go:build selftest

package main

import (
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Built with `wails build -tags selftest`: records three 4-second clips through the
// same code path as the mic button with all models live, and logs each model's final
// text and timings, so the app can be checked without clicking. Models start unloaded,
// so round 0 also covers loading while recording. Run with a short PTT_MODEL_TTL
// (e.g. 20s) to also see the models unload when idle.
func init() {
	selfTest = func(a *App) {
		for i := 0; i < 3; i++ {
			res, err := a.StartRecording(RunOptions{Models: []string{"nemotron", "parakeet", "whisper"}, Language: LangAutoEnPt})
			if err != nil {
				runtime.LogErrorf(a.ctx, "selftest start %d: %v", i, err)
				return
			}
			time.Sleep(4 * time.Second)
			stop := a.StopRecording()
			runtime.LogInfof(a.ctx, "selftest round %d: run=%d models=%v audio=%.2fs", i, res.Run, res.Models, stop.AudioSeconds)
			for a.active.Load() > 0 {
				time.Sleep(100 * time.Millisecond)
			}
		}
		if a.ttl <= 2*time.Minute {
			runtime.LogInfof(a.ctx, "selftest waiting %s for idle unload", a.ttl)
			time.Sleep(a.ttl + 5*time.Second)
		}
		runtime.LogInfo(a.ctx, "selftest finished")
	}
}
