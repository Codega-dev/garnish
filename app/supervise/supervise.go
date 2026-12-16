// Package supervise lets garnish rebuild and relaunch itself, which is what
// makes the fix-review loop's before/after toggle possible.
//
// A fix to glimmer or garnish is compiled code: the only honest way to show
// someone what one does is to build it and run it. So garnish, started from a
// source checkout, first becomes its own supervisor — it exchanges bugs and
// answers with the ticket store (app/bugfeed), syncs the checkout to the
// pending fix queue (app/fixset), builds the GUI, and runs it as a child.
// When that child exits with fixset.RelaunchExitCode, which the before/after
// toggle and the keep/drop actions raise, it does the whole thing again. Any
// other exit status is passed straight through.
//
// **There is one executable.** The supervisor is a mode of garnish, not a
// separate tool: a person running a UI designer should not have to know which
// of two binaries to launch. Run garnish outside a checkout, or without a Go
// toolchain, and Maybe declines — you get the plain GUI, and the review loop
// hides itself because nothing could act on a relaunch request.
//
// A rebuild after a one-line widget change costs a few seconds, which is what
// makes "show me the old one" a real interaction rather than a chore.
package supervise

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"example.com/garnish/app/bugfeed"
	"example.com/garnish/app/fixgraft"
	"example.com/garnish/app/fixset"
	"example.com/garnish/app/fixshadow"
	"example.com/omni/platform"
)

// CheckFlag is the argument that makes garnish sync and build the fix queue,
// report, and exit without opening a window. It is the headless way to prove
// the queue applies and compiles, with no display needed.
const CheckFlag = "--supervise-check"

// Maybe runs garnish under the rebuild loop and reports whether it did.
//
// (code, true) means supervision happened and code is the exit status to leave
// with; the GUI itself ran as a child process. (0, false) means this process
// should go on to be the GUI - either it already IS the supervised child, no
// rebuild was needed, or there is nothing here to rebuild.
//
// When args contains CheckFlag and supervision applies, Maybe only syncs and
// builds (see Check), prints the result, and exits without opening a window.
// When supervision declines, the argument falls through to the GUI, which
// ignores it.
//
// Call it first thing in main, before any window or state is touched.
func Maybe(args []string) (int, bool) {
	if !shouldRun(args) {
		return 0, false
	}
	roots, err := resolveRoots("", "")
	if err != nil {
		// Not a checkout we can rebuild — run the GUI directly rather than
		// refuse to start. The review loop notices and hides itself.
		return 0, false
	}
	if checkFlagRequested(args) {
		bin, err := Check(roots)
		if err != nil {
			fmt.Fprintln(os.Stderr, "garnish:", err)
			return 1, true
		}
		fmt.Println("garnish: built", bin)
		return 0, true
	}
	return run(roots, args)
}

// checkFlagRequested reports whether args contains CheckFlag exactly; a
// "--supervise-check=1" form does not count.
func checkFlagRequested(args []string) bool {
	for _, a := range args {
		if a == CheckFlag {
			return true
		}
	}
	return false
}

// Roots resolves the checkouts the supervisor would patch and build, so a test
// or a headless caller can reach Check without duplicating the lookup.
func Roots() (map[string]string, error) { return resolveRoots("", "") }

// shouldRun gates supervision on the two things it needs: not already being
// the child, and a Go toolchain to build with. There is deliberately no
// opt-out: with nothing queued the loop runs the GUI in-process (see cycle),
// so profiling, debugging, and plain launches already get exactly one
// process with nothing to configure.
func shouldRun(args []string) bool {
	if fixset.Supervised(args) {
		return false
	}
	_, err := exec.LookPath("go")
	return err == nil
}

// run is the supervise-build-launch loop. It returns the exit status and
// whether supervision happened: (code, false) means the caller should go
// on to be the GUI itself.
func run(roots map[string]string, args []string) (int, bool) {
	for i := 0; ; i++ {
		code, self, err := cycle(roots, i, args)
		if err != nil {
			fmt.Fprintln(os.Stderr, "garnish:", err)
			return 1, true
		}
		if self {
			return code, false
		}
		if code != fixset.RelaunchExitCode {
			return code, true
		}
		fmt.Println("garnish: rebuilding…")
	}
}

// Check syncs and builds without running the GUI, returning the built binary's
// path. It is the headless half of a cycle, for a caller that wants to know the
// queue applies and compiles before launching anything.
func Check(roots map[string]string) (string, error) {
	p := prepare(roots)
	report(p.State, p.Fixes, p.Skips)
	bin := filepath.Join(os.TempDir(), "garnish-check.exe")
	if err := buildGUI(p, bin); err != nil {
		return "", err
	}
	return bin, nil
}

