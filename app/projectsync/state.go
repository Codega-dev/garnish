package projectsync

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
)

// stateFormat is the version of the state file's form.
const stateFormat = 1

// state is what the engine must remember. It is written before anything that
// relies on it happens, so a crash leaves a file from which the rest follows.
type state struct {
	Format  int    `json:"format"`
	Server  string `json:"server"`
	Project string `json:"project"`
	// Folder is the id of the folder that the files are in, which is also in
	// markerName there. In a folder with another id, or none, nothing is known of
	// where a file comes from: the folder was lost since this was written.
	Folder string `json:"folder,omitempty"`
	// Draft is the draft the folder follows, "" for the main version.
	Draft string `json:"draft"`
	// NewDraft is the name of a draft that was asked for and not confirmed.
	NewDraft string `json:"new_draft,omitempty"`
	// Head is the server's commit the folder is level with; "" when some file
	// is behind or that is not known.
	Head string `json:"head,omitempty"`
	// Listed is the commit at which a listing of the draft showed every file in the version
	// it has here; "" since anything was sent. It proves something while it is Head
	// (proven).
	Listed string `json:"listed,omitempty"`
	// At is a commit of the draft in which it had changed something: the newest
	// that was seen. Once the main version contains it the draft was published. ""
	// when none was seen.
	At string `json:"at,omitempty"`
	// Loaded: the project was there completely once.
	Loaded bool `json:"loaded"`
	// Hold is set when the draft went away: these changes (by fingerprint) wait
	// for the person to go on, by editing or by Flush.
	Hold string `json:"hold,omitempty"`
	// Maybe is set with Hold when it is not known whether there was a draft at all
	// (ErrMaybeSent): the versions of each file that were sent, "" for a deletion.
	Maybe map[string][]string   `json:"maybe,omitempty"`
	Files map[string]*fileState `json:"files"`
	// Main are the files the draft changed.
	Main map[string]mainFile `json:"main,omitempty"`
	// MainConflicts are what stopped the last Publish.
	MainConflicts map[string]*mainConflict `json:"main_conflicts,omitempty"`
	// Removals are files that the draft does not have by the person's choice, and
	// that a merge of the main version brought back: each with the version it has
	// since. See finishRemovals.
	Removals map[string]string `json:"removals,omitempty"`
	// Ignored are the files a .gitignore excludes that have been here for a while
	// (noteStrays); nil when nobody has looked yet.
	Ignored []string `json:"ignored"`
	// Sends are the commits whose answer did not come, oldest first.
	Sends []*send `json:"sends,omitempty"`
}

// mainFile is a file a draft changed: its version in the main version the draft
// started from, and in the draft ("" = no such file).
type mainFile struct {
	Old string `json:"old,omitempty"`
	New string `json:"new,omitempty"`
}

// fileState is what is known of one file.
type fileState struct {
	// Base is the server's version the local file was last level with, "" when
	// there was no file. The file has changed when its version is another.
	Base string `json:"base,omitempty"`
	// Alias is a local version the server stored as Base (its line ends made
	// uniform, say): not a change either.
	Alias string `json:"alias,omitempty"`
	// Large: the server's file is too large to load; it is not on the disk.
	Large bool `json:"large,omitempty"`
	// Next: the engine is about to replace the local file. If it is found to
	// have version Next.Local, that happened and Base is Next.Base.
	Next *nextState `json:"next,omitempty"`
	// Sent are versions that were sent with Base and whose answer never came.
	// When the server has one of them it is this folder's own work. What became of
	// each send is in state.Sends.
	Sent []string `json:"sent,omitempty"`
	// Drop is a local version ("" = no file) the person gave up: the server's
	// takes its place.
	Drop *string `json:"drop,omitempty"`
	// Lost: the file disappeared together with so many others that it may not
	// have been the person's doing (Status.Missing). It stays until the file is
	// back or the person has answered. What is written in its place meanwhile was
	// not made from Base.
	Lost bool `json:"lost,omitempty"`
	// Stray is set when Lost has another reason: the ignored file that this one may have
	// become, which came at the same time.
	Stray string `json:"stray,omitempty"`
	// Gone: the person confirmed that the missing file was deleted.
	Gone bool `json:"gone,omitempty"`
	// Unsure: a send of this file was not answered, others have changed the draft
	// since, and nobody can tell whether it was there before that. So it is not known
	// whether the server's version is an answer to it. The person decides, unless both
	// sides are the same by then.
	Unsure   bool      `json:"unsure,omitempty"`
	Conflict *conflict `json:"conflict,omitempty"`
}

type nextState struct {
	Local string `json:"local"`
	Base  string `json:"base"`
}

// conflict is a file that waits for the person: Mine and Theirs are the
// versions that could not be merged, "" for a deleted file.
type conflict struct {
	Mine   string `json:"mine"`
	Theirs string `json:"theirs"`
	Why    string `json:"why"`
}

// mainConflict is a conflict between the draft and the main version. Pick is
// the side the person chose, for exactly these versions.
type mainConflict struct {
	Base  string `json:"base"`
	Draft string `json:"draft"`
	Main  string `json:"main"`
	Why   string `json:"why"`
	Pick  Side   `json:"pick,omitempty"`
}

// empty reports whether f says nothing.
func (f *fileState) empty() bool {
	return f.Base == "" && f.Alias == "" && !f.Large && f.Next == nil && len(f.Sent) == 0 &&
		f.Drop == nil && !f.Lost && !f.Gone && !f.Unsure && f.Conflict == nil
}

