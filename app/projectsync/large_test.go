package projectsync

import (
	"errors"
	"os"
	"slices"
	"testing"
)

// Ann writes a file in the place of one that is too large to load, and the project is closed
// before the engine has looked again. It is only here, and whoever asks the closed project
// is told.
func TestUnsent_InThePlaceOfALargeFile(t *testing.T) {
	repo := newFakeRepo(map[string]string{"big": "1234567890\n", "k": "k"})
	ann := newClient(t, repo, "")
	ann.cfg.MaxFile = 5
	ann.open()
	ann.flush()
	ann.close()
	if waiting, _, err := Unsent(ann.cfg); err != nil || len(waiting) > 0 {
		t.Fatalf("untouched: %v, %v", waiting, err)
	}
	ann.write("big", "ann")
	for range 2 {
		if waiting, _, err := Unsent(ann.cfg); err != nil || !slices.Equal(waiting, []string{"big"}) {
			t.Errorf("only here: %v, %v", waiting, err)
		}
	}
	ann.open()
	var unsent *UnsentError
	if err := ann.e.Flush(bg); !errors.As(err, &unsent) {
		t.Errorf("Flush = %v", err)
	}
	if s := ann.e.Status(); len(s.Conflicts) != 1 || s.Conflicts[0].Why != whyBothAdded || repo.files("")["big"] != "1234567890\n" {
		t.Errorf("status %+v", s)
	}
}

// So is somebody who asks while the new file cannot be read.
func TestUnsent_ALinkInThePlaceOfALargeFile(t *testing.T) {
	repo := newFakeRepo(map[string]string{"big": "1234567890\n", "k": "k"})
	ann := newClient(t, repo, "")
	ann.cfg.MaxFile = 5
	ann.open()
	ann.flush()
	ann.write("k.local", "x")
	if err := os.Symlink(ann.path("k.local"), ann.path("big")); err != nil {
		t.Skip(err)
	}
	if got := ann.told(); !slices.Contains(got, "big") {
		t.Errorf("only here: %v", got)
	}
}
