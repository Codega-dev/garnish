package pages

import (
	"context"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/fonts"
	"example.com/garnish/app/fontstore"
	"example.com/garnish/app/localfonts"
	"example.com/garnish/app/themestate"
	garnishcards "example.com/garnish/cards"
	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/theme"
)

type fakeLocalBackend struct {
	mu        sync.Mutex
	supported bool
	perm      localfonts.Permission
	requests  int
	fonts     []localfonts.Font
	files     map[string][]byte
	requested chan struct{}
}

func (f *fakeLocalBackend) Supported() bool { return f.supported }

func (f *fakeLocalBackend) Permission(context.Context) (localfonts.Permission, error) {
	if !f.supported {
		return localfonts.PermissionDenied, localfonts.ErrUnavailable
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.perm, nil
}

func (f *fakeLocalBackend) Request(context.Context) (localfonts.Permission, error) {
	if !f.supported {
		return localfonts.PermissionDenied, localfonts.ErrUnavailable
	}
	f.mu.Lock()
	f.requests++
	perm := f.perm
	ch := f.requested
	f.mu.Unlock()
	if ch != nil {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	return perm, nil
}

func (f *fakeLocalBackend) Fonts(context.Context) ([]localfonts.Font, error) {
	if !f.supported {
		return nil, localfonts.ErrUnavailable
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]localfonts.Font(nil), f.fonts...), nil
}

func (f *fakeLocalBackend) File(_ context.Context, ft localfonts.Font) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.files[ft.FullName], nil
}

func TestPickInstalledFamilyWritesThemeAndResolvesFace(t *testing.T) {
	raw, ok := fonts.Files["Roboto Flex"]
	if !ok || len(raw) == 0 {
		t.Skip("no embedded fonts")
	}
	themestate.Init()
	t.Cleanup(themestate.Init)
	oldClient := localFontsClient
	t.Cleanup(func() { localFontsClient = oldClient })
	fb := &fakeLocalBackend{
		supported: true,
		perm:      localfonts.PermissionGranted,
		fonts: []localfonts.Font{{
			Family: "Local Serif", FullName: "Local Serif Regular", Style: "Regular",
		}},
		files: map[string][]byte{"Local Serif Regular": raw},
	}
	localFontsClient = localfonts.NewClient(fb)

	root := unmountAtEnd(t, NewThemePage())
	env := fontstore.NewBundledEnv(fonts.Files)
	root.SetFonts(env)

	card, ok := core.FindByID(root, "theme-font-Body").(*garnishcards.FontCard)
	if !ok {
		t.Fatal("Body FontCard missing")
	}
	fp := card.FamilyPicker()
	if fp == nil {
		t.Fatal("Body FontCard has no family picker")
	}
	testwait.Until(t, 2*time.Second, "installed family to reach the picker", func() bool {
		for _, o := range fp.Options() {
			if o == "Local Serif" {
				return true
			}
		}
		return false
	})

	fp.Trigger().SetText("Local Serif")
	fp.CommitPendingText()
	testwait.Until(t, 3*time.Second, "the picked installed family to be written to the theme", func() bool {
		return themestate.Logical().UITextStyles[theme.UITextStyleBody].FontFamily == "Local Serif"
	})
	if got := themestate.Logical().UITextStyles[theme.UITextStyleBody].FontFamily; got != "Local Serif" {
		t.Fatalf("Body FontFamily = %q, want Local Serif", got)
	}
	if face := env.Registry.Face(canvas.FaceSpec{Family: "Local Serif", SizePx: 16, Weight: 400}); face == nil {
		t.Fatal("installed family resolved to a nil face")
	}
}