// prepare grafts the proposed fixes onto the developer's checkouts and
// generates the pre-fix copies that make an instant before/after possible.
//
// It returns the roots to BUILD from, which are always the developer's own
// checkouts: the window shows the tree being edited — uncommitted work
// included — plus whatever fixes grafted cleanly. Checkouts are only read
// (for go.mod, for hashing fix bases, for git objects) and never written,
// which is why this needs no record of what it touched.
//
// Failing to generate shadows is not fatal: the fixes still build, comparing
// just costs a rebuild instead of being instant.
// plan is what one cycle compiles: which roots, through which graft, and
// what the person should be told about how it was assembled.
type plan struct {
	Roots    map[string]string
	Graft    string // a go build -overlay file staging the grafts; empty for a plain build
	State    fixset.State
	Fixes    []fixset.Fix // what actually reached the build
	Shadowed bool
	Skips    []fixset.Skip
	// From names where Roots came from for the build report:
	// "checkout" (the developer's tree, uncommitted work included), or
	// "graft" (the checkout with fixes grafted on).
	From string
}

func prepare(sources map[string]string) plan {
	st := fixset.Load()
	fixes, skips := fetchFixes()
	live := st.Live(fixes)

	// No live fixes means a plain checkout build. Anything else — a
	// commit-pinned copy of HEAD — is not what the developer is looking
	// at: the designer previews the file on DISK, and a build pinned to
	// the last commit renders a different page from the one being edited.
	// The two disagree in silence until somebody commits, which reads as
	// the designer failing to save. Their own checkout is HEAD plus the
	// work in progress, so it is the code the designer is showing.
	if len(live) == 0 {
		return plan{Roots: sources, State: st, Skips: skips, From: "checkout"}
	}

	// Every fix is grafted onto the checkout: the go command is told to
	// read certain files from elsewhere, so a fix reaches the binary
	// without a branch or a commit, and the build is still the
	// developer's own tree — the one the designer previews. Fixes that
	// arrive as commits only are materialized into content from local
	// git objects first, so there is one transport whatever the
	// producer posted.
	grafted, graftSkips := fixgraft.Materialize(sources, live)
	skips = append(skips, graftSkips...)
	pruneGraftDirs(sources)
	res, err := fixgraft.Stage(GraftDir(sources), sources, grafted)
	if err != nil {
		skips = append(skips, fixset.Skip{Reason: "could not stage the fixes, so this build has none: " + err.Error()})
		return plan{Roots: sources, State: st, Skips: skips, From: "checkout"}
	}
	skips = append(skips, res.Skips...)

	// Shadow only the fixes that actually grafted. A skipped fix is not in
	// the build, so its shadow would compare the current widget with
	// itself and call that "before".
	shadows, shadowSkips, err := fixshadow.Generate(sources, sources, res.Applied)
	if err != nil {
		skips = append(skips, fixset.Skip{Reason: "no instant previews this build: " + err.Error()})
	} else {
		skips = append(skips, shadowSkips...)
	}
	return plan{Roots: sources, Graft: res.Path, State: st, Fixes: res.Applied,
		Shadowed: len(shadows) > 0, Skips: skips, From: "graft"}
}

// GraftDir is where one cycle's staged fix content lives: beside the
// checkouts, so everything this loop generates sits in one place and none
// of it inside a repository. Per-process, so two supervisors staging at
// once cannot interleave each other's grafts; pruneGraftDirs collects
// whatever a dead process left behind.
func GraftDir(sources map[string]string) string {
	return filepath.Join(ReviewDir(sources), fmt.Sprintf("graft-%d", os.Getpid()))
}

// pruneGraftDirs removes sibling graft staging directories older than a
// day — previous runs' leftovers, plus the pre-graft "overlay" directory
// exactly once. Best-effort: a staging area that cannot be listed costs
// nothing, since the next Stage recreates what it needs.
func pruneGraftDirs(sources map[string]string) {
	parent := ReviewDir(sources)
	entries, err := os.ReadDir(parent)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-24 * time.Hour)
	for _, e := range entries {
		name := e.Name()
		if name != "overlay" && !strings.HasPrefix(name, "graft-") {
			continue
		}
		if name == fmt.Sprintf("graft-%d", os.Getpid()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if info.ModTime().After(cutoff) {
			continue
		}
		_ = os.RemoveAll(filepath.Join(parent, name))
	}
}

