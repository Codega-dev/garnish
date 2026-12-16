package supervise

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"example.com/garnish/app/fixgraft"
	"example.com/garnish/app/fixset"
)

// A review queue lives or dies on this attribution. The first time a
// pre-existing breakage gets blamed on a fix, people stop believing the banner
// and the whole loop is worthless.
func TestDiagnose_BlamesTheRightThing(t *testing.T) {
	broken := errors.New("undefined: Frobnicate")

	// Fails with the fixes, builds without them → a fix is at fault.
	got := diagnose(broken, nil)
	if !strings.Contains(got, "a fix is at fault") {
		t.Errorf("a fix-caused breakage was not attributed to the fix:\n%s", got)
	}

	// Fails both ways → the tree was already broken; say so plainly.
	got = diagnose(broken, errors.New("undefined: Frobnicate"))
	if !strings.Contains(got, "your tree, not the queue") {
		t.Errorf("a pre-existing breakage was not attributed to the tree:\n%s", got)
	}
	if strings.Contains(got, "a fix is at fault") {
		t.Errorf("a pre-existing breakage was blamed on a fix:\n%s", got)
	}
}

// Roots are matched by the module path a go.mod DECLARES, never by "the nearest
// go.mod". A stray go.mod in a home directory would otherwise be accepted as a
// checkout — and then patched.
func TestModuleRoot_MatchesTheDeclaredModuleNotTheNearestGoMod(t *testing.T) {
	base := t.TempDir()
	stray := filepath.Join(base, "stray")
	real := filepath.Join(base, "stray", "somethingelse", "garnish")
	for _, d := range []string{stray, real} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeMod(t, stray, "example.com/not-garnish")
	writeMod(t, real, garnishModule)

	// From inside the real checkout: found, even though a nearer-to-root stray
	// go.mod exists above it.
	got, err := moduleRoot(real, garnishModule)
	if err != nil {
		t.Fatalf("moduleRoot from the checkout: %v", err)
	}
	if got != real {
		t.Errorf("moduleRoot = %q, want %q", got, real)
	}

	// From the stray directory: refused, not silently accepted.
	if got, err := moduleRoot(stray, garnishModule); err == nil {
		t.Errorf("a go.mod declaring another module was accepted as a garnish checkout: %q", got)
	}
}

func TestModuleDecl_ReadsTheModuleLine(t *testing.T) {
	dir := t.TempDir()
	writeMod(t, dir, "example.com/thing")
	if got := moduleDecl(dir); got != "example.com/thing" {
		t.Errorf("moduleDecl = %q", got)
	}
	if got := moduleDecl(filepath.Join(dir, "nope")); got != "" {
		t.Errorf("a directory with no go.mod declared %q", got)
	}
}

// The supervisor must never supervise itself: the child is launched with the
// marker flag on its command line, and re-entering the loop there would fork
// processes forever. There is no opt-out to test — with nothing queued the
// loop runs in-process by construction (see TestShouldRunSelf), so profilers
// and debuggers get one process with nothing to configure.
func TestShouldRun_NeverInsideTheSupervisedChild(t *testing.T) {
	if shouldRun([]string{fixset.SupervisorFlag}) {
		t.Error("the supervised child tried to become a supervisor — that forks forever")
	}
	if !shouldRun(nil) {
		t.Skip("no Go toolchain on PATH, so supervision is correctly declined here")
	}
}

// The headless check is requested by an exact argument; a value-carrying
// form is not the flag and must not trigger a build-only run.
func TestCheckFlagRequested(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want bool
	}{
		{[]string{"--supervise-check"}, true},
		{[]string{"--project", "x", "--supervise-check"}, true},
		{nil, false},
		{[]string{"--perf"}, false},
		{[]string{"--supervise-check=1"}, false},
	} {
		if got := checkFlagRequested(tc.args); got != tc.want {
			t.Errorf("checkFlagRequested(%q) = %v, want %v", tc.args, got, tc.want)
		}
	}
}

