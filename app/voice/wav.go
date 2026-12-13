package voice

import (
	"encoding/binary"
	"fmt"
	"math"
)

// The one audio format this pipeline transports. The ears plugin's ASR model
// (Parakeet TDT) is trained at 16 kHz mono, so audio has to arrive that way;
// converting HERE rather than server-side is what makes it a checkable
// precondition instead of a silent reinterpretation, and it shrinks what a
// long recording uploads by 6-12x against the device mix format (48 kHz
// stereo, often 32-bit).
const (
	SampleRate    = 16000
	Channels      = 1
	BitsPerSample = 16
)

// wavHeaderSize is the fixed 44-byte canonical RIFF/WAVE header this package
// writes and validates: RIFF + a 16-byte PCM "fmt " chunk + "data".
const wavHeaderSize = 44

// wavFile assembles a complete RIFF/WAVE file around raw PCM sample bytes:
// the standard 44-byte integer-PCM header (RIFF + "fmt " + "data" chunks)
// followed by the samples verbatim.
func wavFile(sampleRate, bitsPerSample, channels int, pcm []byte) []byte {
	blockAlign := channels * bitsPerSample / 8
	byteRate := sampleRate * blockAlign

	out := make([]byte, 0, wavHeaderSize+len(pcm))
	u16 := func(v uint16) []byte {
		b := make([]byte, 2)
		binary.LittleEndian.PutUint16(b, v)
		return b
	}
	u32 := func(v uint32) []byte {
		b := make([]byte, 4)
		binary.LittleEndian.PutUint32(b, v)
		return b
	}

	out = append(out, "RIFF"...)
	out = append(out, u32(uint32(36+len(pcm)))...) // rest of file after this field
	out = append(out, "WAVE"...)

	out = append(out, "fmt "...)
	out = append(out, u32(16)...) // PCM fmt chunk size
	out = append(out, u16(1)...)  // audio format: integer PCM
	out = append(out, u16(uint16(channels))...)
	out = append(out, u32(uint32(sampleRate))...)
	out = append(out, u32(uint32(byteRate))...)
	out = append(out, u16(uint16(blockAlign))...)
	out = append(out, u16(uint16(bitsPerSample))...)

	out = append(out, "data"...)
	out = append(out, u32(uint32(len(pcm)))...)
	out = append(out, pcm...)
	return out
}

// wavMono16k converts one capture's raw interleaved PCM — whatever rate,
// depth, and channel count the device mix format handed us — into the
// transport format and wraps it in a WAV container.
func wavMono16k(pcm []byte, sampleRate, bitsPerSample, channels int) ([]byte, error) {
	mono, err := monoSamples(pcm, bitsPerSample, channels)
	if err != nil {
		return nil, err
	}
	if sampleRate <= 0 {
		return nil, fmt.Errorf("voice: device reported sample rate %d", sampleRate)
	}
	return wavFile(SampleRate, BitsPerSample, Channels, encodePCM16(resample(mono, sampleRate, SampleRate))), nil
}

// wavMono16kFloat32 is wavMono16k's float-input sibling: the browser
// capture's AudioWorklet hands 32-bit float samples at the audio context's
// rate (typically 48 kHz) instead of encoded bytes, so the same downmix,
// resample, and PCM16 encode run from floats that are already in [-1, 1].
func wavMono16kFloat32(samples []float32, sampleRate, channels int) ([]byte, error) {
	mono, err := floatMonoSamples(samples, channels)
	if err != nil {
		return nil, err
	}
	if sampleRate <= 0 {
		return nil, fmt.Errorf("voice: device reported sample rate %d", sampleRate)
	}
	return wavFile(SampleRate, BitsPerSample, Channels, encodePCM16(resample(mono, sampleRate, SampleRate))), nil
}

// floatMonoSamples averages interleaved 32-bit float channels down to mono,
// the float-input sibling of monoSamples.
func floatMonoSamples(samples []float32, channels int) ([]float32, error) {
	if channels <= 0 {
		return nil, fmt.Errorf("voice: device reported %d channels", channels)
	}
	frames := len(samples) / channels
	out := make([]float32, frames)
	for i := range out {
		base := i * channels
		var sum float64
		for c := 0; c < channels; c++ {
			sum += float64(samples[base+c])
		}
		out[i] = float32(sum / float64(channels))
	}
	return out, nil
}

// monoSamples decodes interleaved signed-integer PCM to mono float samples in
// [-1, 1), averaging the channels. It accepts the depths a WASAPI mix format
// realistically yields (the capture forces integer PCM, but the device picks
// the width).
func monoSamples(pcm []byte, bitsPerSample, channels int) ([]float32, error) {
	if channels <= 0 {
		return nil, fmt.Errorf("voice: device reported %d channels", channels)
	}
	bytesPerSample := bitsPerSample / 8
	switch bitsPerSample {
	case 8, 16, 24, 32:
	default:
		return nil, fmt.Errorf("voice: unsupported capture depth %d bits per sample", bitsPerSample)
	}

	frame := bytesPerSample * channels
	frames := len(pcm) / frame
	out := make([]float32, frames)
	for i := range out {
		base := i * frame
		var sum float64
		for c := 0; c < channels; c++ {
			sum += decodeSample(pcm[base+c*bytesPerSample:], bitsPerSample)
		}
		out[i] = float32(sum / float64(channels))
	}
	return out, nil
}