// ReviewDir is the drawer beside the checkouts where this loop keeps what
// it generates (graft staging). A sibling of the garnish checkout, so it
// is next to the code it mirrors without being inside either repository.
func ReviewDir(sources map[string]string) string {
	root := sources["garnish"]
	if root == "" {
		for _, r := range sources {
			root = r
			break
		}
	}
	return filepath.Join(filepath.Dir(root), "garnish-review")
}

// fetchFixes reads the proposed fixes from the ticket store.
//
// A failure here is reported and stepped over, never fatal. The supervisor's
// job is to get a designer running; a server that is down, unseeded, or simply
// not configured must cost a printed line, not the session. What it does cost
// is the fixes themselves — there is no local copy to fall back on any more,
// and saying so is the whole point of the line.
// fetchFixes reads the proposed-fix queue from the ticket store. A variable so
// a test can drive prepare's root selection without a store to answer it;
// nothing reassigns it outside tests.
var fetchFixes = func() ([]fixset.Fix, []fixset.Skip) {
	feed := bugfeed.FromAppSettings()
	if !feed.Configured() {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), bugfeed.Timeout)
	defer cancel()

	fixes, err := bugfeed.Fixes(ctx, feed)
	if err != nil {
		return nil, []fixset.Skip{{Reason: "could not read fixes from the ticket store, so this build has none: " + err.Error()}}
	}
	return fixes, nil
}

// cycle syncs the checkout to the fix queue and runs the GUI once. It
// returns the GUI's exit status plus whether the caller should run it
// in-process: (code, false) ran a child as before; (code, true) means go
// on to be the GUI in this process.
//
// A plain checkout plan needs no child at all — the running binary already
// embodies that tree, so rebuilding and execing would spend minutes to
// produce the same window. That is what makes supervision free to leave
// on: profilers, debuggers, and plain launches get exactly one process
// with nothing to configure.
func cycle(roots map[string]string, iter int, args []string) (code int, self bool, err error) {
	p := prepare(roots)
	report(p.State, p.Fixes, p.Skips)

	if shouldRunSelf(p) {
		currentReport = &BuildReport{From: p.From, Fixes: len(p.Fixes), Notices: summarizeSkips(p.Skips)}
		return 0, true, nil
	}
	bin := filepath.Join(os.TempDir(), fmt.Sprintf("garnish-build-%d-%d.exe", os.Getpid(), iter))
	if err := buildGUI(p, bin); err != nil {
		if p.From == "checkout" {
			// The tree itself is broken; there is nothing to run.
			return 0, false, err
		}
		// The grafted build failed, not necessarily the working tree: build
		// the developer's own checkout fresh from disk and run that, so
		// uncommitted work stays visible instead of a stale binary. The
		// full output goes
		// to the terminal (capped) because that is where the fix happens;
		// the alert carries fixed text (see downgradeBody) plus the skip
		// shape. When the checkout itself is broken too, the error stands
		// — there is no window that honestly shows the tree.
		downgrade := shortErr(err)
		fmt.Fprintln(os.Stderr, "garnish: review build failed ("+downgrade+"); building your checkout instead")
		fmt.Fprintln(os.Stderr, capLines(err.Error(), 25))
		if ferr := goBuild(roots["garnish"], bin, false, ""); ferr != nil {
			return 0, false, fmt.Errorf("review build failed and the checkout fallback also failed:\n%w\n%v", err, ferr)
		}
		rep := BuildReport{From: "checkout", Downgrade: downgrade, Notices: summarizeSkips(p.Skips)}
		fmt.Fprintln(os.Stderr, "garnish: running your checkout")
		code, err = runGUI(bin, args, rep.Encode())
		return code, false, err
	}
	rep := BuildReport{From: p.From, Fixes: len(p.Fixes), Notices: summarizeSkips(p.Skips)}
	code, err = runGUI(bin, args, rep.Encode())
	return code, false, err
}

// shouldRunSelf reports whether the plan needs no child: a plain checkout
// build is exactly the binary already running. A graft plan always builds
// — its tree (checkout plus fixes) differs from this process by
// construction.
func shouldRunSelf(p plan) bool {
	return p.From == "checkout" && len(p.Fixes) == 0
}

// shortErr condenses a build error to its first line, capped for terminal
// display. The window never shows it — the downgrade alert is fixed text.
func shortErr(err error) string {
	s := err.Error()
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSpace(s)
	if len(s) > 160 {
		s = s[:157] + "..."
	}
	return s
}

// goErrorLine matches "path/file.go:123" — the actionable unit of Go
// compiler output, as opposed to its "# package" header or blank lines.
var goErrorLine = regexp.MustCompile(`\.go:[0-9]+`)

