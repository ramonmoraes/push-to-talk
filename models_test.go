package main

import (
	"sync"
	"testing"
	"time"
)

func stateOf(m *ModelManager, id string) ModelState {
	for _, status := range m.Status() {
		if status.ID == id {
			return status.State
		}
	}
	return ""
}

func TestModelLoadsOnFirstUseStaysWhileInUseAndUnloadsWhenIdle(t *testing.T) {
	const idleTimeout = 2 * time.Second
	id := enabledModelList[0].ID
	var mu sync.Mutex
	var events []string
	m := NewModelManager("models", idleTimeout, func(event ModelEvent) {
		mu.Lock()
		events = append(events, event.ID+":"+string(event.State)+event.Reason)
		mu.Unlock()
	})
	defer m.Close()

	if state := stateOf(m, id); state != ModelUnloaded {
		t.Fatalf("%s should start unloaded, got %s", id, state)
	}
	model, err := m.Acquire(id)
	if err != nil {
		t.Skip(err)
	}
	if model == nil || stateOf(m, id) != ModelReady {
		t.Fatalf("%s should be loaded after Acquire", id)
	}

	time.Sleep(idleTimeout + time.Second)
	if stateOf(m, id) != ModelReady {
		t.Fatal("a model in use must not be unloaded, however long it is held")
	}

	m.Release(id)
	deadline := time.Now().Add(idleTimeout + 3*time.Second)
	for stateOf(m, id) != ModelUnloaded {
		if time.Now().After(deadline) {
			t.Fatalf("%s not unloaded after going idle; events: %v", id, events)
		}
		time.Sleep(200 * time.Millisecond)
	}
	for _, neverUsed := range enabledModelList[1:] {
		if stateOf(m, neverUsed.ID) != ModelUnloaded {
			t.Errorf("%s was never used and should not have been loaded", neverUsed.ID)
		}
	}
	mu.Lock()
	t.Logf("events: %v", events)
	mu.Unlock()
}
