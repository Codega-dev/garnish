package pages

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

// window_config.go owns the existing-project upgrade for the app-window
// choice: PatchProjectMainGo rewires a scaffold-shaped cmd/*/main.go to the
// configs/window.json loader and ensures pages/project_window.go carries the
// canonical loader. The choice itself (size + fullscreen) lives in
// app/models/windowconfig, which owns the encoding; see pages/doc_io.go
// for the live load path.

var windowMainGoSizeRe = regexp.MustCompile(`(?m)^\tconst restoredW, restoredH = \d+, \d+\n`)

// PatchProjectMainGo rewires an already-scaffolded project's cmd/*/main.go
// from fixed window constants to the configs/window.json loader, and
// ensures pages/project_window.go carries the canonical loader. It only
// touches a main.go that still matches the scaffold shape (fixed window
// constants); a diverged file is left alone and reported as unpatched.
func PatchProjectMainGo(projectDir string) (bool, error) {
	loaderPath := filepath.Join(projectDir, "pages", "project_window.go")
	if err := os.WriteFile(loaderPath, []byte(newProjectWindowGo), 0o644); err != nil {
		return false, fmt.Errorf("write project_window.go: %w", err)
	}
	mains, err := filepath.Glob(filepath.Join(projectDir, "cmd", "*", "main.go"))
	if err != nil {
		return false, fmt.Errorf("locate main.go: %w", err)
	}
	patched := false
	for _, path := range mains {
		src, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if !windowMainGoSizeRe.Match(src) {
			continue
		}
		out := windowMainGoSizeRe.ReplaceAll(src,
			[]byte("\trestoredW, restoredH, windowFullscreen := pages.ProjectWindow()\n"))
		anchor := []byte("\tebiten.SetWindowSize(restoredW, restoredH)\n")
		if bytes.Count(out, anchor) != 1 {
			continue
		}
		repl := []byte("\tebiten.SetWindowSize(restoredW, restoredH)\n\tif windowFullscreen {\n\t\tebiten.SetFullscreen(true)\n\t}\n")
		out = bytes.Replace(out, anchor, repl, 1)
		if err := os.WriteFile(path, out, 0o644); err != nil {
			return patched, fmt.Errorf("write %s: %w", path, err)
		}
		patched = true
	}
	return patched, nil
}

// newProjectWindowGo is the generated window loader: it reads the
// Window-step choice from configs/window.json and reports what the app
// should open with. Missing or invalid files fall back to a 1024x768
// window so the app still opens.
const newProjectWindowGo = `package pages

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// WindowConfig is the app-window choice the designer stores in
// configs/window.json: the size to open and whether to open fullscreen.
// Written by the designer's MainWidget Window section.
type WindowConfig struct {
	Width      int  ` + "`json:\"width\"`" + `
	Height     int  ` + "`json:\"height\"`" + `
	Fullscreen bool ` + "`json:\"fullscreen\"`" + `
}

// ProjectWindow reports the window size and fullscreen choice for the app
// to open with. A missing or invalid configs/window.json falls back to a
// 1024x768 window so the app still opens.
func ProjectWindow() (w, h int, fullscreen bool) {
	w, h = 1024, 768
	path := filepath.Join("configs", "window.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return w, h, false
	}
	var cfg WindowConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return w, h, false
	}
	if cfg.Width > 0 {
		w = cfg.Width
	}
	if cfg.Height > 0 {
		h = cfg.Height
	}
	return w, h, cfg.Fullscreen
}
`
