// Package session persists where the developer was — the open project, the
// open nav-rail destination, and the document the designer had active — so
// relaunching the app puts them back rather than at the front door.
//
// It exists for the fix-review loop: judging a fix means rebuilding and
// restarting the app (see cmd/garnish-dev), and a restart that loses your place
// turns "show me the old one" from a glance into a chore. Restoring is what
// makes the before/after flip cheap enough to actually use.
//
// State is written as it changes rather than on exit, so it survives a crash
// and a supervisor relaunch identically, and there is no shutdown hook to miss.
//
// **invariant:** Load never fails — a missing, unreadable, or partial file
// yields a zero-value State, which restores as "no document, first
// destination".
//
// **invariant:** places in a folder that several people have one after another
// ([SetPerson]) are each person's own: nobody gets the tab or the document of
// whoever was signed in before.
package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"example.com/garnish/app/userconfig"
)

// State is the persisted place-marker.
type State struct {
	// Tab is the nav-rail destination index. Index rather than name because
	// the rail is designer-authored: a renamed destination should still restore.
	Tab int `json:"tab"`
	// Document is the absolute path of the designer's active document, empty
	// when none was open.
	Document string `json:"document"`
	// Project is the absolute path of the open project root, empty when no
	// project switch has happened (fresh launch). Absent in older files,
	// which restore as project-less.
	Project string `json:"project,omitempty"`
	// Projects holds one place-marker per project root ("default" when no
	// project was open): rail indices differ per project, so a single
	// global tab would land on the wrong destination after a switch.
	// Absent in older files, which fall back to the top-level fields.
	Projects map[string]ProjectState `json:"projects,omitempty"`
}

// ProjectState is one project's place-marker.
type ProjectState struct {
	// Tab is the nav-rail destination index within that project.
	Tab int `json:"tab"`
	// Document is the absolute path of the active document, empty when
	// none was open.
	Document string `json:"document"`
	// VoiceChats holds, by the id of the person, the mci chat session ticket
	// id with their voice-command history in this project, none until their
	// first voice command opens one. Older files have a voiceChat, which does
	// not say whose it is, so nobody gets it.
	VoiceChats map[string]string `json:"voiceChats,omitempty"`
}

// shared is the folder that holds one person's projects at a time, and whose
// they are now.
var shared struct {
	mu           sync.Mutex
	root, person string
}

// SetPerson says that the projects below the folder root are those of the
// person with that id from now on: their places are kept apart from other
// people's in the same folders. With "" for person nobody is there, and places
// below root are neither recorded nor given out.
func SetPerson(root, person string) {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	shared.root, shared.person = root, person
}

// ownerOf reports whether path is below the folder that people share, and whose
// it is now, "" for nobody's.
func ownerOf(path string) (person string, isShared bool) {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	if shared.root == "" || path != shared.root && !strings.HasPrefix(path, shared.root+string(filepath.Separator)) {
		return "", false
	}
	return shared.person, true
}

// projectKey maps a project root to its Projects entry. The no-project
// state shares the "default" entry rather than an empty key. A project that is
// nobody's has none (false).
func projectKey(project string) (key string, ok bool) {
	if person, isShared := ownerOf(project); isShared {
		return person + " " + project, person != ""
	}
	if project == "" {
		return "default", true
	}
	return project, true
}

// ForProject returns the place-marker for project, falling back to the
// top-level fields for files written before per-project state existed. In a
// newer file those are another project's, and a project without an entry has
// no place yet. The same goes for a project that people share.
func (s State) ForProject(project string) ProjectState {
	key, ok := projectKey(project)
	if !ok {
		return ProjectState{}
	}
	if ps, ok := s.Projects[key]; ok || len(s.Projects) > 0 || key != project && project != "" {
		return ps
	}
	return ProjectState{Tab: s.Tab, Document: s.Document}
}

// enabled gates every disk touch. Persistence is opt-in, mirroring
// themestate: the test suite and headless tools construct the shell freely,
// and neither should read a developer's real session (and then try to open
// their document) nor overwrite it. cmd/garnish turns it on.
var enabled bool

