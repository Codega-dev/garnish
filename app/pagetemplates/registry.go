package pagetemplates

import (
	"fmt"
	"sort"
	"sync"
)

var (
	mu        sync.RWMutex
	templates = map[string]Template{}
)

// Register adds a template to the process-wide registry, panicking if it is
// malformed. Built-ins register from init(), so a bad one is a programming
// error that should stop the process rather than reach a designer as a card
// that cannot be instantiated.
func Register(t Template) {
	if err := TryRegister(t); err != nil {
		panic(err)
	}
}

// TryRegister is Register for loaders that would rather report than panic.
func TryRegister(t Template) error {
	if err := t.Validate(); err != nil {
		return err
	}
	mu.Lock()
	defer mu.Unlock()
	if _, dup := templates[t.ID]; dup {
		return fmt.Errorf("pagetemplates: template %q is already registered", t.ID)
	}
	// Store a copy, so a registrant that keeps editing the value it passed in
	// cannot change what the registry hands out afterwards.
	templates[t.ID] = t.clone()
	return nil
}

// All returns every registered template in ID order.
//
// The templates are copies. The registry is process-wide and every page ever
// created is built from it, so a caller that sorts a Tags slice in place or
// edits a Block's Props must not be able to reach the shared value — a bug of
// that shape is invisible at the point of the mutation and shows up much later
// as a template that renders something nobody wrote.
func All() []Template {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]Template, 0, len(templates))
	for _, t := range templates {
		out = append(out, t.clone())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Curated returns the templates the picker shows unprompted, in ID order. The
// rest stay reachable by search.
func Curated() []Template {
	all := All()
	out := all[:0:0]
	for _, t := range all {
		if t.Curated {
			out = append(out, t)
		}
	}
	return out
}

// Get returns a copy of the registered template with the given ID.
func Get(id string) (Template, bool) {
	mu.RLock()
	defer mu.RUnlock()
	t, ok := templates[id]
	if !ok {
		return Template{}, false
	}
	return t.clone(), true
}
