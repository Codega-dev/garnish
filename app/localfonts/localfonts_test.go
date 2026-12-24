package localfonts

import (
	"context"
	"encoding/binary"
	"testing"

	"example.com/garnish/app/fonts"
)

type fakeBackend struct {
	supported bool
	perm      Permission
	requests  int
	fonts     []Font
	files     map[string][]byte // fullName -> bytes
	fileErr   map[string]bool
}

func (f *fakeBackend) Supported() bool { return f.supported }

func (f *fakeBackend) Permission(context.Context) (Permission, error) {
	if !f.supported {
		return PermissionDenied, ErrUnavailable
	}
	return f.perm, nil
}

func (f *fakeBackend) Request(context.Context) (Permission, error) {
	if !f.supported {
		return PermissionDenied, ErrUnavailable
	}
	f.requests++
	f.perm = PermissionGranted
	return f.perm, nil
}

func (f *fakeBackend) Fonts(context.Context) ([]Font, error) {
	if !f.supported {
		return nil, ErrUnavailable
	}
	return f.fonts, nil
}

func (f *fakeBackend) File(_ context.Context, ft Font) ([]byte, error) {
	if f.fileErr[ft.FullName] {
		return nil, context.DeadlineExceeded
	}
	b, ok := f.files[ft.FullName]
	if !ok {
		return nil, ErrNotGranted
	}
	return b, nil
}

func varFont(wght bool) []byte {
	// Minimal sfnt with an fvar table advertising wght/slnt.
	var axes []byte
	addAxis := func(tag string) {
		var a [20]byte
		copy(a[0:4], tag)
		binary.BigEndian.PutUint32(a[4:8], 100<<16)
		binary.BigEndian.PutUint32(a[8:12], 400<<16)
		binary.BigEndian.PutUint32(a[12:16], 900<<16)
		axes = append(axes, a[:]...)
	}
	if wght {
		addAxis("wght")
	} else {
		addAxis("wdth")
	}
	fvar := make([]byte, 16)
	binary.BigEndian.PutUint16(fvar[4:6], 16)
	binary.BigEndian.PutUint16(fvar[6:8], 20)
	binary.BigEndian.PutUint16(fvar[8:10], 1)
	binary.BigEndian.PutUint16(fvar[10:12], 20)
	fvar = append(fvar, axes...)
	hdr := make([]byte, 12)
	copy(hdr[0:4], "\x00\x01\x00\x00")
	binary.BigEndian.PutUint16(hdr[4:6], 1)
	rec := make([]byte, 16)
	copy(rec[0:4], "fvar")
	binary.BigEndian.PutUint32(rec[8:12], 12+16)
	binary.BigEndian.PutUint32(rec[12:16], uint32(len(fvar)))
	out := append(hdr, rec...)
	out = append(out, fvar...)
	return out
}

func TestLoadGrantedVariableUsesLocal(t *testing.T) {
	if !HasWghtAxis(varFont(true)) {
		t.Fatal("wght axis not detected")
	}
	if HasWghtAxis(varFont(false)) {
		t.Fatal("wdth-only font reported wght")
	}
	raw, ok := fonts.Files["Roboto Flex"]
	if !ok || len(raw) == 0 {
		t.Skip("bundled Roboto Flex not embedded in this build")
	}
	if !validBytes(raw) || !HasWghtAxis(raw) {
		t.Fatal("bundled Roboto Flex should be a valid wght variable font")
	}
	fb := &fakeBackend{supported: true, perm: PermissionGranted, fonts: []Font{
		{Family: "Roboto Flex", FullName: "Roboto Flex Regular", Style: "Regular"},
	}, files: map[string][]byte{"Roboto Flex Regular": raw}}
	c := NewClient(fb)
	downloaded := false
	got, err := c.Load(context.Background(), "Roboto Flex", true, func(string) ([]byte, error) {
		downloaded = true
		return []byte("dl"), nil
	})
	if err != nil || downloaded || string(got) != string(raw) {
		t.Fatalf("granted variable should use local bytes: err=%v downloaded=%v", err, downloaded)
	}
}

func TestLoadStaticDownloads(t *testing.T) {
	// A static (non-wght) copy is not suitable for an asset family.
	fb := &fakeBackend{supported: true, perm: PermissionGranted, fonts: []Font{
		{Family: "Design", FullName: "Design Regular", Style: "Regular"},
	}, files: map[string][]byte{"Design Regular": varFont(false)}}
	c := NewClient(fb)
	downloaded := false
	_, err := c.Load(context.Background(), "Design", true, func(string) ([]byte, error) {
		downloaded = true
		return []byte("dl"), nil
	})
	if err != nil || !downloaded {
		t.Fatalf("static copy should download: err=%v downloaded=%v", err, downloaded)
	}
}

func TestLoadNotGrantedDownloads(t *testing.T) {
	fb := &fakeBackend{supported: true, perm: PermissionPrompt, fonts: []Font{
		{Family: "Design", FullName: "Design Regular", Style: "Regular"},
	}, files: map[string][]byte{"Design Regular": varFont(true)}}
	c := NewClient(fb)
	downloaded := false
	_, err := c.Load(context.Background(), "Design", true, func(string) ([]byte, error) {
		downloaded = true
		return []byte("dl"), nil
	})
	if err != nil || !downloaded {
		t.Fatalf("not granted should download: err=%v downloaded=%v", err, downloaded)
	}
}

func TestLoadUnreadableDownloads(t *testing.T) {
	fb := &fakeBackend{supported: true, perm: PermissionGranted, fonts: []Font{
		{Family: "Design", FullName: "Design Regular", Style: "Regular"},
	}, files: map[string][]byte{"Design Regular": varFont(true)}, fileErr: map[string]bool{"Design Regular": true}}
	c := NewClient(fb)
	downloaded := false
	_, err := c.Load(context.Background(), "Design", true, func(string) ([]byte, error) {
		downloaded = true
		return []byte("dl"), nil
	})
	if err != nil || !downloaded {
		t.Fatalf("unreadable should download: err=%v downloaded=%v", err, downloaded)
	}
}

func TestStartPromptMakesNoRequest(t *testing.T) {
	fb := &fakeBackend{supported: true, perm: PermissionPrompt}
	c := NewClient(fb)
	c.Start(context.Background())
	if fb.requests != 0 {
		t.Fatal("Start made a prompt request")
	}
}

func TestNativeUnsupported(t *testing.T) {
	c := NewClient(nativeBackend{})
	if c.Supported() {
		t.Fatal("native backend reports supported")
	}
}