// absent reports whether the file is missing here without being deleted.
func (f *fileState) absent() bool { return f.Lost || f.Drop != nil && *f.Drop == "" }

// deleted reports whether it is known that the person deleted the file.
func (f *fileState) deleted() bool {
	return f.Gone || f.Conflict != nil && f.Conflict.Mine == "" || len(f.Sent) > 0 && f.Sent[len(f.Sent)-1] == ""
}

// had reports whether v is a version this folder is known to have had, "" is none.
func (f *fileState) had(v string) bool {
	return v != "" && (f.clean(v) || slices.Contains(f.Sent, v) || f.Conflict != nil && f.Conflict.Mine == v)
}

// clean reports whether a local file of version v has no change to send.
func (f *fileState) clean(v string) bool { return v == f.Base || f.Alias != "" && v == f.Alias }

// errNoState: there is no state file, or none that can be read.
var errNoState = errors.New("projectsync: no usable state")

// loadState reads the state at p, or the one before it (p+".bak") when p is
// missing or damaged. A state one step old is safe: what it does not know the
// server says.
//
// raw is what the file at p held, nil when the state came from the other one.
//
// **On error:** errNoState, or an error of the disk.
func loadState(p string) (st *state, raw []byte, err error) {
	for _, name := range []string{p, p + ".bak"} {
		raw, err := os.ReadFile(name)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, nil, fmt.Errorf("projectsync: %w", err)
		}
		var st state
		if json.Unmarshal(raw, &st) != nil || st.Format == 0 || st.Files == nil {
			continue
		}
		if st.Format > stateFormat {
			return nil, nil, fmt.Errorf("projectsync: %s was written by a newer version of this program", name)
		}
		for p, f := range st.Files {
			if f == nil || unsafePath(p) != "" {
				delete(st.Files, p)
			}
		}
		if st.Main == nil {
			st.Main = map[string]mainFile{}
		}
		if st.Removals == nil {
			st.Removals = map[string]string{}
		}
		if st.MainConflicts == nil {
			st.MainConflicts = map[string]*mainConflict{}
		}
		st.Sends = slices.DeleteFunc(st.Sends, func(s *send) bool { return s == nil || s.ID == "" })
		if name != p {
			raw = nil
		}
		return &st, raw, nil
	}
	return nil, nil, errNoState
}

// stateFile writes a state, keeping the one before.
type stateFile struct {
	path string
	last []byte
	fail func() error // for tests: the machine stopped before the write

	// The files that are absent by what was written last, and by the state before
	// it as far as that is known.
	absent, bakAbsent map[string]bool
	// The ids of the sends that are open, likewise.
	open, bakOpen map[string]bool
}

// save writes st if it differs from what was written last.
//
// **Ensures:** at every moment p or p+".bak" is a whole state. Both know of every
// file that is absent: with a state from before the loss, whatever is written in
// the file's place would pass for a change of the version it names. And both know of every
// send that may be under way: else it would go out once more, over what others did since.
func (s *stateFile) save(st *state) error {
	for p, f := range st.Files {
		if f.empty() {
			delete(st.Files, p)
		}
	}
	raw, err := json.Marshal(st)
	if err != nil {
		return fmt.Errorf("projectsync: %w", err)
	}
	if !bytes.Equal(raw, s.last) {
		if s.fail != nil {
			if err := s.fail(); err != nil {
				return err
			}
		}
		if err := s.write(raw); err != nil {
			return err
		}
	}
	s.absent = map[string]bool{}
	news := false
	for p, f := range st.Files {
		if f.absent() {
			s.absent[p] = true
			news = news || !s.bakAbsent[p]
		}
	}
	s.open = map[string]bool{}
	for _, o := range st.Sends {
		if !o.Absent {
			s.open[o.ID] = true
			news = news || !s.bakOpen[o.ID]
		}
	}
	if !news {
		return nil
	}
	tmp, err := writeTemp(filepath.Dir(s.path), raw, 0o600)
	if err == nil {
		err = os.Rename(tmp, s.path+".bak")
	}
	if err != nil {
		return fmt.Errorf("projectsync: state: %w", err)
	}
	s.bakAbsent, s.bakOpen = s.absent, s.open
	return nil
}

// write puts raw in p's place, and what was there in p+".bak"'s.
func (s *stateFile) write(raw []byte) error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("projectsync: state: %w", err)
	}
	tmp, err := writeTemp(dir, raw, 0o600)
	if err != nil {
		return fmt.Errorf("projectsync: state: %w", err)
	}
	// A state that cannot be read must not take the good one's place.
	if s.last != nil {
		if err := os.Rename(s.path, s.path+".bak"); err != nil && !errors.Is(err, fs.ErrNotExist) {
			_ = os.Remove(tmp)
			return fmt.Errorf("projectsync: state: %w", err)
		}
		s.bakAbsent, s.bakOpen = s.absent, s.open
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("projectsync: state: %w", err)
	}
	s.last = raw
	return nil
}

// syncDisk makes writeTemp wait until the bytes are on the disk. The browser's
// file system has no such step. Tests turn it off.
var syncDisk = runtime.GOOS != "js"

// writeTemp writes data to a new temporary file in dir.
func writeTemp(dir string, data []byte, mode fs.FileMode) (string, error) {
	f, err := os.CreateTemp(dir, tempPrefix+"*")
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	if err == nil && syncDisk {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(f.Name(), mode)
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}
