package main

import (
	"encoding/binary"
	"errors"
	"math"
	"sync"
	"sync/atomic"

	"github.com/gen2brain/malgo"
)

// Recorder captures the default microphone as 16 kHz mono float32.
// miniaudio resamples from whatever the hardware runs at.
//
// The data callback runs on a Core Audio thread. It must only copy samples:
// calling into Wails/Cocoa from there leaves autoreleased Objective-C objects
// on that thread, which crash the app when Core Audio tears the thread down.
type Recorder struct {
	mu      sync.Mutex
	ctx     *malgo.AllocatedContext
	device  *malgo.Device
	samples []float32
	level   atomic.Uint32 // float32 bits of the latest chunk's RMS
}

func NewRecorder() (*Recorder, error) {
	ctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, err
	}
	return &Recorder{ctx: ctx}, nil
}

// Level returns the RMS of the most recent audio chunk (0 when idle).
func (r *Recorder) Level() float32 { return math.Float32frombits(r.level.Load()) }

func (r *Recorder) Start() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.device != nil {
		return errors.New("already recording")
	}
	r.samples = r.samples[:0]

	cfg := malgo.DefaultDeviceConfig(malgo.Capture)
	cfg.Capture.Format = malgo.FormatF32
	cfg.Capture.Channels = 1
	cfg.SampleRate = sampleRate

	onData := func(_, in []byte, frames uint32) {
		chunk := make([]float32, frames)
		var sumSq float64
		for i := range chunk {
			v := math.Float32frombits(binary.LittleEndian.Uint32(in[i*4:]))
			chunk[i] = v
			sumSq += float64(v * v)
		}
		r.mu.Lock()
		r.samples = append(r.samples, chunk...)
		r.mu.Unlock()
		if frames > 0 {
			r.level.Store(math.Float32bits(float32(math.Sqrt(sumSq / float64(frames)))))
		}
	}

	dev, err := malgo.InitDevice(r.ctx.Context, cfg, malgo.DeviceCallbacks{Data: onData})
	if err != nil {
		return err
	}
	if err := dev.Start(); err != nil {
		dev.Uninit()
		return err
	}
	r.device = dev
	return nil
}

// SamplesSince returns a copy of the samples captured after index from.
func (r *Recorder) SamplesSince(from int) []float32 {
	r.mu.Lock()
	defer r.mu.Unlock()
	if from >= len(r.samples) {
		return nil
	}
	out := make([]float32, len(r.samples)-from)
	copy(out, r.samples[from:])
	return out
}

// Stop ends the capture and returns everything recorded since Start.
func (r *Recorder) Stop() []float32 {
	r.mu.Lock()
	dev := r.device
	r.device = nil
	r.mu.Unlock()
	if dev == nil {
		return nil
	}
	// Uninit outside the lock: it waits for the audio callback, which takes the lock.
	dev.Uninit()
	r.level.Store(0)

	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]float32, len(r.samples))
	copy(out, r.samples)
	return out
}

func (r *Recorder) Close() {
	r.Stop()
	_ = r.ctx.Uninit()
	r.ctx.Free()
}
