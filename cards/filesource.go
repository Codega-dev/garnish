package cards

import (
	"os"
	"path/filepath"
	"sync"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/localfs"
	"example.com/garnish/app/omnifs"
	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/files"
)

// Built-in file-source names. These are the labels a "which source / repo"
// dropdown shows; FileBrowser.SetSource takes one of them.
const (
	SourceOmniFiles = "omni Files (B2)" // the @scoped Files block, B2-backed
	SourceGit       = "Git"             // the git plugin (worktree drafts)
	SourceLocal     = "Local disk"      // on-disk localfs (desktop only)
	SourceDemo      = "Demo"            // in-memory sample project
)

// FileSource is a named, selectable file backend the FileBrowser can bind to.
// New builds a fresh files.FS (pulling any auth from appsettings) plus the
// explorer root path that backend wants — "/" for the server stores, the
// working directory for local disk.
//
// **invariant:** New is pure w.r.t. the registry — it constructs a backend on
// each call and never mutates global registration state.
type FileSource struct {
	Name string
	New  func() (fs files.FS, root string)
}

var (
	fileSourcesMu   sync.Mutex
	fileSources     = map[string]FileSource{}
	fileSourceOrder []string
)

// RegisterFileSource adds (or replaces) a selectable source. Called from init()
// for the built-ins; consumers can register their own (e.g. a second git repo).
func RegisterFileSource(s FileSource) {
	fileSourcesMu.Lock()
	defer fileSourcesMu.Unlock()
	if _, dup := fileSources[s.Name]; !dup {
		fileSourceOrder = append(fileSourceOrder, s.Name)
	}
	fileSources[s.Name] = s
}

// FileSourceNames returns the registered source names in registration order —
// suitable for populating a dropdown.
func FileSourceNames() []string {
	fileSourcesMu.Lock()
	defer fileSourcesMu.Unlock()
	out := make([]string, len(fileSourceOrder))
	copy(out, fileSourceOrder)
	return out
}

// NewFileSource builds the files.FS + explorer root for a registered source
// name. ok is false for an unknown name.
func NewFileSource(name string) (fs files.FS, root string, ok bool) {
	fileSourcesMu.Lock()
	s, found := fileSources[name]
	fileSourcesMu.Unlock()
	if !found {
		return nil, "", false
	}
	fsys, r := s.New()
	return fsys, r, true
}

func init() {
	RegisterFileSource(FileSource{Name: SourceOmniFiles, New: func() (files.FS, string) {
		cfg := appsettings.Load()
		return omnifs.NewFilesFS(gql.New(gql.CurrentServerURL(), cfg.DataToken())), "/"
	}})
	RegisterFileSource(FileSource{Name: SourceGit, New: func() (files.FS, string) {
		cfg := appsettings.Load()
		return omnifs.NewGitPluginFS(gql.CurrentServerURL(), cfg.DataToken()), "/"
	}})
	RegisterFileSource(FileSource{Name: SourceLocal, New: func() (files.FS, string) {
		cwd, err := os.Getwd()
		if err != nil {
			cwd = "."
		}
		return localfs.New(), filepath.ToSlash(cwd)
	}})
	RegisterFileSource(FileSource{Name: SourceDemo, New: func() (files.FS, string) {
		return demoProjectFS(), "/"
	}})
}
