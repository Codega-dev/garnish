package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

// TestIsFixture pins the fixture exemption: a file is a fixture only when
// a directory named testdata sits between the root and the file, judged by
// path elements, not by a substring match.
func TestIsFixture(t *testing.T) {
	if !isFixture("cmd/glimmer-augment/testdata/dropper.glimmer.go") {
		t.Errorf("isFixture(cmd/glimmer-augment/testdata/dropper.glimmer.go) = false, want true")
	}
	if !isFixture("glimmer/cmd/genglimmerbuilders/testdata/fixture/host.glimmer.go") {
		t.Errorf("isFixture(glimmer/cmd/genglimmerbuilders/testdata/fixture/host.glimmer.go) = false, want true")
	}
	if isFixture("cards/palette.glimmer.go") {
		t.Errorf("isFixture(cards/palette.glimmer.go) = true, want false")
	}
	if isFixture("glimmer/inputs/mytestdata.glimmer.go") {
		t.Errorf("isFixture(glimmer/inputs/mytestdata.glimmer.go) = true, want false")
	}
}

// TestChangedGlimmerFilesFindsModifiedAndUntracked pins the -short gate's
// population: against a temp git repo with one committed, one modified and
// one untracked .glimmer.go, only the modified and the untracked file come
// back. Skips when git is unavailable.
func TestChangedGlimmerFilesFindsModifiedAndUntracked(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skipf("git is not available: %v", err)
	}
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init")
	run("config", "commit.gpgsign", "false")
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	page := "package pages\n\nfunc (c *C) Build() {}\n"
	write("same.glimmer.go", page)
	write("modified.glimmer.go", page)
	write("other.go", "package pages\n")
	run("add", ".")
	run("commit", "-m", "base")
	write("modified.glimmer.go", page+"// touched\n")
	write("untracked.glimmer.go", page)
	write("untracked.go", "package pages\n")

	got := changedGlimmerFiles(t, dir)
	var rel []string
	for _, p := range got {
		r, err := filepath.Rel(dir, p)
		if err != nil {
			t.Fatal(err)
		}
		rel = append(rel, filepath.ToSlash(r))
	}
	want := []string{"modified.glimmer.go", "untracked.glimmer.go"}
	if !reflect.DeepEqual(rel, want) {
		t.Errorf("changedGlimmerFiles = %q, want %q", rel, want)
	}
}
