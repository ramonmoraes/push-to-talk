package main

import (
	"encoding/binary"
	"errors"
	"math"
	"sync"
	"sync/atomic"

	"github.com/gen2brain/malgo"
)

const bytesPerFloat32 = 4

type Recorder struct {
	mu                   sync.Mutex
	audioContext         *malgo.AllocatedContext
	device               *malgo.Device
	samples              []float32
	latestChunkLevelBits atomic.Uint32
}

func NewRecorder() (*Recorder, error) {
	audioContext, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, err
	}
	return &Recorder{audioContext: audioContext}, nil
}

func (r *Recorder) Level() float32 { return math.Float32frombits(r.latestChunkLevelBits.Load()) }

func (r *Recorder) Start() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.device != nil {
		return errors.New("already recording")
	}
	r.samples = r.samples[:0]

	config := malgo.DefaultDeviceConfig(malgo.Capture)
	config.Capture.Format = malgo.FormatF32
	config.Capture.Channels = 1
	config.SampleRate = sampleRate

	device, err := malgo.InitDevice(r.audioContext.Context, config, malgo.DeviceCallbacks{Data: r.onCoreAudioThreadOnlyCopySamples})
	if err != nil {
		return err
	}
	if err := device.Start(); err != nil {
		device.Uninit()
		return err
	}
	r.device = device
	return nil
}

func (r *Recorder) onCoreAudioThreadOnlyCopySamples(_, input []byte, frameCount uint32) {
	chunk := make([]float32, frameCount)
	var sumOfSquares float64
	for i := range chunk {
		sample := math.Float32frombits(binary.LittleEndian.Uint32(input[i*bytesPerFloat32:]))
		chunk[i] = sample
		sumOfSquares += float64(sample * sample)
	}
	r.mu.Lock()
	r.samples = append(r.samples, chunk...)
	r.mu.Unlock()
	if frameCount > 0 {
		rootMeanSquare := float32(math.Sqrt(sumOfSquares / float64(frameCount)))
		r.latestChunkLevelBits.Store(math.Float32bits(rootMeanSquare))
	}
}

func (r *Recorder) SamplesSince(from int) []float32 {
	r.mu.Lock()
	defer r.mu.Unlock()
	if from >= len(r.samples) {
		return nil
	}
	return append([]float32(nil), r.samples[from:]...)
}

func (r *Recorder) Stop() (everythingRecorded []float32) {
	device := r.detachDevice()
	if device == nil {
		return nil
	}
	waitForInFlightCallbacksThenRelease(device)
	r.latestChunkLevelBits.Store(0)

	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]float32(nil), r.samples...)
}

func (r *Recorder) detachDevice() *malgo.Device {
	r.mu.Lock()
	defer r.mu.Unlock()
	device := r.device
	r.device = nil
	return device
}

func waitForInFlightCallbacksThenRelease(device *malgo.Device) { device.Uninit() }

func (r *Recorder) Close() {
	r.Stop()
	_ = r.audioContext.Uninit()
	r.audioContext.Free()
}
