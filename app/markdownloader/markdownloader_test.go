package markdownloader

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// makeRedPNG writes a 4x4 solid-red PNG to path; helper for loader tests.
func makeRedPNG(t *testing.T, path string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for i := range img.Pix {
		if i%4 == 3 {
			img.Pix[i] = 255
			continue
		}
		if i%4 == 0 {
			img.Pix[i] = 255
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode: %v", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func TestLoader_RelativeResolution(t *testing.T) {
	dir := t.TempDir()
	docPath := filepath.Join(dir, "doc.md")
	imgPath := filepath.Join(dir, "pic.png")
	makeRedPNG(t, imgPath)

	loader := New(docPath)
	img := loader.Load("pic.png")
	if img == nil {
		t.Fatalf("expected image for relative path, got nil")
	}
	if b := img.Bounds(); b.Dx() != 4 || b.Dy() != 4 {
		t.Fatalf("expected 4x4 image, got %v", b)
	}
}

func TestLoader_MissingFileReturnsNilOnce(t *testing.T) {
	dir := t.TempDir()
	docPath := filepath.Join(dir, "doc.md")
	loader := New(docPath)

	if img := loader.Load("nope.png"); img != nil {
		t.Fatalf("expected nil for missing file, got %v", img)
	}
	// Second call must hit cache (still nil), not re-stat. We can't
	// directly observe stat count without injection, so just ensure
	// behavior is stable.
	if img := loader.Load("nope.png"); img != nil {
		t.Fatalf("expected nil on second call, got %v", img)
	}
}

func TestLoader_AbsolutePathBypassesDocDir(t *testing.T) {
	dir := t.TempDir()
	other := t.TempDir()
	docPath := filepath.Join(dir, "doc.md")
	imgPath := filepath.Join(other, "abs.png")
	makeRedPNG(t, imgPath)

	loader := New(docPath)
	if img := loader.Load(imgPath); img == nil {
		t.Fatalf("expected image for absolute path, got nil")
	}
}

func TestLoader_EmptyURLReturnsNil(t *testing.T) {
	loader := New(filepath.Join(t.TempDir(), "doc.md"))
	if img := loader.Load(""); img != nil {
		t.Fatalf("expected nil for empty url, got %v", img)
	}
}
