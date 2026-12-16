package fixset

import (
	"os"
	"path/filepath"
	"testing"
)

// redirectConfig points os.UserConfigDir at a temp dir on both Windows
// (%AppData%) and XDG platforms so a test never reads or writes the real user
// file. Mirrors app/workflowlayout's helper.
func redirectConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
}

// Two of the review card's three answers work by exiting with RelaunchExitCode
// for a supervisor to act on. Launched any other way, that exit is a window
// disappearing for no visible reason — which is exactly how it was first
// reported: "clicking show me before crashes". The GUI gates the whole loop on
// this, so it must report true only when the supervisor passed its flag.
func TestSupervised_OnlyWhenTheSupervisorSaysSo(t *testing.T) {
	if Supervised(nil) {
		t.Error("Supervised(nil) is true")
	}
	if Supervised([]string{"--project", "x"}) {
		t.Error("Supervised is true without the supervisor flag")
	}
	if !Supervised([]string{"--project", "x", SupervisorFlag}) {
		t.Error("Supervised is false with the supervisor flag passed")
	}
}

// The toggle is all-or-nothing on purpose: a per-fix subset would cost a
// rebuild per combination.
func TestLive_TogglesEveryFixNotSome(t *testing.T) {
	fixes := []Fix{{BugID: "a"}, {BugID: "b"}}
	st := State{}
	if len(st.Live(fixes)) != 2 {
		t.Fatal("every handed-in fix should be live by default")
	}
	st.Off = true
	if len(st.Live(fixes)) != 0 {
		t.Fatal("the toggle must take every fix out of the build, not some")
	}
}

func TestLoadSave_RoundTrip(t *testing.T) {
	redirectConfig(t)
	if got := Load(); got.Off {
		t.Fatalf("a missing file must load as a zero State, got %+v", got)
	}
	if err := Save(State{Off: true}); err != nil {
		t.Fatal(err)
	}
	if got := Load(); !got.Off {
		t.Fatalf("round trip lost the toggle: %+v", got)
	}
}

// Load never failing is what lets every caller treat the toggle as always
// answerable — a corrupt file must read as "fixes on", not as an error path
// nobody wrote.
func TestLoad_SurvivesACorruptFile(t *testing.T) {
	redirectConfig(t)
	p := Path()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := Load(); got.Off {
		t.Fatalf("a corrupt file must load as a zero State, got %+v", got)
	}
}
