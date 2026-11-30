package main

import (
	"fmt"
	"sync"
	"time"
)

type ModelState string

const (
	ModelUnloaded ModelState = "unloaded"
	ModelLoading  ModelState = "loading"
	ModelReady    ModelState = "ready"
	ModelFailed   ModelState = "error"
)

const (
	UnloadedBecauseIdle = "idle"
	UnloadedOnRequest   = "manual"
)

type ModelManager struct {
	modelsDir         string
	idleTimeout       time.Duration
	publish           func(ModelEvent)
	slots             map[string]*modelSlot
	loadOneAtATimeMu  sync.Mutex
	stopIdleUnloading chan struct{}
}

type modelSlot struct {
	mu            sync.Mutex
	model         LoadedModel
	activeUsers   int
	lastUsedAt    time.Time
	lastLoadStats *LoadStats
	loadError     string
}

func NewModelManager(modelsDir string, idleTimeout time.Duration, publish func(ModelEvent)) *ModelManager {
	m := &ModelManager{
		modelsDir:         modelsDir,
		idleTimeout:       idleTimeout,
		publish:           publish,
		slots:             map[string]*modelSlot{},
		stopIdleUnloading: make(chan struct{}),
	}
	for _, info := range enabledModelList {
		m.slots[info.ID] = &modelSlot{}
	}
	go m.unloadIdleModelsUntilClosed()
	return m
}

func (m *ModelManager) unloadsAtUnixMs(s *modelSlot) int64 {
	return s.lastUsedAt.Add(m.idleTimeout).UnixMilli()
}

func (m *ModelManager) Acquire(id string) (LoadedModel, error) {
	s, known := m.slots[id]
	if !known {
		return nil, fmt.Errorf("unknown model %q", id)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.model == nil {
		if err := m.loadLocked(id, s); err != nil {
			return nil, err
		}
	}
	s.activeUsers++
	s.lastUsedAt = time.Now()
	return s.model, nil
}

func (m *ModelManager) Release(id string) (unloadsAtUnixMs int64) {
	s := m.slots[id]
	s.mu.Lock()
	defer s.mu.Unlock()
	s.activeUsers--
	s.lastUsedAt = time.Now()
	return m.unloadsAtUnixMs(s)
}

func (m *ModelManager) loadLocked(id string, s *modelSlot) error {
	m.publish(ModelEvent{ID: id, State: ModelLoading})
	m.loadOneAtATimeMu.Lock()
	defer m.loadOneAtATimeMu.Unlock()

	footprintBefore := memoryFootprint()
	start := time.Now()
	model, err := loaders[id](m.modelsDir)
	if err != nil {
		s.loadError = err.Error()
		m.publish(ModelEvent{ID: id, State: ModelFailed, Error: err.Error()})
		return err
	}
	s.model, s.loadError, s.lastUsedAt = model, "", time.Now()
	s.lastLoadStats = &LoadStats{
		DurationMs:        time.Since(start).Milliseconds(),
		FootprintGrowthMB: float64(int64(memoryFootprint())-int64(footprintBefore)) / bytesPerMB,
	}
	m.publish(ModelEvent{ID: id, State: ModelReady, Load: s.lastLoadStats, UnloadsAtUnixMs: m.unloadsAtUnixMs(s)})
	return nil
}

func (m *ModelManager) ResetIdleTimers() {
	for id, s := range m.slots {
		s.mu.Lock()
		if s.model != nil {
			s.lastUsedAt = time.Now()
			m.publish(ModelEvent{ID: id, State: ModelReady, UnloadsAtUnixMs: m.unloadsAtUnixMs(s)})
		}
		s.mu.Unlock()
	}
}

func (m *ModelManager) UnloadAllNotInUse(reason string) {
	for id, s := range m.slots {
		s.mu.Lock()
		if s.model != nil && s.activeUsers == 0 {
			m.unloadLocked(id, s, reason)
		}
		s.mu.Unlock()
	}
}

func (m *ModelManager) unloadLocked(id string, s *modelSlot, reason string) {
	s.model.Close()
	s.model = nil
	m.publish(ModelEvent{ID: id, State: ModelUnloaded, Reason: reason})
}

func (m *ModelManager) unloadIdleModelsUntilClosed() {
	checkEvery := min(30*time.Second, max(time.Second, m.idleTimeout/10))
	ticker := time.NewTicker(checkEvery)
	defer ticker.Stop()
	for {
		select {
		case <-m.stopIdleUnloading:
			return
		case <-ticker.C:
		}
		for id, s := range m.slots {
			loadingRightNow := !s.mu.TryLock()
			if loadingRightNow {
				continue
			}
			idleTooLong := s.model != nil && s.activeUsers == 0 && time.Since(s.lastUsedAt) >= m.idleTimeout
			if idleTooLong {
				m.unloadLocked(id, s, UnloadedBecauseIdle)
			}
			s.mu.Unlock()
		}
	}
}

func (m *ModelManager) Status() []ModelEvent {
	statuses := make([]ModelEvent, 0, len(enabledModelList))
	for _, info := range enabledModelList {
		s := m.slots[info.ID]
		loadingRightNow := !s.mu.TryLock()
		if loadingRightNow {
			statuses = append(statuses, ModelEvent{ID: info.ID, State: ModelLoading})
			continue
		}
		status := ModelEvent{ID: info.ID, State: ModelUnloaded, Load: s.lastLoadStats}
		switch {
		case s.model != nil:
			status.State, status.UnloadsAtUnixMs = ModelReady, m.unloadsAtUnixMs(s)
		case s.loadError != "":
			status.State, status.Error = ModelFailed, s.loadError
		}
		s.mu.Unlock()
		statuses = append(statuses, status)
	}
	return statuses
}

func (m *ModelManager) Close() {
	close(m.stopIdleUnloading)
	for _, s := range m.slots {
		s.mu.Lock()
		if s.model != nil {
			s.model.Close()
			s.model = nil
		}
		s.mu.Unlock()
	}
}
