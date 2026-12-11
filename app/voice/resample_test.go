package voice

import (
	"encoding/binary"
	"math"
	"testing"
)

// toneWAV builds a capture-shaped PCM buffer: a sine at freqHz, interleaved
// across channels, at the given rate and depth. It is the input the device
// hands us, so the tests exercise the conversion from a realistic mix format.
func tonePCM(freqHz float64, seconds float64, rate, bits, channels int) []byte {
	frames := int(float64(rate) * seconds)
	bytesPerSample := bits / 8
	out := make([]byte, frames*bytesPerSample*channels)
	for i := 0; i < frames; i++ {
		v := math.Sin(2 * math.Pi * freqHz * float64(i) / float64(rate))
		for c := 0; c < channels; c++ {
			off := (i*channels + c) * bytesPerSample
			switch bits {
			case 16:
				binary.LittleEndian.PutUint16(out[off:], uint16(int16(v*32767)))
			case 32:
				binary.LittleEndian.PutUint32(out[off:], uint32(int32(v*2147483647)))
			}
		}
	}
	return out
}

// decode16 reads the mono PCM16 payload of a transport-format WAV back to
// floats, so a test can measure what the conversion actually produced.
func decode16(wav []byte) []float32 {
	pcm := wav[wavHeaderSize:]
	out := make([]float32, len(pcm)/2)
	for i := range out {
		out[i] = float32(int16(binary.LittleEndian.Uint16(pcm[i*2:]))) / 32768
	}
	return out
}

// goertzel measures the magnitude of one frequency in a signal — enough to ask
// "did this tone survive, and did that one get filtered out" without pulling in
// an FFT.
func goertzel(samples []float32, freqHz float64, rate int) float64 {
	w := 2 * math.Pi * freqHz / float64(rate)
	cosW, sinW := math.Cos(w), math.Sin(w)
	var s0, s1, s2 float64
	for _, v := range samples {
		s0 = float64(v) + 2*cosW*s1 - s2
		s2, s1 = s1, s0
	}
	real := s1 - s2*cosW
	imag := s2 * sinW
	return 2 * math.Hypot(real, imag) / float64(len(samples))
}

// TestWavMono16k_ProducesTransportFormat is the contract the whole pipeline
// leans on: whatever the device mix format was, what leaves the recorder
// validates.
func TestWavMono16k_ProducesTransportFormat(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		rate, bits, channels int
	}{
		{"48k stereo 32-bit (the usual WASAPI mix format)", 48000, 32, 2},
		{"44.1k stereo 16-bit (non-integer ratio)", 44100, 16, 2},
		{"16k mono 16-bit (already conforming)", 16000, 16, 1},
		{"96k mono 32-bit", 96000, 32, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pcm := tonePCM(440, 0.25, tc.rate, tc.bits, tc.channels)
			wav, err := wavMono16k(pcm, tc.rate, tc.bits, tc.channels)
			if err != nil {
				t.Fatalf("wavMono16k: %v", err)
			}
			if err := ValidateWAV(wav); err != nil {
				t.Fatalf("converted recording does not validate: %v", err)
			}
			// 0.25s of 16 kHz mono PCM16 is 4000 samples; allow the resampler's
			// edge rounding.
			if got := len(decode16(wav)); got < 3900 || got > 4100 {
				t.Errorf("got %d samples, want ~4000 (0.25s at %d Hz)", got, SampleRate)
			}
		})
	}
}

// TestResample_PreservesSpeechBandTone pins that the conversion carries audio
// through rather than merely producing a well-formed container: a 1 kHz tone
// is squarely in the speech band and must survive 48k -> 16k intact.
func TestResample_PreservesSpeechBandTone(t *testing.T) {
	pcm := tonePCM(1000, 0.5, 48000, 32, 2)
	wav, err := wavMono16k(pcm, 48000, 32, 2)
	if err != nil {
		t.Fatalf("wavMono16k: %v", err)
	}
	got := decode16(wav)

	// A full-scale sine has magnitude ~1.0; the anti-alias filter should not
	// meaningfully attenuate 1 kHz, which sits far below the 8 kHz cutoff.
	if mag := goertzel(got, 1000, SampleRate); mag < 0.9 {
		t.Errorf("1 kHz magnitude after resampling = %.3f, want >= 0.9 (tone was attenuated)", mag)
	}
}

// TestResample_RejectsAliasing is the reason this resampler is not a
// drop-every-third-sample loop. A 15 kHz tone cannot exist at a 16 kHz sample
// rate; naive decimation folds it down to 1 kHz, where an ASR model hears it as
// speech. The anti-alias filter has to remove it instead.
func TestResample_RejectsAliasing(t *testing.T) {
	pcm := tonePCM(15000, 0.5, 48000, 32, 1)
	wav, err := wavMono16k(pcm, 48000, 32, 1)
	if err != nil {
		t.Fatalf("wavMono16k: %v", err)
	}
	got := decode16(wav)

	// 48000 - 15000 = 33000; folded into a 16 kHz rate that lands at 1 kHz.
	if mag := goertzel(got, 1000, SampleRate); mag > 0.05 {
		t.Errorf("aliased image at 1 kHz = %.3f, want <= 0.05 — the 15 kHz tone folded into the speech band", mag)
	}
}

