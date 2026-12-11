package voice

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestWAVFile_Container(t *testing.T) {
	pcm := make([]byte, 1024)
	for i := range pcm {
		pcm[i] = byte(i % 251)
	}
	got := wavFile(48000, 32, 2, pcm)

	if len(got) != 44+len(pcm) {
		t.Fatalf("file length = %d, want %d", len(got), 44+len(pcm))
	}
	le16 := func(off int) uint16 { return binary.LittleEndian.Uint16(got[off : off+2]) }
	le32 := func(off int) uint32 { return binary.LittleEndian.Uint32(got[off : off+4]) }

	if string(got[0:4]) != "RIFF" {
		t.Fatalf("chunk id = %q, want RIFF", got[0:4])
	}
	if le32(4) != uint32(36+len(pcm)) {
		t.Fatalf("RIFF size = %d, want %d", le32(4), 36+len(pcm))
	}
	if string(got[8:12]) != "WAVE" {
		t.Fatalf("format = %q, want WAVE", got[8:12])
	}

	if string(got[12:16]) != "fmt " {
		t.Fatalf("subchunk id = %q, want \"fmt \"", got[12:16])
	}
	if le32(16) != 16 {
		t.Fatalf("fmt chunk size = %d, want 16", le32(16))
	}
	if le16(20) != 1 {
		t.Fatalf("audio format = %d, want 1 (integer PCM)", le16(20))
	}
	if le16(22) != 2 {
		t.Fatalf("channels = %d, want 2", le16(22))
	}
	if le32(24) != 48000 {
		t.Fatalf("sample rate = %d, want 48000", le32(24))
	}
	wantBlockAlign := uint16(2 * 32 / 8)
	if le16(32) != wantBlockAlign {
		t.Fatalf("block align = %d, want %d", le16(32), wantBlockAlign)
	}
	if le32(28) != 48000*uint32(wantBlockAlign) {
		t.Fatalf("byte rate = %d, want %d", le32(28), 48000*uint32(wantBlockAlign))
	}
	if le16(34) != 32 {
		t.Fatalf("bits per sample = %d, want 32", le16(34))
	}

	if string(got[36:40]) != "data" {
		t.Fatalf("data chunk id = %q, want data", got[36:40])
	}
	if le32(40) != uint32(len(pcm)) {
		t.Fatalf("data size = %d, want %d", le32(40), len(pcm))
	}
	if !bytes.Equal(got[44:], pcm) {
		t.Fatal("PCM payload not copied verbatim")
	}
}

func TestWAVFile_EmptyPCM(t *testing.T) {
	got := wavFile(16000, 16, 1, nil)
	if len(got) != 44 {
		t.Fatalf("empty recording length = %d, want header-only 44", len(got))
	}
	if binary.LittleEndian.Uint32(got[40:44]) != 0 {
		t.Fatalf("data size = %d, want 0", binary.LittleEndian.Uint32(got[40:44]))
	}
}
