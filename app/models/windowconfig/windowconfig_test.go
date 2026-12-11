package windowconfig

import (
	"os"
	"testing"
)

// TestWindowConfig_RoundTrip pins the window choice persistence: save then
// load is identical, and a missing, invalid, or zero-dimensioned file
// falls back to the default window.
func TestWindowConfig_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	if got := Load(dir); got != DefaultWindowConfig() {
		t.Fatalf("missing file loads %v, want default %v", got, DefaultWindowConfig())
	}
	want := WindowConfig{Width: 1600, Height: 900, Fullscreen: true}
	if err := Save(dir, want); err != nil {
		t.Fatalf("save: %v", err)
	}
	if got := Load(dir); got != want {
		t.Fatalf("round trip = %v, want %v", got, want)
	}
	if err := os.WriteFile(Path(dir), []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := Load(dir); got != DefaultWindowConfig() {
		t.Fatalf("invalid file loads %v, want default", got)
	}
	if err := Save(dir, WindowConfig{}); err != nil {
		t.Fatal(err)
	}
	if got := Load(dir); got != DefaultWindowConfig() {
		t.Fatalf("zero dimensions load %v, want default", got)
	}
}
