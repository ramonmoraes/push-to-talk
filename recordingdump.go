package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
)

const (
	lastRecordingFileName = "last-recording.wav"
	loudnessWindowSamples = sampleRate / 2
	wavBitsPerSample      = 16
	wavHeaderBytes        = 44
	wavFormatPCM          = 1
	wavMonoChannels       = 1
	largestInt16Sample    = math.MaxInt16
)

func lastRecordingPath() string { return filepath.Join(logDir(), lastRecordingFileName) }

func loudnessEveryHalfSecond(samples []float32) string {
	var windows []string
	for from := 0; from < len(samples); from += loudnessWindowSamples {
		part := samples[from:min(from+loudnessWindowSamples, len(samples))]
		var sumOfSquares float64
		for _, sample := range part {
			sumOfSquares += float64(sample * sample)
		}
		windows = append(windows, fmt.Sprintf("%.3f", math.Sqrt(sumOfSquares/float64(len(part)))))
	}
	return strings.Join(windows, " ")
}

func writeMono16kWav(path string, samples []float32) error {
	bytesPerSample := wavBitsPerSample / 8
	dataBytes := len(samples) * bytesPerSample
	buffer := make([]byte, wavHeaderBytes+dataBytes)
	copy(buffer[0:], "RIFF")
	binary.LittleEndian.PutUint32(buffer[4:], uint32(wavHeaderBytes-8+dataBytes))
	copy(buffer[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(buffer[16:], 16)
	binary.LittleEndian.PutUint16(buffer[20:], wavFormatPCM)
	binary.LittleEndian.PutUint16(buffer[22:], wavMonoChannels)
	binary.LittleEndian.PutUint32(buffer[24:], sampleRate)
	binary.LittleEndian.PutUint32(buffer[28:], uint32(sampleRate*bytesPerSample))
	binary.LittleEndian.PutUint16(buffer[32:], uint16(bytesPerSample))
	binary.LittleEndian.PutUint16(buffer[34:], wavBitsPerSample)
	copy(buffer[36:], "data")
	binary.LittleEndian.PutUint32(buffer[40:], uint32(dataBytes))
	for i, sample := range samples {
		clamped := max(-1, min(1, sample))
		binary.LittleEndian.PutUint16(buffer[wavHeaderBytes+i*bytesPerSample:], uint16(int16(clamped*largestInt16Sample)))
	}
	return os.WriteFile(path, buffer, 0o644)
}