// The child's environment is exactly the inherited one — nothing else. The
// supervisor marker never travels through it: it is the fixset.SupervisorFlag
// argument runGUI appends to the child's command line. Neither does the
// build report: it arrives only as the ReportFlag argument, and only when
// there is one.
func TestChildEnv(t *testing.T) {
	t.Setenv("GARNISH_TEST_CHILDENV_SENTINEL", "present")
	env := childEnv()
	if !slices.Contains(env, "GARNISH_TEST_CHILDENV_SENTINEL=present") {
		t.Error("childEnv lost the inherited environment")
	}
	for _, e := range env {
		if strings.Contains(e, ReportFlag) {
			t.Errorf("the build report leaked into the child's environment: %q", e)
		}
		if strings.HasPrefix(e, fixset.SupervisorFlag) {
			t.Errorf("the supervisor marker leaked into the child's environment: %q", e)
		}
	}
	if got := guiArgs(nil, "x"); len(got) != 1 || got[0] != ReportFlag+"x" {
		t.Errorf("guiArgs(nil, \"x\") = %v, want [%q]", got, ReportFlag+"x")
	}
	if got := guiArgs(nil, ""); len(got) != 0 {
		t.Errorf("guiArgs(nil, \"\") = %v, want no element", got)
	}
}

func writeMod(t *testing.T, dir, module string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module "+module+"\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A fix Sync skipped is not in the build, so it must not be shadowed either:
// its "before" would be identical to the current widget (the fix never
// applied), and with a sibling checkout mid-edit its shadow may not even
// compile — which is how one skipped fix once failed the entire GUI build.
// resolveRoots admits exactly the two known checkouts, verified by module
// path — a sibling repo (mci today, anything tomorrow) can never slip into
// sources, so review builds cannot compile, reset, or prune a repo the loop
// does not own.
func TestResolveRoots_VerifiesBothModules(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"garnish", "glimmer", "mci"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeMod(t, filepath.Join(dir, "garnish"), "example.com/garnish")
	writeMod(t, filepath.Join(dir, "glimmer"), "github.com/ricochet2200/glimmer")
	writeMod(t, filepath.Join(dir, "mci"), "example.com/mci")

	roots, err := resolveRoots(filepath.Join(dir, "garnish"), "")
	if err != nil {
		t.Fatalf("resolveRoots: %v", err)
	}
	if len(roots) != 2 || roots["garnish"] != filepath.Join(dir, "garnish") || roots["glimmer"] != filepath.Join(dir, "glimmer") {
		t.Errorf("roots = %v, want exactly garnish+glimmer", roots)
	}

	writeMod(t, filepath.Join(dir, "glimmer"), "example.com/something-else")
	if _, err := resolveRoots(filepath.Join(dir, "garnish"), ""); err == nil {
		t.Error("a glimmer sibling declaring another module must be rejected")
	} else if !strings.Contains(err.Error(), "not a glimmer checkout") {
		t.Errorf("rejection should name the repo, got: %v", err)
	}
}

// With no fix proposed, the build must come from the developer's own checkout,
// not from anything pinned to HEAD.
//
// This is the everyday case — the queue is usually empty — and getting it wrong
// is invisible in exactly the way that wastes a day. The designer previews the
// file on disk while the running page is compiled from the last commit, so a
// layout saved in the designer does not appear, a fix does not take, and
// nothing anywhere reports a problem: both halves are working correctly on
// different code.
func TestPrepare_WithNoFixesBuildsTheDevelopersCheckout(t *testing.T) {
	orig := fetchFixes
	t.Cleanup(func() { fetchFixes = orig })
	fetchFixes = func() ([]fixset.Fix, []fixset.Skip) { return nil, nil }

	dir := t.TempDir()
	sources := map[string]string{
		"garnish": initRepo(t, filepath.Join(dir, "garnish")),
		"glimmer": initRepo(t, filepath.Join(dir, "glimmer")),
	}
	p := prepare(sources)

	for repo, want := range sources {
		if got := p.Roots[repo]; got != want {
			t.Errorf("%s builds from %q, want the developer's checkout %q", repo, got, want)
		}
	}
	if len(p.Fixes) != 0 {
		t.Errorf("fixes = %v, want none — a build with nothing applied must not let a failure be blamed on the queue", p.Fixes)
	}
	if p.Shadowed {
		t.Error("shadowed = true with no fixes applied; there is no before to compare against")
	}
}

// initRepo makes a git repository with one commit and returns its path.
func initRepo(t *testing.T, root string) string {
	t.Helper()
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	gomod := "module example.com/x\n\ngo 1.24.0\n"
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(gomod), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init"}, {"config", "user.email", "t@example.com"}, {"config", "user.name", "t"},
		{"add", "."}, {"commit", "-m", "seed"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	return root
}

// A fix that carries its code is grafted onto the checkout: the build root
// stays the developer's own tree — the one the designer previews — and the
// fix reaches the compiler as data.
func TestPrepare_AContentFixIsGraftedOntoTheCheckout(t *testing.T) {
	dir := t.TempDir()
	garnish := initRepo(t, filepath.Join(dir, "garnish"))
	sources := map[string]string{"garnish": garnish}

	target := filepath.Join(garnish, "go.mod")
	base, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	orig := fetchFixes
	t.Cleanup(func() { fetchFixes = orig })
	fetchFixes = func() ([]fixset.Fix, []fixset.Skip) {
		return []fixset.Fix{{BugID: "b-1", Repo: "garnish", Files: []fixset.File{{
			Path: "go.mod", BaseHash: fixgraft.Hash(base), Content: string(base) + "\n// fixed\n",
		}}}}, nil
	}

	p := prepare(sources)

	if got := p.Roots["garnish"]; got != garnish {
		t.Errorf("built from %q, want the developer's checkout %q", got, garnish)
	}
	if p.Graft == "" {
		t.Fatal("no graft was staged, so the fix cannot reach the compiler")
	}
	if p.From != "graft" {
		t.Errorf("plan From = %q, want graft", p.From)
	}
	if len(p.Fixes) != 1 {
		t.Fatalf("fixes = %+v, want the one that was staged; skips = %+v", p.Fixes, p.Skips)
	}
	// The checkout is read, never written.
	after, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(base) {
		t.Error("preparing a content fix modified the developer's checkout")
	}
}

// A fix that carries only a commit is materialized from git objects and
// grafted like any content fix — one transport whatever the producer
// posted. The window stays the developer's checkout, uncommitted work
// included.
func TestPrepare_ACommitOnlyFixIsGraftedFromItsCommit(t *testing.T) {
	dir := t.TempDir()
	garnish := initRepo(t, filepath.Join(dir, "garnish"))
	sources := map[string]string{"garnish": garnish}

	target := filepath.Join(garnish, "go.mod")
	base, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	// A second commit carrying the fix, the way a producer's fix branch
	// would — then the checkout back at the parent, the way a reviewer's
	// tree sits behind the fix. The commit object stays reachable by SHA.
	writeFile(t, target, string(base)+"\n// fixed\n")
	gitCommit(t, garnish, "fix")
	sha := gitRevParse(t, garnish, "HEAD")
	cmd := exec.Command("git", "reset", "--hard", "HEAD^")
	cmd.Dir = garnish
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git reset: %s", out)
	}

	orig := fetchFixes
	t.Cleanup(func() { fetchFixes = orig })
	fetchFixes = func() ([]fixset.Fix, []fixset.Skip) {
		return []fixset.Fix{{BugID: "b-2", Repo: "garnish", SHA: sha}}, nil
	}

	p := prepare(sources)

	if got := p.Roots["garnish"]; got != garnish {
		t.Errorf("built from %q, want the developer's checkout %q — a commit fix grafts, it is not checked out", got, garnish)
	}
	if p.Graft == "" {
		t.Fatalf("no graft was staged for the commit fix; skips = %+v", p.Skips)
	}
	if p.From != "graft" {
		t.Errorf("plan From = %q, want graft", p.From)
	}
	if len(p.Fixes) != 1 || len(p.Fixes[0].Files) == 0 {
		t.Fatalf("fixes = %+v, want the materialized fix with file contents", p.Fixes)
	}
}

// writeFile writes content to path, creating parents.
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// gitCommit commits everything with a fixed identity for fixture repos.
func gitCommit(t *testing.T, dir, msg string) {
	t.Helper()
	for _, args := range [][]string{
		{"add", "-A"}, {"commit", "-m", msg},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
}

// gitRevParse returns the hash ref points at in dir.
func gitRevParse(t *testing.T, dir, ref string) string {
	t.Helper()
	cmd := exec.Command("git", "rev-parse", ref)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}
