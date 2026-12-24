package voice

import (
	"encoding/binary"
	"math"
	"testing"
)

// TestFloat32SamplesToWAV pins the browser capture's conversion path: the
// AudioWorklet hands 32-bit float samples at the audio context's rate —
// 48 kHz stereo here — and what leaves must be a transport-format WAV of
// the same audio: the same duration, in the validated format.
func TestFloat32SamplesToWAV(t *testing.T) {
	const rate, channels = 48000, 2
	frames := rate / 4 // a quarter second per channel
	samples := make([]float32, frames*channels)
	for i := 0; i < frames; i++ {
		v := float32(0.4 * math.Sin(2*math.Pi*440*float64(i)/rate))
		samples[i*channels] = v
		samples[i*channels+1] = v
	}

	wav, err := wavMono16kFloat32(samples, rate, channels)
	if err != nil {
		t.Fatalf("wavMono16kFloat32: %v", err)
	}
	if err := ValidateWAV(wav); err != nil {
		t.Fatalf("ValidateWAV on the converted recording: %v", err)
	}

	dataSize := int(binary.LittleEndian.Uint32(wav[40:44]))
	gotFrames := dataSize / (BitsPerSample / 8)
	wantFrames := frames * SampleRate / rate
	if diff := gotFrames - wantFrames; diff < -2 || diff > 2 {
		t.Errorf("converted %d frames, want about %d (duration %.3fs, want %.3fs)",
			gotFrames, wantFrames,
			float64(gotFrames)/SampleRate, float64(wantFrames)/SampleRate)
	}
}
