package workflowlayout

import "testing"

// redirectConfig points os.UserConfigDir at a temp dir on both Windows
// (%AppData%) and XDG platforms so the test never reads or writes the real
// user file.
func redirectConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
}

func TestLoad_DefaultsWhenMissing(t *testing.T) {
	redirectConfig(t)
	l := Load()
	if l.Nodes == nil {
		t.Fatalf("Load should return a non-nil Nodes map for a missing file")
	}
	if !l.ConnectionsShown() {
		t.Fatalf("ConnectionsShown should default to true when unwritten")
	}
}

func TestSaveLoad_RoundTrip(t *testing.T) {
	redirectConfig(t)
	hidden := false
	in := Layout{
		Nodes:           map[string]Pt{"Designer": {X: 10, Y: 20}, "Files": {X: 300, Y: 0}},
		ShowConnections: &hidden,
		Pan:             Pt{X: 5, Y: 6},
		Zoom:            1.5,
	}
	if err := Save(in); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got := Load()
	if got.Nodes["Designer"] != (Pt{X: 10, Y: 20}) || got.Nodes["Files"] != (Pt{X: 300, Y: 0}) {
		t.Fatalf("node positions not round-tripped: %+v", got.Nodes)
	}
	if got.ConnectionsShown() {
		t.Fatalf("ConnectionsShown should be false after saving hidden")
	}
	if got.Pan != (Pt{X: 5, Y: 6}) || got.Zoom != 1.5 {
		t.Fatalf("viewport not round-tripped: pan=%+v zoom=%v", got.Pan, got.Zoom)
	}
}
