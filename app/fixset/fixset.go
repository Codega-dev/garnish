// Package fixset describes the fixes a review build contains, and the one
// preference the developer holds about it.
//
// It is what is left of a package that used to own much more. It held a queue
// of pending fixes, questions awaiting an answer, and answers awaiting a push —
// a local mirror of ticket state, kept in step by a merge whose failure modes
// were the loop's worst bugs, up to and including asking someone the same
// question they had just answered. Bugs now come from the ticket store on every
// cycle and decisions go straight back to it, so the mirror is gone.
//
// It also applied each fix as an uncommitted change to the developer's own
// checkout, which is why it once needed a record of every file it wrote and the
// hash it left there: to revert without destroying an edit made in the
// meantime. Review builds graft fixes at compile time now (see app/fixgraft),
// writing nothing to the checkout until a fix is kept, so the bookkeeping
// that protected them has no subject.
//
// A fix only reaches a build after mci's bug-fix worker has driven it through
// the conformance+build+test gate, so nothing here is speculative: the question
// a human answers is "is this right?", never "does it compile?".
//
// **invariant:** Load never fails — a missing, unreadable, or partial file
// yields a zero-value State.
package fixset

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// SupervisorFlag is passed by garnish-dev on the command line of the GUI it
// launches, so the GUI can tell whether anything is listening for
// RelaunchExitCode.
//
// Without it, every action in the review loop that needs a rebuild — the
// before/after toggle, and dropping a fix — exits a process nobody will restart.
// From the developer's chair that is indistinguishable from a crash, so the loop
// hides itself entirely rather than offer a control it cannot complete.
const SupervisorFlag = "--garnish-dev-supervised"

// Supervised reports whether this process was launched by garnish-dev and can
// therefore ask for a rebuild: true exactly when args (the process's argv
// after the program name) carries SupervisorFlag.
func Supervised(args []string) bool {
	for _, a := range args {
		if a == SupervisorFlag {
			return true
		}
	}
	return false
}

// RelaunchExitCode is the status the GUI exits with to ask its supervisor to
// rebuild and relaunch it — what the before/after toggle and the keep/drop
// actions both trigger. Picked well clear of the codes the Go runtime (1, 2)
// and a panic (2) produce, so an ordinary crash never loops the supervisor.
const RelaunchExitCode = 90

// Fix is one gated fix awaiting a keep/drop decision.
type Fix struct {
	BugID     string `json:"bugId"`
	Repo      string `json:"repo"`      // "glimmer" | "garnish" — selects which checkout it belongs to
	Path      string `json:"path"`      // repo-relative, slash-separated
	Component string `json:"component"` // catalog path ("glimmer/display/alert") — what the preview builds
	Rule      string `json:"rule"`
	Summary   string `json:"summary"` // one line, human-facing
	Patch     string `json:"patch"`   // unified diff, as conffix's Propose returns it

	// SHA is the commit the fix lives on, on the producer's fix branch. It is
	// provenance and a fallback transport in one: grafts share an object
	// database with the developer's own checkout, so this commit is
	// readable with no remote, no push, and no second copy of the
	// repository, and a fix that carries no Files is materialized from
	// it (see app/fixgraft). Producers attach Files going forward; SHA
	// stays so an approved fix lands the commit that was built and
	// looked at.
	//
	// Empty when the producer recorded none, in which case the fix can still be
	// read as a patch on the ticket but cannot be built for comparison.
	SHA string `json:"sha,omitempty"`

	// Files carries the fix as CONTENT: what each touched file should contain,
	// and what it contained when the fix was drafted. It is what app/fixgraft
	// compiles through `go build -overlay`, which needs no branch and no
	// commit — the fix reaches a binary as data rather than as git history,
	// and lands as the same bytes the compiler read.
	//
	// Producers attach Files; a fix that arrives with only SHA is
	// materialized into Files from local git objects before staging. A fix
	// with neither Files nor SHA can be read on the ticket but not built.
	Files []File `json:"files,omitempty"`

	// Scene is the glimmer/scenes name of the widget STATE this bug is about
	// ("textinput-label-required"), when the producer recorded one. Component
	// alone only says which widget, and a widget built with its default
	// constructor frequently does not exhibit the defect — a finding about a
	// required label is invisible on a TextInput that has no label. Empty
	// falls back to the default construction, which is all a conformance
	// finding (about source, not about a state) ever needs.
	Scene string `json:"scene,omitempty"`
}

// Skip records a fix that did not reach the build, and why.
//
// A skip is not an error: the build proceeds without that fix and the human is
// told which one is missing, which is the only honest thing to do when a fix
// cannot be prepared. Silence here would read as a fix that was reviewed and
// found fine.
type Skip struct {
	BugID  string
	Reason string
}

// State is the developer's own preference about the review build. It is the
// only thing in this loop that is neither derivable from the ticket store nor
// from git, which is why it is the only thing still written to disk.
type State struct {
	Off bool `json:"off"` // global before/after toggle: true = build with NO fixes
}

// Live is the set of fixes to compile into the next build: the ones handed in,
// or none at all when the developer has flipped the toggle to "before".
//
// The toggle is deliberately global — per-fix toggling would cost a rebuild per
// combination.
func (s State) Live(fixes []Fix) []Fix {
	if s.Off {
		return nil
	}
	return fixes
}

// Load reads the preference, returning a usable zero-value State for a missing
// or corrupt file.
func Load() State {
	var s State
	data, err := os.ReadFile(Path())
	if err != nil {
		return State{}
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return State{}
	}
	return s
}

// Save writes s, creating the parent directory.
func Save(s State) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	p := Path()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o644)
}

// Path is the file location: <user-config-dir>/garnish/fixset.json, mirroring
// app/appsettings. A platform with no resolvable config dir falls back to the
// working dir.
func Path() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "garnish-fixset.json"
	}
	return filepath.Join(dir, "garnish", "fixset.json")
}

// File is one file a fix rewrites, carried as content rather than as a diff.
//
// BaseHash is what the file contained when the fix was drafted, and it is the
// whole safety mechanism: a build only swaps the file in when the developer's
// copy still hashes to it. A diff would instead be re-matched by context at
// apply time and could land somewhere subtly different from where it was
// tested — content plus a base is unambiguous in a way a patch is not.
//
// An empty BaseHash means the fix CREATES this file, so the check inverts: the
// path must not exist yet.
type File struct {
	Path     string `json:"path"`     // repo-relative, slash-separated
	BaseHash string `json:"baseHash"` // fixgraft.Hash of the pre-fix content; empty = new file
	Content  string `json:"content"`  // the whole file, post-fix
}