// firstGoError pulls the actionable line out of go build output: the first
// line naming a file and line number. Falls back to the first non-empty,
// non-header line when nothing matches (a linker error, a usage error).
// Empty when the output carries nothing readable at all.
func firstGoError(out string) string {
	fallback := ""
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if goErrorLine.MatchString(line) {
			return line
		}
		if fallback == "" {
			fallback = line
		}
	}
	return fallback
}

// capLines trims output to n lines for terminal display that must stay
// scannable — the full text is already in the build log path by then.
func capLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) <= n {
		return s
	}
	return strings.Join(lines[:n], "\n") + fmt.Sprintf("\n…(%d more lines)", len(lines)-n)
}

// summarizeSkips compresses skip reasons into alert-sized lines: counts by
// kind, not the full terminal list. Fixes that never reached the build are
// the ones that change what the reviewer compares.
func summarizeSkips(skips []fixset.Skip) []string {
	var unapplied, redraft, nocommit int
	var stagefail bool
	for _, s := range skips {
		switch {
		case strings.Contains(s.Reason, "could not stage"):
			stagefail = true
		case strings.Contains(s.Reason, "redraft"):
			redraft++
		case strings.Contains(s.Reason, "does not apply"):
			unapplied++
		case strings.Contains(s.Reason, "no commit recorded"):
			nocommit++
		}
	}
	var out []string
	if stagefail {
		out = append(out, "Fixes could not be staged — running your checkout without them.")
	}
	if redraft > 0 {
		out = append(out, fmt.Sprintf("%d fix%s need%s a content redraft.", redraft, pluralFix(redraft), verbFix(redraft)))
	}
	if unapplied > 0 {
		out = append(out, fmt.Sprintf("%d proposed fix%s not in this build.", unapplied, pluralFix(unapplied)))
	}
	if nocommit > 0 {
		out = append(out, fmt.Sprintf("%d fix%s skipped (no commit recorded).", nocommit, pluralFix(nocommit)))
	}
	return out
}

func verbFix(n int) string {
	if n == 1 {
		return "s"
	}
	return ""
}

func pluralFix(n int) string {
	if n == 1 {
		return ""
	}
	return "es"
}

// buildGUI builds the GUI with the current fix set. When that fails it rebuilds
// with every fix withdrawn, so it can say which of the two things went wrong —
// a bad graft, or a tree that was already broken. Getting this backwards is how
// a review queue loses a person's trust: the first time a pre-existing breakage
// is blamed on a fix, they stop believing the banner.
//
// The fix-free comparison is free: the same roots with no graft IS the tree
// without the fixes.
func buildGUI(p plan, bin string) error {
	withFixes := goBuild(p.Roots["garnish"], bin, p.Shadowed, p.Graft)
	if withFixes == nil {
		return nil
	}
	if len(p.Fixes) == 0 {
		return fmt.Errorf("the build is broken with no fixes applied — this is your tree, not the fixes:\n%w", withFixes)
	}
	withoutFixes := goBuild(p.Roots["garnish"], bin, false, "")
	return errors.New(diagnose(withFixes, withoutFixes))
}

// diagnose explains a failed build in the only terms that matter to someone
// deciding whether to trust the queue: was it the fixes, or was the tree
// already broken underneath them? Either way it leads with the actionable
// line — the file and error to fix — because "your tree is broken, good
// luck" sends people hunting through a terminal they may never reopen.
func diagnose(withFixes, withoutFixes error) string {
	if withoutFixes != nil {
		return "the build is broken (" + firstGoError(withoutFixes.Error()) + ") with AND without the pending fixes — this is your tree, not the queue. " +
			"Fix the tree and run again; the fixes are still queued.\n" + withoutFixes.Error()
	}
	return "the build fails (" + firstGoError(withFixes.Error()) + ") with the pending fixes applied but succeeds without them, so a fix is at fault. " +
		"They have been withdrawn and stay queued for review.\n" + withFixes.Error()
}

// goBuild compiles the designer out of root.
//
// The fixshadow build tag goes on ONLY when shadows were generated, and that is
// load-bearing rather than tidy. The checked-in registry is `//go:build
// !fixshadow`, and the generated one that replaces it is written by
// fixshadow.Generate; tagging a build that generated nothing therefore excludes
// every file in the package and fails with "build constraints exclude all Go
// files" — a message that names neither the tag nor the fix.
func goBuild(root, bin string, shadowed bool, overlay string) error {
	args := []string{"build"}
	if shadowed {
		args = append(args, "-tags", fixshadow.BuildTag)
	}
	// The graft reaches the compiler through Go's own -overlay flag (the
	// word "overlay" here means only that flag): grafted files are read
	// from elsewhere without being written anywhere. It applies to `go
	// build`, which is one reason the supervisor builds a binary and
	// execs it: overlays are documented not to reach a program run
	// through `go run`.
	if overlay != "" {
		args = append(args, "-overlay", overlay)
	}
	args = append(args, "-o", bin, "./cmd/garnish")
	cmd := exec.Command("go", args...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s", strings.TrimSpace(string(out)))
	}
	return nil
}

