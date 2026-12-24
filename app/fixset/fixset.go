package fixset

// Fix is one gated fix awaiting a keep/drop decision.
type Fix struct {
	BugID     string `json:"bugId"`
	Repo      string `json:"repo"`      // "glimmer" | "garnish" — selects which checkout it belongs to
	Path      string `json:"path"`      // repo-relative, slash-separated
	Component string `json:"component"` // catalog path ("glimmer/display/alert") — what the preview builds
	Rule      string `json:"rule"`
	Summary   string `json:"summary"` // one line, human-facing
	Patch     string `json:"patch"`   // unified diff, as conffix's Propose returns it

	// SHA is the commit the fix lives on, on the producer's fix branch.
	// Empty when the producer recorded none.
	SHA string `json:"sha,omitempty"`

	// Files carries the fix as CONTENT: what each touched file should
	// contain, and what it contained when the fix was drafted.
	Files []File `json:"files,omitempty"`

	// Scene is the glimmer/scenes name of the widget STATE this bug is
	// about ("textinput-label-required"), when the producer recorded one.
	Scene string `json:"scene,omitempty"`
}

// Skip records a fix that did not reach the build, and why.
type Skip struct {
	BugID  string
	Reason string
}

// File is one file a fix rewrites, carried as content rather than as a diff.
//
// BaseHash is what the file contained when the fix was drafted. An empty
// BaseHash means the fix CREATES this file.
type File struct {
	Path     string `json:"path"`     // repo-relative, slash-separated
	BaseHash string `json:"baseHash"` // hash of the pre-fix content; empty = new file
	Content  string `json:"content"`  // the whole file, post-fix
}
