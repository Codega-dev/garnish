package windowconfig

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Package windowconfig owns the app-window choice: the window size and
// fullscreen flag for a garnish project. It persists in
// <project>/configs/window.json (the configs/ convention the scaffold
// already uses for server/theme/plugins). The designer edits it from the
// MainWidget root's Window rows; scaffolded apps apply it at startup
// through their generated pages/project_window.go loader.
//
// Defaults are a 1024x768 window — the scaffold's historic size — so a
// missing or invalid file behaves exactly like an old project.

// WindowConfig is the app-window choice: the size to open and whether to
// open fullscreen.
type WindowConfig struct {
	Width      int  `json:"width"`
	Height     int  `json:"height"`
	Fullscreen bool `json:"fullscreen"`
}

// DefaultWindowConfig reports the window choice a project opens with when
// no configs/window.json was saved yet.
func DefaultWindowConfig() WindowConfig {
	return WindowConfig{Width: 1024, Height: 768}
}

// Path reports where the choice lives for a project.
func Path(projectDir string) string {
	return filepath.Join(projectDir, "configs", "window.json")
}

// Load reads the saved choice, falling back to the default window for a
// missing or invalid file (or non-positive dimensions) so an old or
// hand-edited project still opens.
func Load(projectDir string) WindowConfig {
	def := DefaultWindowConfig()
	raw, err := os.ReadFile(Path(projectDir))
	if err != nil {
		return def
	}
	var cfg WindowConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return def
	}
	if cfg.Width <= 0 {
		cfg.Width = def.Width
	}
	if cfg.Height <= 0 {
		cfg.Height = def.Height
	}
	return cfg
}

// Save persists the choice, creating configs/ when needed. The encoding
// matches the scaffold's other configs (indented JSON plus a trailing
// newline).
func Save(projectDir string, cfg WindowConfig) error {
	if err := os.MkdirAll(filepath.Join(projectDir, "configs"), 0o755); err != nil {
		return fmt.Errorf("create configs directory: %w", err)
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("encode window config: %w", err)
	}
	if err := os.WriteFile(Path(projectDir), append(raw, '\n'), 0o644); err != nil {
		return fmt.Errorf("write window.json: %w", err)
	}
	return nil
}
