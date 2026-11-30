package main

import (
	"sync"
	"testing"
	"time"
)

func stateOf(m *ModelManager, id string) string {
	for _, ev := range m.Status() {
		if ev.ID == id {
			return ev.State
		}
	}
	return ""
}

// Loads on first use, stays loaded while in use, and unloads once idle past the TTL.
func TestModelManagerLoadsOnDemandAndUnloadsWhenIdle(t *testing.T) {
	id := modelList[0].ID
	var mu sync.Mutex
	var events []string
	m := NewModelManager("models", 2*time.Second, func(ev ModelEvent) {
		mu.Lock()
		events = append(events, ev.ID+":"+ev.State+ev.Reason)
		mu.Unlock()
	})
	defer m.Close()

	if st := stateOf(m, id); st != "unloaded" {
		t.Fatalf("%s should start unloaded, got %s", id, st)
	}
	e, err := m.Acquire(id)
	if err != nil {
		t.Skip(err) // models not downloaded
	}
	if e == nil || stateOf(m, id) != "ready" {
		t.Fatalf("%s should be loaded after Acquire", id)
	}

	time.Sleep(3 * time.Second) // past the TTL, but still in use
	if stateOf(m, id) != "ready" {
		t.Fatal("a model in use must not be unloaded")
	}

	m.Release(id)
	deadline := time.Now().Add(5 * time.Second)
	for stateOf(m, id) != "unloaded" {
		if time.Now().After(deadline) {
			t.Fatalf("%s not unloaded after going idle; events: %v", id, events)
		}
		time.Sleep(200 * time.Millisecond)
	}
	for _, other := range modelList[1:] {
		if stateOf(m, other.ID) != "unloaded" {
			t.Errorf("%s was never used and should not have been loaded", other.ID)
		}
	}
	mu.Lock()
	t.Logf("events: %v", events)
	mu.Unlock()
}