// guiArgs prepends the build report argument (ReportFlag+report) to the
// user's argv for the child GUI. An empty report returns args unchanged;
// otherwise the result is a new slice and args is never modified.
func guiArgs(args []string, report string) []string {
	if report == "" {
		return args
	}
	out := make([]string, 0, len(args)+1)
	out = append(out, ReportFlag+report)
	return append(out, args...)
}

// childEnv is the supervised GUI child's environment: everything inherited
// from the parent, via platform.Environ, and nothing else. The marker saying
// something is listening for RelaunchExitCode is NOT in it — it travels as
// the fixset.SupervisorFlag argument runGUI appends to the child's command
// line, an argument rather than an environment variable; neither is the
// build report, which guiArgs carries as a ReportFlag argument.
func childEnv() []string {
	return platform.Environ()
}

func runGUI(bin string, args []string, report string) (int, error) {
	// Tell the GUI what it was built from, as one ReportFlag argument, so
	// launch-time problems surface in the main-page alert instead of living
	// only in the terminal. Empty carries nothing — a plain checkout build
	// stays silent. SupervisorFlag rides after the forwarded args the same
	// way: the marker that says something is listening for
	// RelaunchExitCode is an argument, never an environment entry — see
	// fixset.Supervised.
	childArgs := append(append([]string(nil), guiArgs(args, report)...), fixset.SupervisorFlag)
	cmd := exec.Command(bin, childArgs...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Env = childEnv()
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	if err != nil {
		return 0, fmt.Errorf("running the GUI: %w", err)
	}
	return 0, nil
}

// report tells the developer what this build contains before it starts, so the
// window they are about to look at is never ambiguous.
func report(st fixset.State, fixes []fixset.Fix, skips []fixset.Skip) {
	live := st.Live(fixes)
	switch {
	case st.Off && len(fixes) > 0:
		fmt.Printf("garnish: %d fix(es) withdrawn — this is the BEFORE build\n", len(fixes))
	case len(live) > 0:
		fmt.Printf("garnish: building your checkout with %d grafted fix(es):\n", len(live))
		for _, f := range live {
			fmt.Printf("  · %s — %s\n", f.Component, f.Summary)
		}
	default:
		fmt.Println("garnish: no fixes proposed")
	}
	for _, s := range skips {
		fmt.Printf("  ! skipped: %s\n", s.Reason)
	}
}

// Module paths the two checkouts must declare. Roots are matched by these
// rather than by "the nearest go.mod", because a stray go.mod in a home
// directory would otherwise be accepted as a checkout and then patched.
const (
	garnishModule = "example.com/garnish"
	glimmerModule = "github.com/ricochet2200/glimmer"
)

// resolveRoots locates the two checkouts. garnish defaults to the nearest
// enclosing directory whose go.mod declares the garnish module; glimmer to its
// ../glimmer sibling, which is where garnish's replace directive already
// points. Both are verified by module path before anything is applied to them.
func resolveRoots(garnishRoot, glimmerRoot string) (map[string]string, error) {
	if garnishRoot == "" {
		wd, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		garnishRoot, err = moduleRoot(wd, garnishModule)
		if err != nil {
			return nil, err
		}
	}
	if glimmerRoot == "" {
		glimmerRoot = filepath.Join(filepath.Dir(garnishRoot), "glimmer")
	}
	roots := map[string]string{"garnish": garnishRoot, "glimmer": glimmerRoot}
	for name, want := range map[string]string{"garnish": garnishModule, "glimmer": glimmerModule} {
		if got := moduleDecl(roots[name]); got != want {
			return nil, fmt.Errorf("%s is not a %s checkout (its go.mod declares %q) — pass -%s",
				roots[name], name, got, name)
		}
	}
	return roots, nil
}

// moduleRoot walks up from dir for the first directory whose go.mod declares
// the wanted module path.
func moduleRoot(dir, want string) (string, error) {
	for {
		if moduleDecl(dir) == want {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no %s checkout at or above the working dir (so there is nothing to rebuild)", want)
		}
		dir = parent
	}
}

// moduleDecl reads the module path a directory's go.mod declares, or "" when
// there is no readable go.mod with a module line.
func moduleDecl(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}