// decodeSample reads one little-endian sample and scales it to [-1, 1).
// 8-bit WAV PCM is unsigned with a 128 bias; every wider depth is signed
// two's complement.
func decodeSample(b []byte, bitsPerSample int) float64 {
	switch bitsPerSample {
	case 8:
		return (float64(b[0]) - 128) / 128
	case 16:
		return float64(int16(binary.LittleEndian.Uint16(b))) / 32768
	case 24:
		v := int32(b[0]) | int32(b[1])<<8 | int32(b[2])<<16
		if v&0x800000 != 0 {
			v |= ^0xFFFFFF // sign-extend the 24-bit value
		}
		return float64(v) / 8388608
	default:
		return float64(int32(binary.LittleEndian.Uint32(b))) / 2147483648
	}
}

// encodePCM16 writes mono float samples as little-endian signed 16-bit PCM,
// clamping rather than wrapping: the resampler's ringing can overshoot a
// full-scale input, and a wrapped sample is an audible click the model hears
// as a consonant.
func encodePCM16(samples []float32) []byte {
	out := make([]byte, len(samples)*2)
	for i, s := range samples {
		v := math.Round(float64(s) * 32767)
		if v > 32767 {
			v = 32767
		} else if v < -32768 {
			v = -32768
		}
		binary.LittleEndian.PutUint16(out[i*2:], uint16(int16(v)))
	}
	return out
}

const (
	// sincHalfWidth is the resampling filter's half-width in ZERO CROSSINGS:
	// how many lobes of the sinc each output sample sums. More lobes means a
	// sharper transition band — less of the source's high end folding back as
	// aliasing, which an ASR model hears as phantom sibilance — at linear cost.
	sincHalfWidth = 16
	// sincTableRes is how finely the windowed sinc is tabulated, in entries per
	// source sample. Tabulating matters: a 48 kHz minute is ~92M taps, and a
	// math.Sin per tap would take seconds on the release path, where the user
	// is waiting for the ticket to file.
	sincTableRes = 128
)

// resample converts mono samples between rates by band-limited (windowed-sinc)
// interpolation. Decimating by simply dropping samples would be cheaper and
// wrong: everything above 8 kHz would alias down into the speech band.
func resample(in []float32, srcRate, dstRate int) []float32 {
	if srcRate == dstRate || len(in) == 0 {
		return in
	}
	ratio := float64(dstRate) / float64(srcRate)

	// Cut off at the LOWER of the two Nyquists, backed off slightly so the
	// filter's transition band lands below it instead of straddling it.
	cutoff := 0.5 * math.Min(1, ratio) * 0.95
	// Downsampling stretches the filter in source-sample space: realising a
	// lower cutoff takes a proportionally wider window.
	halfWidth := float64(sincHalfWidth) / math.Min(1, ratio)
	table := sincTable(cutoff, halfWidth)

	out := make([]float32, int(float64(len(in))*ratio))
	for i := range out {
		center := float64(i) / ratio
		first := int(math.Ceil(center - halfWidth))
		last := int(math.Floor(center + halfWidth))
		if first < 0 {
			first = 0
		}
		if last >= len(in) {
			last = len(in) - 1
		}
		var sum, weight float64
		for j := first; j <= last; j++ {
			w := table.at(math.Abs(center - float64(j)))
			sum += float64(in[j]) * w
			weight += w
		}
		// Normalising by the realised weight gives unit DC gain and absorbs
		// the truncated window at the head and tail of the recording, where
		// fewer taps land inside the input.
		if weight != 0 {
			out[i] = float32(sum / weight)
		}
	}
	return out
}

// filterTable is a windowed sinc sampled every 1/sincTableRes of a source
// sample, read with linear interpolation.
type filterTable struct {
	taps []float64
}

// sincTable tabulates a Hann-windowed sinc with the given normalised cutoff
// (cycles per source sample) out to halfWidth source samples.
func sincTable(cutoff, halfWidth float64) filterTable {
	n := int(halfWidth*sincTableRes) + 2
	taps := make([]float64, n)
	for i := range taps {
		d := float64(i) / sincTableRes
		taps[i] = sinc(2*cutoff*d) * hann(d/halfWidth)
	}
	return filterTable{taps: taps}
}

// at returns the filter weight at a distance of d source samples from the
// centre, linearly interpolating between tabulated points.
func (f filterTable) at(d float64) float64 {
	x := d * sincTableRes
	i := int(x)
	if i+1 >= len(f.taps) {
		return 0
	}
	frac := x - float64(i)
	return f.taps[i]*(1-frac) + f.taps[i+1]*frac
}

