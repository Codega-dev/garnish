//go:build !js

package osclipboard

import (
	gocb "github.com/atotto/clipboard"
	"github.com/ricochet2200/glimmer/clipboard"
	gdcb "golang.design/x/clipboard"
)

// osClipboard bridges glimmer's ClipboardAPI to the host OS clipboard.
// Text goes through atotto/clipboard (lightweight, no init). Images go
// through golang.design/x/clipboard, which reads the OS clipboard's image
// format and returns PNG bytes — satisfying glimmer's optional
// clipboard.ImageReader so the editor can paste screenshots / copied
// images. On macOS the formatted (HTML) form is read and written too.
// Without this adapter glimmer falls back to an in-process stub.
type osClipboard struct{}

func (osClipboard) Get() (string, error) { return gocb.ReadAll() }
func (osClipboard) Set(s string) error   { return gocb.WriteAll(s) }

// imageClipboardReady is true once golang.design/x/clipboard.Init has
// succeeded. Image reads report "no image" until then so a host where
// Init fails (e.g. headless) degrades to text-only paste rather than
// panicking inside Read.
var imageClipboardReady bool

// GetImage implements clipboard.ImageReader: returns the clipboard's
// current image as PNG bytes, or (nil, "", false) when there's no image.
func (osClipboard) GetImage() ([]byte, string, bool) {
	if !imageClipboardReady {
		return nil, "", false
	}
	b := gdcb.Read(gdcb.FmtImage)
	if len(b) == 0 {
		return nil, "", false
	}
	return b, "png", true // golang.design always hands back PNG-encoded bytes
}

// Install makes the system's clipboard glimmer's. Call it once, before the window opens.
func Install() {
	clipboard.SetClipboardAPI(osClipboard{})
	// Init can fail on a headless host (no display server); image paste
	// then stays disabled while text paste keeps working.
	if err := gdcb.Init(); err == nil {
		imageClipboardReady = true
	}
}
