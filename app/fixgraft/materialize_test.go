package fixgraft

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/fixset"
)

// initRepoWith makes a git repository with files committed, returning its
// path. Each entry after the first extends the repo with one more commit, so
// a two-element slice is a base commit plus a fix commit; commitSHAs returns
// each commit's hash in order.
func initRepoWith(t *testing.T, commits ...map[string]string) string {
	t.Helper()
	root := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		} else {
			return strings.TrimSpace(string(out))
		}
		return ""
	}
	run("init")
	run("config", "user.email", "t@example.com")
	run("config", "user.name", "t")
	var shas []string
	for _, files := range commits {
		for name, content := range files {
			p := filepath.Join(root, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if content == "" {
				// Empty content deletes the file in this fixture language.
				if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
				continue
			}
			if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		run("add", "-A")
		run("commit", "-m", "fixture", "--allow-empty")
		shas = append(shas, run("rev-parse", "HEAD"))
	}
	if len(shas) > 0 {
		run("update-ref", "fixes-tip", shas[len(shas)-1])
	}
	return root
}

// fixSHA returns the last commit of a two-commit fixture repo.
func fixSHA(t *testing.T, root string) string {
	t.Helper()
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// A commit-only fix materializes into file contents: the changed file gets
// the parent's hash as its base, a created file gets an empty base.
func TestMaterialize_CommitFixBecomesContent(t *testing.T) {
	root := initRepoWith(t,
		map[string]string{"a.go": "package p\n\nvar A = 1\n"},
		map[string]string{"a.go": "package p\n\nvar A = 2\n", "b.go": "package p\n\nvar B = 1\n"},
	)
	fix := fixset.Fix{BugID: "b-1", Repo: "r", SHA: fixSHA(t, root)}

	got, skips := Materialize(map[string]string{"r": root}, []fixset.Fix{fix})

	if len(skips) != 0 {
		t.Fatalf("skips = %+v, want none", skips)
	}
	if len(got) != 1 || len(got[0].Files) != 2 {
		t.Fatalf("got %+v, want one fix with two files", got)
	}
	byPath := map[string]fixset.File{}
	for _, f := range got[0].Files {
		byPath[f.Path] = f
	}
	a, ok := byPath["a.go"]
	if !ok {
		t.Fatal("materialized fix has no a.go")
	}
	if a.BaseHash != Hash([]byte("package p\n\nvar A = 1\n")) {
		t.Errorf("a.go base = %q, want the hash of the parent content", a.BaseHash)
	}
	if a.Content != "package p\n\nvar A = 2\n" {
		t.Errorf("a.go content = %q, want the fix content", a.Content)
	}
	b, ok := byPath["b.go"]
	if !ok {
		t.Fatal("materialized fix has no b.go")
	}
	if b.BaseHash != "" {
		t.Errorf("b.go base = %q, want empty (the commit creates it)", b.BaseHash)
	}
}

// A SHA with no local objects cannot be built — skipped, never forced.
func TestMaterialize_MissingCommitSkips(t *testing.T) {
	root := initRepoWith(t, map[string]string{"a.go": "x"})
	fix := fixset.Fix{BugID: "b-2", Repo: "r", SHA: "deadbeef"}

	_, skips := Materialize(map[string]string{"r": root}, []fixset.Fix{fix})

	if len(skips) != 1 || skips[0].BugID != "b-2" || !strings.Contains(skips[0].Reason, "no commit recorded") {
		t.Fatalf("skips = %+v, want one 'no commit recorded' skip", skips)
	}
}

// Renames and deletions are unmodellable as content: the whole fix stays
// queued, including the files that would have applied cleanly.
func TestMaterialize_RenameSkipsWholeFix(t *testing.T) {
	root := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	run("init")
	run("config", "user.email", "t@example.com")
	run("config", "user.name", "t")
	// Long, mostly-shared bodies so rename detection fires well above its
	// similarity threshold.
	body := "package p\n\n// " + strings.Repeat("shared prose. ", 40) + "\n\nvar A = 1\n"
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "c.go"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "-A")
	run("commit", "-m", "base")
	run("mv", "a.go", "b.go")
	if err := os.WriteFile(filepath.Join(root, "c.go"), []byte(body+"// touched\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "-A")
	run("commit", "-m", "fix")
	fix := fixset.Fix{BugID: "b-3", Repo: "r", SHA: fixSHA(t, root)}

	got, skips := Materialize(map[string]string{"r": root}, []fixset.Fix{fix})

	if len(got) != 0 {
		t.Fatalf("got %+v, want nothing staged for a rename", got)
	}
	if len(skips) != 1 || !strings.Contains(skips[0].Reason, "rename") {
		t.Fatalf("skips = %+v, want one rename skip", skips)
	}
}

// A fix on a root commit (no parent) materializes every file as a creation.
func TestMaterialize_RootCommitFixCreates(t *testing.T) {
	root := initRepoWith(t, map[string]string{"a.go": "v1"})
	fix := fixset.Fix{BugID: "b-4", Repo: "r", SHA: fixSHA(t, root)}

	got, skips := Materialize(map[string]string{"r": root}, []fixset.Fix{fix})

	if len(skips) != 0 {
		t.Fatalf("skips = %+v, want none", skips)
	}
	if len(got) != 1 || len(got[0].Files) != 1 || got[0].Files[0].BaseHash != "" {
		t.Fatalf("got %+v, want one created file with an empty base", got)
	}
}

// Content fixes and SHA-less fixes pass through Materialize untouched.
func TestMaterialize_ContentFixPassesThrough(t *testing.T) {
	root := initRepoWith(t, map[string]string{"a.go": "x"})
	withFiles := fixset.Fix{BugID: "b-5", Repo: "r", Files: []fixset.File{{Path: "a.go", Content: "y"}}}
	withoutSHA := fixset.Fix{BugID: "b-6", Repo: "r"}

	got, skips := Materialize(map[string]string{"r": root}, []fixset.Fix{withFiles, withoutSHA})

	if len(skips) != 0 {
		t.Fatalf("skips = %+v, want none", skips)
	}
	if len(got) != 2 || len(got[0].Files) != 1 || len(got[1].Files) != 0 {
		t.Fatalf("got %+v, want both fixes through unchanged", got)
	}
}

// A fix for a repo with no checkout configured skips with the repo named.
func TestMaterialize_UnknownRepoSkips(t *testing.T) {
	fix := fixset.Fix{BugID: "b-7", Repo: "r", SHA: "abc123"}

	_, skips := Materialize(map[string]string{}, []fixset.Fix{fix})

	if len(skips) != 1 || !strings.Contains(skips[0].Reason, "no checkout configured") {
		t.Fatalf("skips = %+v, want one unknown-repo skip", skips)
	}
}
