package datasetio

import (
	"fmt"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
)

// ValidateItemWires checks a container dataset's per-row behaviour before
// anything emits it: every wire names a template child publishing a
// catalog-declared signal and a page method to call. inTemplate reports
// whether an id lives inside the item template (the dialog knows its
// template children; gowrite resolves the same set from the document) —
// nil skips the membership check. A dataset with no wires always validates:
// behaviour is optional, content is not.
func ValidateItemWires(ds models.Dataset, reg *catalog.Registry, nodeType func(string) string, inTemplate func(string) bool) error {
	for i, w := range ds.ItemWires {
		where := fmt.Sprintf("item wire %d", i)
		if strings.TrimSpace(w.Sender) == "" {
			return fmt.Errorf("%s: no sender widget", where)
		}
		if inTemplate != nil && !inTemplate(w.Sender) {
			return fmt.Errorf("%s: sender %q is not inside the item template", where, w.Sender)
		}
		typ := nodeType(w.Sender)
		e := reg.Get(typ)
		if e == nil {
			return fmt.Errorf("%s: sender %q has unknown type %q", where, w.Sender, typ)
		}
		if strings.TrimSpace(w.Signal) == "" {
			return fmt.Errorf("%s: no signal", where)
		}
		known := false
		for _, sig := range e.Signals {
			if sig.Name == w.Signal {
				known = true
				break
			}
		}
		if !known {
			return fmt.Errorf("%s: %s publishes no %q signal", where, typ, w.Signal)
		}
		if w.PassPayload {
			hasPayload := false
			for _, sig := range e.Signals {
				if sig.Name == w.Signal {
					if len(sig.Params()) > 0 {
						hasPayload = true
					}
					break
				}
			}
			if !hasPayload {
				return fmt.Errorf("%s: PassPayload on a signal with no payload", where)
			}
		}
		if strings.TrimSpace(w.Method) == "" {
			return fmt.Errorf("%s: no method", where)
		}
		for _, a := range w.Args {
			if strings.TrimSpace(a) == "" {
				return fmt.Errorf("%s: empty arg column", where)
			}
		}
	}
	return nil
}
