package macros

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	"example.com/garnish/app/notify"
	"example.com/garnish/app/ticketcmd"
	"github.com/ricochet2200/glimmer/action"
)

// Macro is one versioned canned response. Versions share the ID;
// Version orders them. Kinds optionally scopes visibility to request
// kinds (empty = everywhere); v1 stores ignore it on apply.
type Macro struct {
	ID      string
	Title   string
	Body    string
	Version int
	Kinds   []string
}

// Store keeps macro versions in memory. JSON persistence lives with the
// caller (settings/project file); the store serializes through
// Snapshot/Restore. Concurrency: a mutex guards the map because agent
// turns (skill entries) may apply while the designer edits.
type Store struct {
	mu   sync.Mutex
	vers map[string][]Macro // id → versions ascending
}

// New returns an empty Store.
func New() *Store {
	return &Store{vers: map[string][]Macro{}}
}

// Save mints the next version of id (1-based) and returns it. Titles
// travel with the version so renames keep history.
func (s *Store) Save(id, title, body string, kinds []string) Macro {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := Macro{ID: id, Title: title, Body: body, Version: len(s.vers[id]) + 1, Kinds: kinds}
	s.vers[id] = append(s.vers[id], m)
	return m
}

// Current returns the latest version of id, or false when unknown.
func (s *Store) Current(id string) (Macro, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	vs := s.vers[id]
	if len(vs) == 0 {
		return Macro{}, false
	}
	return vs[len(vs)-1], true
}

// All returns the latest version of every macro, sorted by title.
func (s *Store) All() []Macro {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Macro
	for _, vs := range s.vers {
		out = append(out, vs[len(vs)-1])
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Title < out[j].Title })
	return out
}

// Snapshot exports every version (ascending) for persistence.
func (s *Store) Snapshot() []Macro {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Macro
	for _, vs := range s.vers {
		out = append(out, vs...)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ID != out[j].ID {
			return out[i].ID < out[j].ID
		}
		return out[i].Version < out[j].Version
	})
	return out
}

// Restore replaces the store from Snapshot output. Versions arrive
// pre-ordered; Restore re-sorts defensively.
func (s *Store) Restore(all []Macro) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.vers = map[string][]Macro{}
	for _, m := range all {
		s.vers[m.ID] = append(s.vers[m.ID], m)
	}
	for id, vs := range s.vers {
		sort.Slice(vs, func(i, j int) bool { return vs[i].Version < vs[j].Version })
		s.vers[id] = vs
	}
}

// applyID prefixes macro apply commands so Applies can manage them
// without touching static verbs.
const applyPrefix = "macro.apply-"

// ApplyCommand builds the palette entry posting the given version's body
// as a comment on the ambient selection. The version pins at
// registration — re-run Applies.Sync after Save so picks post current
// bodies. It declares the id and returns its remove func.
func ApplyCommand(reg *action.Registry, st *Store, d ticketcmd.Deps, m Macro) (string, func()) {
	id := applyPrefix + m.ID
	_ = reg.Declare(action.Action{ID: id, Label: "Apply macro: " + m.Title})
	rm, _ := reg.Handle(nil, id, action.Handler{
		Enabled: func() bool { return len(d.Ambient().TicketIDs) > 0 },
		Run: func(context.Context, action.Args) (action.Result, error) {
			topic := "macro:" + m.ID
			if _, ok := st.Current(m.ID); !ok {
				d.Report(notify.Note{Topic: topic, Kind: notify.Error, Text: "Macro " + m.Title + " no longer exists."})
				return action.Result{}, nil
			}
			ids := d.Ambient().TicketIDs
			if len(ids) == 0 {
				d.Report(notify.Note{Topic: "macro", Kind: notify.Info, Text: "Nothing selected."})
				return action.Result{}, nil
			}
			if d.Exec == nil {
				d.Report(notify.Note{Topic: "macro", Kind: notify.Info, Text: "Not connected."})
				return action.Result{}, nil
			}
			ctx := context.Background()
			for _, tid := range ids {
				if err := d.Exec.PostComment(ctx, tid, m.Body); err != nil {
					d.Report(notify.Note{Topic: topic, Kind: notify.Error, Text: "Macro failed on " + tid + ": " + err.Error()})
					return action.Result{}, nil
				}
			}
			if len(ids) == 1 {
				d.Report(notify.Note{Topic: topic, Kind: notify.Success, Text: fmt.Sprintf("Applied macro %q (v%d).", m.Title, m.Version)})
				return action.Result{}, nil
			}
			d.Report(notify.Note{Topic: topic, Kind: notify.Success, Text: fmt.Sprintf("Applied macro %q (v%d) to %d tickets.", m.Title, m.Version, len(ids))})
			return action.Result{}, nil
		},
	})
	return id, rm
}

// Applies is the set of "macro.apply-" entries bound on one registry. It
// holds the remove func of each entry so a later Sync can drop the ones whose
// macro was deleted and re-bind the ones that changed.
//
// **invariant:** the remove funcs live here, on a value the registry's owner
// holds, never in package state. They were once a package-level map keyed by
// registry; a registry's handlers close over the shell that built it, so that
// map kept every shell a process had ever built reachable until it exited.
type Applies struct {
	reg      *action.Registry
	deps     ticketcmd.Deps
	removers map[string]func()
}

// NewApplies returns the apply entries for reg, none bound yet. Call Sync to
// bind the store's macros.
func NewApplies(reg *action.Registry, d ticketcmd.Deps) *Applies {
	return &Applies{reg: reg, deps: d, removers: map[string]func(){}}
}

// Sync converges the "macro.apply-" entries onto st's current versions: new
// macros declare and bind, renamed/edited ones re-bind (new label/body via
// the remove funcs), deleted ones drop via their remove funcs. Call it again
// after a Save so picks post current bodies.
func (a *Applies) Sync(st *Store) {
	want := map[string]bool{}
	for _, m := range st.All() {
		id := applyPrefix + m.ID
		// Drop the previous binding first: Handle overwrites, but the
		// stored remover would otherwise delete the new handler when
		// called. Re-binding after removal moves picks onto the new body.
		if old, ok := a.removers[id]; ok && old != nil {
			old()
			delete(a.removers, id)
		}
		newID, rm := ApplyCommand(a.reg, st, a.deps, m)
		want[newID] = true
		a.removers[newID] = rm
	}
	for id, rm := range a.removers {
		if strings.HasPrefix(id, applyPrefix) && !want[id] {
			if rm != nil {
				rm()
			}
			delete(a.removers, id)
		}
	}
}
