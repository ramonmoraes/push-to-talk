package main

import (
	"fmt"
	"sync"
	"time"
)

// ModelManager loads models on demand and unloads them once they have been idle
// for ttl. The app runs in the background all the time, so models should not hold
// ~1.8 GB each while unused, but reloading on every recording would add latency.
type ModelManager struct {
	dir     string
	ttl     time.Duration
	onEvent func(ModelEvent)

	slots  map[string]*slot
	loadMu sync.Mutex // one load at a time, so each model's load time and memory are measured on their own
	stop   chan struct{}
}

type slot struct {
	mu       sync.Mutex // held for the whole load, so Acquire waits for a load in progress
	engine   Model
	inUse    int // callers between Acquire and Release; never unloaded while > 0
	lastUsed time.Time
	lastLoad *LoadStats
	loadErr  string
}

func NewModelManager(dir string, ttl time.Duration, onEvent func(ModelEvent)) *ModelManager {
	m := &ModelManager{dir: dir, ttl: ttl, onEvent: onEvent, slots: map[string]*slot{}, stop: make(chan struct{})}
	for _, info := range modelList {
		m.slots[info.ID] = &slot{}
	}
	go m.janitor()
	return m
}

func (m *ModelManager) expiresAt(s *slot) int64 { return s.lastUsed.Add(m.ttl).UnixMilli() }

// Acquire returns the model, loading it first if needed (blocking until it is loaded).
// The model will not be unloaded until the matching Release.
func (m *ModelManager) Acquire(id string) (Model, error) {
	s, ok := m.slots[id]
	if !ok {
		return nil, fmt.Errorf("unknown model %q", id)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.engine == nil {
		if err := m.load(id, s); err != nil {
			return nil, err
		}
	}
	s.inUse++
	s.lastUsed = time.Now()
	return s.engine, nil
}

// Release marks the model as idle again and returns when it will be unloaded (unix ms).
func (m *ModelManager) Release(id string) int64 {
	s := m.slots[id]
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inUse--
	s.lastUsed = time.Now()
	return m.expiresAt(s)
}

// load runs with s.mu held.
func (m *ModelManager) load(id string, s *slot) error {
	m.onEvent(ModelEvent{ID: id, State: "loading"})
	m.loadMu.Lock()
	defer m.loadMu.Unlock()

	before := footprint()
	start := time.Now()
	e, err := loaders[id](m.dir)
	if err != nil {
		s.loadErr = err.Error()
		m.onEvent(ModelEvent{ID: id, State: "error", Error: err.Error()})
		return err
	}
	s.engine, s.loadErr, s.lastUsed = e, "", time.Now()
	s.lastLoad = &LoadStats{
		Ms:    time.Since(start).Milliseconds(),
		MemMB: float64(int64(footprint())-int64(before)) / mb,
	}
	m.onEvent(ModelEvent{ID: id, State: "ready", Load: s.lastLoad, ExpiresAt: m.expiresAt(s)})
	return nil
}

// Prewarm loads the given models one after another, in order, if they are not loaded yet.
// Called when recording starts, so loading overlaps with the user talking.
func (m *ModelManager) Prewarm(order []string) {
	for _, id := range order {
		if _, err := m.Acquire(id); err == nil {
			m.Release(id)
		}
	}
}

// Touch resets the idle timer of every loaded model.
func (m *ModelManager) Touch() {
	for id, s := range m.slots {
		s.mu.Lock()
		if s.engine != nil {
			s.lastUsed = time.Now()
			m.onEvent(ModelEvent{ID: id, State: "ready", ExpiresAt: m.expiresAt(s)}) // no Load: nothing was loaded
		}
		s.mu.Unlock()
	}
}

// UnloadAll frees every model that is not in use right now.
func (m *ModelManager) UnloadAll(reason string) {
	for id, s := range m.slots {
		s.mu.Lock()
		if s.engine != nil && s.inUse == 0 {
			m.unload(id, s, reason)
		}
		s.mu.Unlock()
	}
}

// unload runs with s.mu held.
func (m *ModelManager) unload(id string, s *slot, reason string) {
	s.engine.Close()
	s.engine = nil
	m.onEvent(ModelEvent{ID: id, State: "unloaded", Reason: reason})
}

func (m *ModelManager) janitor() {
	every := min(30*time.Second, max(time.Second, m.ttl/10))
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-m.stop:
			return
		case <-t.C:
		}
		for id, s := range m.slots {
			if !s.mu.TryLock() { // loading right now
				continue
			}
			if s.engine != nil && s.inUse == 0 && time.Since(s.lastUsed) >= m.ttl {
				m.unload(id, s, "idle")
			}
			s.mu.Unlock()
		}
	}
}

// Status reports each model's current state, for when the page (re)loads.
func (m *ModelManager) Status() []ModelEvent {
	out := make([]ModelEvent, 0, len(modelList))
	for _, info := range modelList {
		s := m.slots[info.ID]
		if !s.mu.TryLock() {
			out = append(out, ModelEvent{ID: info.ID, State: "loading"})
			continue
		}
		ev := ModelEvent{ID: info.ID, State: "unloaded", Load: s.lastLoad}
		switch {
		case s.engine != nil:
			ev.State, ev.ExpiresAt = "ready", m.expiresAt(s)
		case s.loadErr != "":
			ev.State, ev.Error = "error", s.loadErr
		}
		s.mu.Unlock()
		out = append(out, ev)
	}
	return out
}

func (m *ModelManager) Close() {
	close(m.stop)
	for _, s := range m.slots {
		s.mu.Lock()
		if s.engine != nil {
			s.engine.Close()
			s.engine = nil
		}
		s.mu.Unlock()
	}
}
