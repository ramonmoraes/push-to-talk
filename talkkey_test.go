package main

import (
	"reflect"
	"sync"
	"testing"
	"time"
)

const thresholdShortEnoughForTests = 40 * time.Millisecond

type recordedGestures struct {
	mu    sync.Mutex
	names []string
}

func (r *recordedGestures) add(name string) func() {
	return func() {
		r.mu.Lock()
		r.names = append(r.names, name)
		r.mu.Unlock()
	}
}

func (r *recordedGestures) seen() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.names...)
}

func runGestures(t *testing.T, script func(edges chan<- talkKeyEdge)) []string {
	t.Helper()
	recorded := &recordedGestures{}
	edges := make(chan talkKeyEdge)
	done := make(chan struct{})
	go func() {
		turnTalkKeyEdgesIntoGestures(edges, thresholdShortEnoughForTests, talkKeyGestures{
			pressed:     recorded.add("pressed"),
			tapped:      recorded.add("tapped"),
			holdStarted: recorded.add("holdStarted"),
			holdEnded:   recorded.add("holdEnded"),
		})
		close(done)
	}()
	script(edges)
	close(edges)
	<-done
	return recorded.seen()
}

func TestQuickTapTogglesCapsInsteadOfRecording(t *testing.T) {
	got := runGestures(t, func(edges chan<- talkKeyEdge) {
		edges <- talkKeyWentDown
		edges <- talkKeyWentUp
	})
	want := []string{"pressed", "tapped"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestHoldingPastThresholdRecordsUntilRelease(t *testing.T) {
	got := runGestures(t, func(edges chan<- talkKeyEdge) {
		edges <- talkKeyWentDown
		time.Sleep(3 * thresholdShortEnoughForTests)
		edges <- talkKeyWentUp
	})
	want := []string{"pressed", "holdStarted", "holdEnded"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestRepeatedKeyDownWhileHeldDoesNotRestartTheGesture(t *testing.T) {
	got := runGestures(t, func(edges chan<- talkKeyEdge) {
		edges <- talkKeyWentDown
		edges <- talkKeyWentDown
		time.Sleep(3 * thresholdShortEnoughForTests)
		edges <- talkKeyWentDown
		edges <- talkKeyWentUp
		edges <- talkKeyWentUp
	})
	want := []string{"pressed", "holdStarted", "holdEnded"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestShuttingDownWhileHeldStillEndsTheRecording(t *testing.T) {
	got := runGestures(t, func(edges chan<- talkKeyEdge) {
		edges <- talkKeyWentDown
		time.Sleep(3 * thresholdShortEnoughForTests)
	})
	want := []string{"pressed", "holdStarted", "holdEnded"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestHoldingTheWebhookModifierForAShortcutNeverRecords(t *testing.T) {
	got := runGestures(t, func(edges chan<- talkKeyEdge) {
		edges <- talkKeyWentDown
		edges <- talkKeyUsedInAShortcut
		time.Sleep(3 * thresholdShortEnoughForTests)
		edges <- talkKeyWentUp
	})
	want := []string{"pressed", "tapped"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestAShortcutAfterRecordingStartedDoesNotCutTheRecordingShort(t *testing.T) {
	got := runGestures(t, func(edges chan<- talkKeyEdge) {
		edges <- talkKeyWentDown
		time.Sleep(3 * thresholdShortEnoughForTests)
		edges <- talkKeyUsedInAShortcut
		edges <- talkKeyWentUp
	})
	want := []string{"pressed", "holdStarted", "holdEnded"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