// EnablePersistence allows Load and Save to touch the config dir. Call it once,
// before the shell is built.
func EnablePersistence() { enabled = true }

// Load reads the saved place-marker, returning a zero State when there isn't a
// usable one — or when persistence is off.
func Load() State {
	if !enabled {
		return State{}
	}
	var s State
	data, err := os.ReadFile(Path())
	if err != nil {
		return State{}
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return State{}
	}
	if s.Tab < 0 {
		s.Tab = 0
	}
	return s
}

// Save writes s, creating the parent directory; a no-op when persistence is
// off. Callers fire this on every change, so an error is not worth
// interrupting the user for — it costs them a restored tab, nothing more.
func Save(s State) error {
	if !enabled {
		return nil
	}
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

// SaveProject records tab/document under project, mirroring the
// top-level fields so older builds still read the active project. The
// project's voice chat session ids are preserved: they are no place-marker and
// a tab change must not orphan a session that holds a command history.
// Like Save it is a no-op when persistence is off and fire-and-forget on
// every change. In a folder that people share the top-level fields say
// nothing of the project and the document.
func SaveProject(project string, tab int, doc string) error {
	key, ok := projectKey(project)
	if !enabled || !ok {
		return nil
	}
	s := Load()
	if s.Projects == nil {
		s.Projects = map[string]ProjectState{}
	}
	_, sharedProject := ownerOf(project)
	_, sharedDoc := ownerOf(doc)
	if sharedDoc && !sharedProject {
		doc = "" // it is the person's, and this entry anybody's
	}
	prev := s.Projects[key]
	s.Projects[key] = ProjectState{Tab: tab, Document: doc, VoiceChats: prev.VoiceChats}
	s.Tab, s.Document, s.Project = tab, doc, project
	if sharedProject {
		s.Document, s.Project = "", ""
		delete(s.Projects, project) // from before entries were a person's
	}
	return Save(s)
}

// SetVoiceChat records the mci chat session ticket id that holds person's
// voice-command history in project, leaving its tab and document alone.
// Like SaveProject it is a no-op when persistence is off — the caller keeps
// its own in-memory copy for that case.
func SetVoiceChat(project, person, ticketID string) error {
	key, ok := projectKey(project)
	if !enabled || !ok {
		return nil
	}
	s := Load()
	if s.Projects == nil {
		s.Projects = map[string]ProjectState{}
	}
	// ForProject resolves the legacy top-level fallback, so recording the
	// session on a file written before per-project state existed keeps that
	// project's tab and document instead of shadowing them with zeroes.
	ps := s.ForProject(project)
	if ps.VoiceChats == nil {
		ps.VoiceChats = map[string]string{}
	}
	ps.VoiceChats[person] = ticketID
	s.Projects[key] = ps
	return Save(s)
}

// Restorable reports whether the saved document still exists and is a file.
// A document deleted or moved between runs restores as "none" rather than
// failing to open, which is the difference between a clean boot and an error
// dialog every launch.
func (s State) Restorable() bool {
	return restorableDoc(s.Document)
}

// Restorable reports whether the project entry's document still exists.
func (p ProjectState) Restorable() bool {
	return restorableDoc(p.Document)
}

func restorableDoc(doc string) bool {
	if doc == "" {
		return false
	}
	info, err := os.Stat(doc)
	return err == nil && !info.IsDir()
}

// ProjectRestorable reports whether the saved project root still exists
// as a directory. Project-ness (marker or legacy layout) is the opener's
// call — session stays a place-marker, not a project validator.
func (s State) ProjectRestorable() bool {
	if s.Project == "" {
		return false
	}
	info, err := os.Stat(s.Project)
	return err == nil && info.IsDir()
}

// Path is the session file location: <user-config-dir>/garnish/session.json,
// mirroring app/appsettings. A platform with no resolvable config dir falls
// back to the working dir. Under `go test` it is a temp file unless the test
// redirected the config dir (see userconfig.Path).
func Path() string {
	return userconfig.Path("session.json", "garnish-session.json")
}