// sinc is the normalised cardinal sine, sin(pi*x)/(pi*x), continuous at 0.
func sinc(x float64) float64 {
	if x == 0 {
		return 1
	}
	px := math.Pi * x
	return math.Sin(px) / px
}

// hann is the raised-cosine window over t in [-1, 1], zero outside. It tapers
// the truncated sinc so the cut does not ring as spectral leakage.
func hann(t float64) float64 {
	if t <= -1 || t >= 1 {
		return 0
	}
	return 0.5 * (1 + math.Cos(math.Pi*t))
}

// riffHeaderSize is the fixed prelude before the first chunk: "RIFF", the
// file size, and "WAVE".
const riffHeaderSize = 12

// chunkHeaderSize is a chunk's 4-byte id plus its 4-byte little-endian size.
const chunkHeaderSize = 8

// minFmtChunk is the PCM `fmt ` chunk's required extent. Encoders commonly
// write 18 (adding a cbSize of 0) or 40 (WAVE_FORMAT_EXTENSIBLE); the first 16
// bytes mean the same thing in every case, which is why this is a floor.
const minFmtChunk = 16

// ValidateWAV reports whether wav is the transport format every consumer of
// this package's audio is entitled to assume: a RIFF/WAVE file of 16 kHz mono
// signed 16-bit PCM.
//
// It exists so a format mistake is caught at the boundary that can still name
// the cause, rather than reaching the ASR model — which does not reject
// mis-declared audio, it transcribes it as noise, and a silently wrong
// transcript is far harder to trace back than a rejected upload.
//
// Strict about the FORMAT is not the same as strict about the CONTAINER. This
// walks the chunk list rather than indexing the canonical 44-byte layout,
// because it once rejected a perfectly good 16 kHz mono recording for "no data
// chunk" — that file's `fmt ` chunk was 18 bytes (the optional cbSize field),
// which pushes the audio to offset 46. Rejecting a container variant the RIFF
// spec allows buys nothing.
func ValidateWAV(wav []byte) error {
	if len(wav) < riffHeaderSize {
		return fmt.Errorf("voice: recording is %d bytes, too short to be a WAV file", len(wav))
	}
	if string(wav[0:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		return fmt.Errorf("voice: recording is not a RIFF/WAVE file")
	}

	fmtChunk, _, ok := findChunk(wav, "fmt ")
	if !ok {
		return fmt.Errorf("voice: WAV has no %q chunk", "fmt ")
	}
	if len(fmtChunk) < minFmtChunk {
		return fmt.Errorf("voice: WAV %q chunk is %d bytes, want at least %d", "fmt ", len(fmtChunk), minFmtChunk)
	}
	if format := binary.LittleEndian.Uint16(fmtChunk[0:2]); format != 1 {
		return fmt.Errorf("voice: WAV audio format is %d, want 1 (integer PCM)", format)
	}
	if channels := int(binary.LittleEndian.Uint16(fmtChunk[2:4])); channels != Channels {
		return fmt.Errorf("voice: WAV is %d-channel, want mono", channels)
	}
	if rate := int(binary.LittleEndian.Uint32(fmtChunk[4:8])); rate != SampleRate {
		return fmt.Errorf("voice: WAV is %d Hz, want %d Hz", rate, SampleRate)
	}
	if bits := int(binary.LittleEndian.Uint16(fmtChunk[14:16])); bits != BitsPerSample {
		return fmt.Errorf("voice: WAV is %d-bit, want %d-bit", bits, BitsPerSample)
	}

	data, declared, ok := findChunk(wav, "data")
	if !ok {
		return fmt.Errorf("voice: WAV has no %q chunk", "data")
	}
	if declared > len(data) {
		return fmt.Errorf("voice: WAV data chunk declares %d bytes but the file carries %d — the recording is incomplete",
			declared, len(data))
	}
	if len(data) == 0 {
		return fmt.Errorf("voice: recording is empty (no audio captured)")
	}
	return nil
}

// findChunk walks the RIFF chunk list and returns the named chunk's payload
// plus the size its header declared, so the caller can tell a complete file
// from a truncated one. A declared size running past the buffer is clamped
// here so the walk can never slice out of bounds.
func findChunk(wav []byte, id string) (payload []byte, declared int, ok bool) {
	for pos := riffHeaderSize; pos+chunkHeaderSize <= len(wav); {
		chunkID := string(wav[pos : pos+4])
		size := int(binary.LittleEndian.Uint32(wav[pos+4 : pos+8]))
		start := pos + chunkHeaderSize
		end := start + size
		if end > len(wav) || end < start {
			end = len(wav)
		}
		if chunkID == id {
			return wav[start:end], size, true
		}
		// Chunks are word-aligned: an odd size carries one padding byte.
		pos = end
		if size%2 != 0 {
			pos++
		}
	}
	return nil, 0, false
}
