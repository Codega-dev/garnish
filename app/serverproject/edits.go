package serverproject

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"example.com/garnish/app/atomicfile"
)

// The pages of the app whose tabs have Edits.
const (
	InDesigner = ""
	InFiles    = "files"
	InWiki     = "wiki"
)

// Edits are what a page's tab held in no file when it had to go from the screen without
// the person being asked, because their sign-in ended for example. They are part of the
// person's copy: nobody else gets them, and the copy is kept while there are some.
type Edits struct {
	In      string  `json:"in,omitempty"` // InDesigner, or where else the tab was
	Project *string `json:"project"`      // the folder of the page's project, nil for none
	Page    string  `json:"page"`         // the page's file
	New     bool    `json:"new"`          // the page never had a file: Page is only a name for it
	// Draft is the wiki's draft that the page is in. Outside the Designer Page is the
	// document's path, and Base and Mine have the text of it only.
	Draft string `json:"draft,omitempty"`
	// Base are the files that the tab was loaded from, and Mine what its save would have
	// made of them. All files are relative to the project's Dir.
	Base map[string][]byte `json:"base"`
	Mine map[string][]byte `json:"mine"`
}

func (h *Host) editsFile() string { return filepath.Join(h.cfg.Storage.Root, "edits.json") }

// AddEdits puts edits of user into their copy. It blocks. They are stored when it returns,
// so that the page may go away, unless State.Storage says that the browser stores nothing.
//
// **On error:** ErrNoCopy: the copy that is there is not theirs. Nothing was added.
func (h *Host) AddEdits(ctx context.Context, user string, edits []Edits) error {
	if len(edits) == 0 {
		return nil
	}
	end, err := h.begin(ctx)
	if err != nil {
		return err
	}
	defer end()
	if h.State().User != user {
		return ErrNoCopy
	}
	have, err := h.readEdits()
	if err != nil {
		return err
	}
	if err := h.writeEdits(append(have, edits...)); err != nil {
		return err
	}
	_ = h.stored(ctx)
	h.update(func() {}) // State.Storage
	return nil
}

// TakeEdits calls take for the edits in the copy that is there, and removes those that it
// took. It returns at once, so the UI may call it, but not while SignIn or SignOut run. If
// the page goes away right then, they may be offered once more.
func (h *Host) TakeEdits(take func(Edits) bool) error {
	if h.State().User == "" {
		return nil
	}
	have, err := h.readEdits()
	var left []Edits
	for _, e := range have {
		if !take(e) {
			left = append(left, e)
		}
	}
	if err != nil || len(left) == len(have) {
		return err
	}
	return h.writeEdits(left)
}

func (h *Host) readEdits() (edits []Edits, err error) {
	b, err := os.ReadFile(h.editsFile())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &edits)
	}
	return edits, err
}

func (h *Host) writeEdits(edits []Edits) error {
	defer h.update(func() { h.edits = len(edits) > 0 })
	if len(edits) == 0 {
		return os.Remove(h.editsFile())
	}
	b, err := json.Marshal(edits)
	if err != nil {
		return err
	}
	return atomicfile.Write(h.editsFile(), b, 0o600)
}
