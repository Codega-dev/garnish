package pages

import (
	"os"
	"os/exec"
	"path/filepath"
)

// launchPreview spawns garnish-preview against path. Tries the on-PATH
// binary first; falls back to `go run ./cmd/garnish-preview` so dev
// builds without an installed binary still work. Detached: the preview
// keeps running after we return; closing its window terminates it.
func launchPreview(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	if bin, err := exec.LookPath("garnish-preview"); err == nil {
		return spawn(bin, abs)
	}
	// Dev fallback. `go run` requires a working directory that contains
	// the cmd/garnish-preview package; assume the user launched garnish
	// from the project root.
	return spawn("go", "run", "./cmd/garnish-preview", abs)
}

func spawn(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Start()
}
