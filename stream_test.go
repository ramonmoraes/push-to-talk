package main

import (
	"strings"
	"sync"
	"testing"
	"time"
)

const microphoneChunk = 50 * time.Millisecond

func TestEveryEnabledModelShowsTextWhileSpeakingAndFinalTextAfterStop(t *testing.T) {
	if testing.Short() {
		t.Skip("plays audio in real time")
	}
	if err := requireFiles(sileroModelForTests); err != nil {
		t.Skip(err)
	}
	portugueseThenPauseThenEnglish := concat(
		spokenBrazilianPortuguese(t),
		silence(1200*time.Millisecond),
		resampledTo16kMono(t, parakeetSampleWavs+"en.wav"),
	)
	models := NewModelManager("models", time.Minute, func(ModelEvent) {})
	defer models.Close()

	var mu sync.Mutex
	finals := map[string]LiveEvent{}
	liveUpdates := map[string]int{}
	recording := newTestRecording(func(event LiveEvent) {
		mu.Lock()
		defer mu.Unlock()
		switch event.State {
		case LiveFinal:
			finals[event.ID] = event
		case LiveListening:
			liveUpdates[event.ID]++
			if event.CommittedText != "" || event.ProvisionalText != "" {
				t.Logf("%-8s %s ‖ %s", event.ID, event.CommittedText, event.ProvisionalText)
			}
		case LiveFailed:
			t.Errorf("%s: %s", event.ID, event.Error)
		}
	})

	var workers sync.WaitGroup
	for _, info := range enabledModelList {
		workers.Add(1)
		go func() {
			defer workers.Done()
			waitStart := time.Now()
			model, err := models.Acquire(info.ID)
			if err != nil {
				t.Error(err)
				return
			}
			defer models.Release(info.ID)
			stats := &LiveStats{LoadWaitMs: time.Since(waitStart).Milliseconds(), HadToLoadModel: true}
			switch engine := model.(type) {
			case *StreamingEngine:
				streamAppendOnly(recording, engine, stats)
			case *WholeClipEngine:
				streamSentenceBySentence(recording, engine, stats, provisionalTextInterval[info.ID], sileroModelForTests)
			}
		}()
	}

	samplesPerChunk := int(microphoneChunk.Seconds() * sampleRate)
	for from := 0; from < len(portugueseThenPauseThenEnglish); from += samplesPerChunk {
		recording.audio.Append(portugueseThenPauseThenEnglish[from:min(from+samplesPerChunk, len(portugueseThenPauseThenEnglish))])
		time.Sleep(microphoneChunk)
	}
	recording.stopForTest()
	workers.Wait()

	for _, info := range enabledModelList {
		final, sent := finals[info.ID]
		if !sent {
			t.Errorf("%s sent no final text", info.ID)
			continue
		}
		s := final.Stats
		t.Logf("%-8s first text %5dms (load wait %4dms) · final %4dms after stop · compute %5dms = %3.0f%% of real time · %2d model calls · %2d updates\n         %q",
			info.ID, s.FirstTextMs, s.LoadWaitMs, s.FinalAfterStopMs, s.ComputeMs, 100*s.ComputeShareOfRealTime, s.ModelCalls, s.TextUpdates, final.CommittedText)
		text := strings.ToLower(final.CommittedText)
		if !strings.Contains(text, "tudo bem") || !strings.Contains(text, "country") {
			t.Errorf("%s final text is missing a sentence: %q", info.ID, final.CommittedText)
		}
		if liveUpdates[info.ID] < 2 {
			t.Errorf("%s only updated %d times while speaking", info.ID, liveUpdates[info.ID])
		}
	}
}