// TestMonoSamples_AveragesChannels pins the downmix: opposite-phase channels
// cancel, which no per-channel-drop implementation would do.
func TestMonoSamples_AveragesChannels(t *testing.T) {
	// Two frames, stereo 16-bit: each frame is +full-scale on the left and
	// -full-scale on the right.
	pcm := make([]byte, 8)
	left, right := int16(16000), int16(-16000)
	for i := 0; i < 2; i++ {
		binary.LittleEndian.PutUint16(pcm[i*4:], uint16(left))
		binary.LittleEndian.PutUint16(pcm[i*4+2:], uint16(right))
	}
	got, err := monoSamples(pcm, 16, 2)
	if err != nil {
		t.Fatalf("monoSamples: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d frames, want 2", len(got))
	}
	for i, v := range got {
		if math.Abs(float64(v)) > 1e-6 {
			t.Errorf("frame %d = %v, want ~0 (opposite-phase channels must cancel)", i, v)
		}
	}
}

func TestMonoSamples_RejectsUnsupportedDepth(t *testing.T) {
	if _, err := monoSamples(make([]byte, 16), 12, 1); err == nil {
		t.Fatal("monoSamples accepted a 12-bit depth; want an error naming the depth")
	}
}

// TestValidateWAV_AcceptsTransportFormat and its rejection siblings pin the
// gate the upload boundary depends on.
func TestValidateWAV_AcceptsTransportFormat(t *testing.T) {
	wav := wavFile(SampleRate, BitsPerSample, Channels, make([]byte, 320))
	if err := ValidateWAV(wav); err != nil {
		t.Fatalf("ValidateWAV rejected the transport format: %v", err)
	}
}

func TestValidateWAV_RejectsNonConforming(t *testing.T) {
	for _, tc := range []struct {
		name string
		wav  []byte
	}{
		{"48 kHz", wavFile(48000, BitsPerSample, Channels, make([]byte, 320))},
		{"stereo", wavFile(SampleRate, BitsPerSample, 2, make([]byte, 320))},
		{"32-bit", wavFile(SampleRate, 32, Channels, make([]byte, 320))},
		{"empty recording", wavFile(SampleRate, BitsPerSample, Channels, nil)},
		{"too short to hold a RIFF header", make([]byte, 8)},
		{"not RIFF", append([]byte("XXXXsomethingelse"), make([]byte, 40)...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateWAV(tc.wav); err == nil {
				t.Fatal("ValidateWAV accepted a non-conforming recording")
			}
		})
	}
}

// TestValidateWAV_RejectsMisdeclaredDataSize guards the case that would
// otherwise reach the model as truncated audio: a header promising more bytes
// than the file carries.
func TestValidateWAV_RejectsMisdeclaredDataSize(t *testing.T) {
	wav := wavFile(SampleRate, BitsPerSample, Channels, make([]byte, 320))
	binary.LittleEndian.PutUint32(wav[40:44], 9999)
	if err := ValidateWAV(wav); err == nil {
		t.Fatal("ValidateWAV accepted a WAV whose data chunk size does not match the file")
	}
}

// wavExtendedFmt writes the same audio with an 18-byte `fmt ` chunk — the
// optional cbSize field many encoders emit, which pushes the audio to offset
// 46 instead of the canonical 44.
func wavExtendedFmt(rate, bits, channels int, pcm []byte) []byte {
	blockAlign := channels * bits / 8
	out := make([]byte, 0, 46+len(pcm))
	u16 := func(v uint16) []byte { b := make([]byte, 2); binary.LittleEndian.PutUint16(b, v); return b }
	u32 := func(v uint32) []byte { b := make([]byte, 4); binary.LittleEndian.PutUint32(b, v); return b }
	out = append(out, "RIFF"...)
	out = append(out, u32(uint32(38+len(pcm)))...)
	out = append(out, "WAVE"...)
	out = append(out, "fmt "...)
	out = append(out, u32(18)...)
	out = append(out, u16(1)...)
	out = append(out, u16(uint16(channels))...)
	out = append(out, u32(uint32(rate))...)
	out = append(out, u32(uint32(rate*blockAlign))...)
	out = append(out, u16(uint16(blockAlign))...)
	out = append(out, u16(uint16(bits))...)
	out = append(out, u16(0)...) // cbSize
	out = append(out, "data"...)
	out = append(out, u32(uint32(len(pcm)))...)
	return append(out, pcm...)
}

// TestValidateWAV_AcceptsExtendedFmtChunk is a regression test for a real
// rejection: a genuine 16 kHz mono recording was refused for "no data chunk"
// because this validator indexed offset 36 instead of walking the chunk list.
// Being strict about the FORMAT must not mean being strict about container
// variants the RIFF spec allows.
func TestValidateWAV_AcceptsExtendedFmtChunk(t *testing.T) {
	if err := ValidateWAV(wavExtendedFmt(SampleRate, BitsPerSample, Channels, make([]byte, 320))); err != nil {
		t.Fatalf("ValidateWAV rejected an 18-byte fmt chunk: %v", err)
	}
}
