package fixgraft

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/fixset"
)

// checkout writes a source tree and returns its root.
func checkout(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for path, content := range files {
		p := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func fixFor(root, path, content string) fixset.File {
	base, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil {
		return fixset.File{Path: path, Content: content}
	}
	return fixset.File{Path: path, BaseHash: Hash(base), Content: content}
}

// readOverlay decodes the emitted JSON into disk→backing pairs.
func readOverlay(t *testing.T, path string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct{ Replace map[string]string }
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Replace
}

// The point of the whole mechanism: the compiler sees the fixed file while the
// checkout still holds the original. Everything else here is a detail of that.
//
// It really compiles, because the overlay's value is entirely in what the go
// command does with it — a test that only inspected the JSON would pass just as
// happily if the schema were wrong.
func TestStage_TheCompilerSeesTheFixAndTheCheckoutDoesNot(t *testing.T) {
	root := checkout(t, map[string]string{
		"go.mod":     "module example.com/subject\n\ngo 1.24.0\n",
		"main.go":    "package main\n\nfunc main() { println(answer()) }\n",
		"pkg/pkg.go": "package main\n\nfunc answer() int { return 1 }\n",
	})
	// One package, two files: the fix rewrites the second.
	os.Remove(filepath.Join(root, "pkg", "pkg.go"))
	if err := os.WriteFile(filepath.Join(root, "answer.go"),
		[]byte("package main\n\nfunc answer() int { return 1 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	fixed := "package main\n\nfunc answer() int { return 2 }\n"
	fix := fixset.Fix{BugID: "bug-1", Repo: "subject",
		Files: []fixset.File{fixFor(root, "answer.go", fixed)}}

	res, err := Stage(t.TempDir(), map[string]string{"subject": root}, []fixset.Fix{fix})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Applied) != 1 || len(res.Skips) != 0 {
		t.Fatalf("applied=%d skips=%v, want the fix staged cleanly", len(res.Applied), res.Skips)
	}

	// The checkout is untouched — the whole promise of building through an overlay.
	onDisk, err := os.ReadFile(filepath.Join(root, "answer.go"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(onDisk), "return 2") {
		t.Fatal("staging wrote the fix into the developer's checkout")
	}

	bin := filepath.Join(t.TempDir(), "subject.exe")
	build := exec.Command("go", "build", "-overlay", res.Path, "-o", bin, ".")
	build.Dir = root
	build.Env = childGoEnv(root)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build -overlay: %v\n%s", err, out)
	}
	out, err := exec.Command(bin).CombinedOutput()
	if err != nil {
		t.Fatalf("running the built binary: %v\n%s", err, out)
	}
	if got := strings.TrimSpace(string(out)); got != "2" {
		t.Errorf("the binary printed %q, want \"2\" — it compiled the checkout, not the overlay", got)
	}
}

// A file the developer has edited since the fix was drafted is the case that
// decides whether this design is safe. Git's cherry-pick would try a 3-way
// merge; this refuses, because a merged fix is not the fix the human approved.
func TestStage_ADriftedFileIsSkippedNotMerged(t *testing.T) {
	root := checkout(t, map[string]string{"a.go": "package p\n\nvar A = 1\n"})
	fix := fixset.Fix{BugID: "bug-2", Repo: "subject",
		Files: []fixset.File{fixFor(root, "a.go", "package p\n\nvar A = 2\n")}}

	// The developer edits the file after the fix was drafted.
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("package p\n\nvar A = 99\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Stage(t.TempDir(), map[string]string{"subject": root}, []fixset.Fix{fix})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Applied) != 0 {
		t.Error("a fix drafted against a file that has since changed was applied anyway")
	}
	if len(res.Skips) != 1 || !strings.Contains(res.Skips[0].Reason, "changed since") {
		t.Fatalf("skips = %+v, want one naming the drift", res.Skips)
	}
	if res.Skips[0].BugID != "bug-2" {
		t.Errorf("the skip names bug %q, so the UI cannot say which fix is missing", res.Skips[0].BugID)
	}
	if res.Path != "" {
		t.Error("an overlay was emitted for a build with nothing staged")
	}
}

// Whole or nothing. A fix that touches two files and finds one of them drifted
// must not leave the other in the overlay: the build would then contain half of
// something nobody proposed, which compiles and is wrong in a way no one is
// looking for.
func TestStage_AFixWithOneDriftedFileStagesNeither(t *testing.T) {
	root := checkout(t, map[string]string{
		"a.go": "package p\n\nvar A = 1\n",
		"b.go": "package p\n\nvar B = 1\n",
	})
	fix := fixset.Fix{BugID: "bug-3", Repo: "subject", Files: []fixset.File{
		fixFor(root, "a.go", "package p\n\nvar A = 2\n"),
		fixFor(root, "b.go", "package p\n\nvar B = 2\n"),
	}}
	if err := os.WriteFile(filepath.Join(root, "b.go"), []byte("package p\n\nvar B = 99\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Stage(t.TempDir(), map[string]string{"subject": root}, []fixset.Fix{fix})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Applied) != 0 || res.Path != "" {
		t.Fatalf("applied=%v path=%q — half a fix reached the overlay", res.Applied, res.Path)
	}
}

// One bad fix must not cost the others, exactly as a conflicting cherry-pick
// does not today.
func TestStage_OneSkippedFixDoesNotBlockTheRest(t *testing.T) {
	root := checkout(t, map[string]string{
		"a.go": "package p\n\nvar A = 1\n",
		"b.go": "package p\n\nvar B = 1\n",
	})
	good := fixset.Fix{BugID: "good", Repo: "subject",
		Files: []fixset.File{fixFor(root, "a.go", "package p\n\nvar A = 2\n")}}
	stale := fixset.Fix{BugID: "stale", Repo: "subject",
		Files: []fixset.File{{Path: "b.go", BaseHash: Hash([]byte("something else")), Content: "x"}}}

	res, err := Stage(t.TempDir(), map[string]string{"subject": root}, []fixset.Fix{good, stale})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Applied) != 1 || res.Applied[0].BugID != "good" {
		t.Fatalf("applied = %+v, want just the good fix", res.Applied)
	}
	if len(res.Skips) != 1 || res.Skips[0].BugID != "stale" {
		t.Fatalf("skips = %+v, want just the stale one", res.Skips)
	}
	if got := readOverlay(t, res.Path); len(got) != 1 {
		t.Errorf("overlay has %d entries, want only the good fix's file", len(got))
	}
}

// A fix may create a file. The base check inverts: an empty BaseHash asserts the
// path does not exist yet, so a fix that would silently clobber something the
// developer added under the same name is refused.
func TestStage_ANewFileIsCreatedButNeverClobbers(t *testing.T) {
	root := checkout(t, map[string]string{"a.go": "package p\n"})
	fix := fixset.Fix{BugID: "bug-4", Repo: "subject",
		Files: []fixset.File{{Path: "new.go", Content: "package p\n\nvar N = 1\n"}}}

	res, err := Stage(t.TempDir(), map[string]string{"subject": root}, []fixset.Fix{fix})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Applied) != 1 {
		t.Fatalf("a new file was not staged: %+v", res.Skips)
	}

	// Now the developer has a file of their own at that path.
	if err := os.WriteFile(filepath.Join(root, "new.go"), []byte("package p\n\nvar Mine = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = Stage(t.TempDir(), map[string]string{"subject": root}, []fixset.Fix{fix})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Applied) != 0 || len(res.Skips) != 1 {
		t.Fatalf("a fix creating an existing path was allowed through: applied=%+v skips=%+v", res.Applied, res.Skips)
	}
	if !strings.Contains(res.Skips[0].Reason, "already exists") {
		t.Errorf("skip reason = %q, want it to say the file already exists", res.Skips[0].Reason)
	}
}

// Landing writes the bytes that were built, and checks before it writes.
func TestLand_WritesWhatWasBuiltAndRefusesOnDrift(t *testing.T) {
	root := checkout(t, map[string]string{"a.go": "package p\n\nvar A = 1\n"})
	fixed := "package p\n\nvar A = 2\n"
	fix := fixset.Fix{BugID: "bug-5", Repo: "subject",
		Files: []fixset.File{fixFor(root, "a.go", fixed)}}

	if err := Land(root, fix); err != nil {
		t.Fatalf("Land: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(root, "a.go"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != fixed {
		t.Errorf("landed %q, want the exact content that was built", got)
	}

	// The same fix no longer applies: its base is gone (it is now the fixed
	// content), so a second land must refuse rather than write again.
	if err := Land(root, fix); err == nil {
		t.Error("landing a fix whose base no longer matches succeeded; it must refuse")
	}
}

// A multi-file land is verified in full first — this is the one write into a
// tree someone works in, and half of it would be the worst available outcome.
func TestLand_ChecksEveryFileBeforeWritingAny(t *testing.T) {
	root := checkout(t, map[string]string{
		"a.go": "package p\n\nvar A = 1\n",
		"b.go": "package p\n\nvar B = 1\n",
	})
	fix := fixset.Fix{BugID: "bug-6", Repo: "subject", Files: []fixset.File{
		fixFor(root, "a.go", "package p\n\nvar A = 2\n"),
		fixFor(root, "b.go", "package p\n\nvar B = 2\n"),
	}}
	if err := os.WriteFile(filepath.Join(root, "b.go"), []byte("package p\n\nvar B = 99\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := Land(root, fix); err == nil {
		t.Fatal("Land succeeded with a drifted file")
	}
	a, err := os.ReadFile(filepath.Join(root, "a.go"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(a), "= 2") {
		t.Error("a.go was written even though the land was refused — the check must precede every write")
	}
}

// The hash is the joint between two repositories that never import each other:
// mci computes it over the file it found, garnish recomputes it over the
// developer's copy, and a fix is compiled in only when they agree. Nothing but
// this pins them together, so the value is asserted literally on both sides —
// mci's conffix.HashContent has the identical test. "Both call sha256" is the
// kind of agreement that drifts the moment one side adds a prefix, a trailing
// newline, or base64 instead of hex.
func TestHash_IsThePrefixedHexDigestTheProducerAlsoComputes(t *testing.T) {
	// echo -n "" | sha256sum
	const emptySHA256 = "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	if got := Hash(nil); got != emptySHA256 {
		t.Errorf("Hash(nil) = %q, want %q — the producer computes this value", got, emptySHA256)
	}
	if got := Hash([]byte("")); got != emptySHA256 {
		t.Errorf("Hash(empty) = %q, want %q", got, emptySHA256)
	}
	if !strings.HasPrefix(Hash([]byte("x")), HashPrefix) {
		t.Error("the digest lost its algorithm prefix, which is what makes a future change readable")
	}
}

// childGoEnv returns the environment for a child `go` command run in dir.
//
// The gate builds with GOFLAGS=-modfile=go.gate.mod so the checkout resolves
// its siblings to the plan's worktrees. That flag names a file in the module
// root, so a child build in any other directory (a TempDir fixture with its
// own go.mod) fails with "go: open go.gate.mod: no such file or directory".
// A relative -modfile the child directory does not contain is dropped; the
// fixture has its own module. When the child directory holds the modfile
// (the real checkout under the gate) the flags pass through untouched.
func childGoEnv(dir string) []string {
	env := os.Environ()
	goflagsIdx := -1
	var flags string
	for i, kv := range env {
		if strings.HasPrefix(kv, "GOFLAGS=") {
			goflagsIdx = i
			flags = strings.TrimPrefix(kv, "GOFLAGS=")
			break
		}
	}
	if goflagsIdx == -1 || strings.TrimSpace(flags) == "" {
		return env
	}
	toks := strings.Fields(flags)
	kept := make([]string, 0, len(toks))
	modfile := ""
	bareModfile := false
	for _, t := range toks {
		switch {
		case bareModfile:
			modfile = t
			bareModfile = false
		case t == "-modfile":
			bareModfile = true
		case strings.HasPrefix(t, "-modfile="):
			modfile = strings.TrimPrefix(t, "-modfile=")
		default:
			kept = append(kept, t)
		}
	}
	if modfile == "" {
		return env
	}
	candidate := modfile
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(dir, modfile)
	}
	if st, err := os.Stat(candidate); err == nil && !st.IsDir() &&
		filepath.Clean(filepath.Dir(candidate)) == filepath.Clean(dir) {
		return env
	}
	out := make([]string, 0, len(env))
	for i, kv := range env {
		if i == goflagsIdx {
			if len(kept) == 0 {
				continue
			}
			kv = "GOFLAGS=" + strings.Join(kept, " ")
		}
		out = append(out, kv)
	}
	return out
}
