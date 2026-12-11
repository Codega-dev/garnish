package pagetemplates

import (
	"fmt"
	"sort"
	"strings"

	"example.com/garnish/app/pagegen"
)

// Library is the registry seen as a pagegen.TemplateLibrary, so a PageSpec that
// names a template expands through exactly the same code the designer's picker
// runs.
//
// That sameness is the point. A template encodes the parts of an arrangement a
// design model reliably gets wrong — which pane fills, which half takes the
// width, which widget follows another's selection — so the value of naming one
// evaporates if the two callers expand it differently. There is one expansion,
// and both heads reach it here.
//
// Embedder, when set, is used to resolve a PageLayout's Describe line the same
// way the picker's search box does. Leaving it nil is normal and costs only
// precision: retrieval falls back to lexical matching, which needs no model and
// still resolves the descriptions a layer-1 model actually writes.
//
// **invariant:** Expand returns ok only when every slot of the chosen template
// resolved to an entity — a bound one or the template's own placeholder — so a
// successful expansion never leaves a dangling slot reference for the resolver.
type Library struct {
	Embedder Embedder
}

// Expand implements pagegen.TemplateLibrary.
func (l Library) Expand(layout pagegen.PageLayout, entities []pagegen.EntitySpec) (pagegen.TemplateExpansion, bool) {
	where := "page " + layout.Name

	tmpl, gaps, ok := l.resolve(layout, where)
	if !ok {
		return pagegen.TemplateExpansion{Gaps: gaps}, false
	}

	root, _, placeholders, expandGaps := expandWith(tmpl, layout.Bind, entities, where)
	return pagegen.TemplateExpansion{
		Root:         root,
		TemplateID:   tmpl.ID,
		Placeholders: placeholders,
		Gaps:         append(gaps, expandGaps...),
	}, true
}

// TemplateIDs implements pagegen.TemplateLibrary.
func (l Library) TemplateIDs() []string {
	all := All()
	out := make([]string, 0, len(all))
	for _, t := range all {
		out = append(out, t.ID)
	}
	return out
}

// resolve picks the template a layout is asking for: by ID when it names one,
// by retrieval when it only describes one.
func (l Library) resolve(layout pagegen.PageLayout, where string) (Template, []pagegen.Gap, bool) {
	if id := strings.TrimSpace(layout.Template); id != "" {
		if t, found := Get(id); found {
			return t, nil, true
		}
		// A near-miss on an ID is worth repairing here rather than reporting:
		// a model that writes "list_detail" or "List + detail" means the
		// template it can see in the same catalogue we handed it.
		if matches := Search(id, 1); len(matches) > 0 {
			return matches[0].Template, []pagegen.Gap{{
				Where:      where,
				Kind:       pagegen.GapUnknownTemplate,
				Candidates: l.TemplateIDs(),
				Context: fmt.Sprintf("no template has ID %q; resolved to the nearest match %q",
					id, matches[0].Template.ID),
			}}, true
		}
		return Template{}, []pagegen.Gap{{
			Where:      where,
			Kind:       pagegen.GapUnknownTemplate,
			Candidates: l.TemplateIDs(),
			Context: fmt.Sprintf("no template has ID %q and none is close enough to substitute; "+
				"the page was resolved from its own root block", id),
		}}, false
	}

	desc := strings.TrimSpace(layout.Describe)
	if desc == "" {
		return Template{}, nil, false
	}
	matches := SearchWith(desc, 3, l.Embedder)
	if len(matches) == 0 {
		return Template{}, []pagegen.Gap{{
			Where:      where,
			Kind:       pagegen.GapUnknownTemplate,
			Candidates: l.TemplateIDs(),
			Context: fmt.Sprintf("no template matched the description %q; "+
				"the page was resolved from its own root block", desc),
		}}, false
	}

	// Retrieval picked one; say so, and carry the runners-up. A description is
	// the weakest thing a caller can hand us, so the choice is always reported
	// even when it is confident — a caller reviewing the result should not have
	// to diff the block tree to discover which template it got.
	alternatives := make([]string, 0, len(matches))
	for _, m := range matches {
		alternatives = append(alternatives, m.Template.ID)
	}
	return matches[0].Template, []pagegen.Gap{{
		Where:      where,
		Kind:       pagegen.GapAmbiguous,
		Candidates: alternatives,
		Context: fmt.Sprintf("description %q was resolved by retrieval to template %q",
			desc, matches[0].Template.ID),
	}}, true
}

// expand substitutes a template's slots with its own placeholders — the
// designer's picker case, where choosing data is a later step.
func expand(t Template, bind map[string]string, where string) (pagegen.Block, map[string]string, []pagegen.EntitySpec, []pagegen.Gap) {
	return expandWith(t, bind, nil, where)
}

// uniqueEntityName returns name, or the nearest free variation of it.
//
// A placeholder that shares a name with a declared entity is not a cosmetic
// clash: the resolver keys entities by folded name, so one silently replaces the
// other, and the widget reading the survivor is marked as sample data. The
// application's real table then renders the placeholder's columns and the binder
// skips it — a page that looks finished and queries nothing. Templates use
// ordinary words for sample data ("Items", "Record", "Results"), so a real
// schema colliding with one is the expected case, not a corner.
func uniqueEntityName(name string, taken map[string]bool) string {
	if !taken[foldKey(name)] {
		return name
	}
	for n := 1; ; n++ {
		cand := name + "Sample"
		if n > 1 {
			cand = fmt.Sprintf("%sSample%d", name, n)
		}
		if !taken[foldKey(cand)] {
			return cand
		}
	}
}

// expandWith substitutes a template's slots and returns the concrete block tree.
//
// bind maps slot names to entity names; available is what the spec actually
// declares. A slot that ends up bound to nothing keeps the template's
// placeholder, which is returned so the caller can resolve against it: an
// unbound page still has to render, and a frame of empty widgets is not a page
// anyone can judge.
// It returns the block tree, the slot-name-to-entity-name map it resolved (so a
// caller can map bound nodes back to slots without re-deriving it), the
// placeholder entities it introduced, and the gaps.
func expandWith(t Template, bind map[string]string, available []pagegen.EntitySpec, where string) (pagegen.Block, map[string]string, []pagegen.EntitySpec, []pagegen.Gap) {
	entities := make(map[string]string, len(t.Slots))
	var placeholders []pagegen.EntitySpec
	var gaps []pagegen.Gap

	known := make(map[string]string, len(available))
	// taken is every name the resolver will see, so a placeholder can be given
	// one nothing else answers to.
	taken := make(map[string]bool, len(available))
	for _, e := range available {
		known[foldKey(e.Name)] = e.Name
		taken[foldKey(e.Name)] = true
	}

	// Fold the caller's keys once so "items", "Items", and "$items" all name
	// the same slot — a layer-1 model has no reason to know which spelling the
	// template author used.
	bound := make(map[string]string, len(bind))
	for k, v := range bind {
		if name, ok := slotName(k); ok {
			k = name
		}
		if strings.TrimSpace(v) != "" {
			bound[foldKey(k)] = v
		}
	}

	// One template slot, one entity in the spec, no binding given: there is
	// only one thing this page could be about. Resolving it here rather than
	// leaving a placeholder is the difference between a generated page that
	// shows the caller's data and one that shows sample rows — and it is still
	// reported, so nothing about it is silent.
	if len(t.Slots) == 1 && len(bound) == 0 && len(available) == 1 {
		bound[foldKey(t.Slots[0].Name)] = available[0].Name
		gaps = append(gaps, pagegen.Gap{
			Where: where + " / slot " + t.Slots[0].Name,
			Kind:  pagegen.GapSynthesized,
			Context: fmt.Sprintf("slot %q was not bound, and the spec declares exactly one entity (%q), "+
				"so it was bound to that", t.Slots[0].Name, available[0].Name),
		})
	}

	// Resolve every binding before any placeholder is named. Doing it in one
	// pass let an earlier slot's placeholder claim a name a later slot was
	// bound to: both slots then pointed at one entity, and the bound one
	// silently rendered sample data while the binder skipped it as a
	// placeholder.
	resolved := make(map[string]string, len(t.Slots))
	for _, s := range t.Slots {
		entity, ok := bound[foldKey(s.Name)]
		if !ok {
			continue
		}
		if len(known) > 0 {
			// A binding that names a table the spec never declared would
			// substitute straight through to a widget bound to nothing. The
			// placeholder at least renders, and the gap says what went wrong.
			real, exists := known[foldKey(entity)]
			if !exists {
				gaps = append(gaps, pagegen.Gap{
					Where:      where + " / slot " + s.Name,
					Kind:       pagegen.GapUnresolvedRef,
					Candidates: entityNames(available),
					Context: fmt.Sprintf("slot %q was bound to entity %q, which the spec does not declare; "+
						"the template's sample data %q was substituted instead",
						s.Name, entity, s.Placeholder.Name),
				})
				continue
			}
			entity = real
		}
		resolved[s.Name] = entity
		taken[foldKey(entity)] = true
	}

	for _, s := range t.Slots {
		if entity, ok := resolved[s.Name]; ok {
			entities[s.Name] = entity
			continue
		}

		placeholder := s.Placeholder
		placeholder.Name = uniqueEntityName(placeholder.Name, taken)
		renamed := ""
		if placeholder.Name != s.Placeholder.Name {
			renamed = fmt.Sprintf(" (renamed from %q, which the spec already declares)", s.Placeholder.Name)
		}
		taken[foldKey(placeholder.Name)] = true
		entities[s.Name] = placeholder.Name
		placeholders = append(placeholders, placeholder)
		gaps = append(gaps, pagegen.Gap{
			Where: where + " / slot " + s.Name,
			Kind:  pagegen.GapSynthesized,
			Context: fmt.Sprintf("slot %q (%s) was not bound to an entity; the template's sample data %q%s "+
				"was substituted so the page renders — %s",
				s.Name, s.Kind, placeholder.Name, renamed, s.Doc),
		})
	}

	for _, name := range unknownSlots(bound, t) {
		gaps = append(gaps, pagegen.Gap{
			Where:      where,
			Kind:       pagegen.GapDropped,
			Candidates: slotNames(t),
			Context:    fmt.Sprintf("template %q has no slot %q; the binding was ignored", t.ID, name),
		})
	}

	return substitute(t.Layout.Root, entities), entities, placeholders, gaps
}

// unknownSlots lists bindings that name no slot of t, sorted so a caller's map
// iteration order does not reorder the gaps.
func unknownSlots(bound map[string]string, t Template) []string {
	declared := make(map[string]bool, len(t.Slots))
	for _, s := range t.Slots {
		declared[foldKey(s.Name)] = true
	}
	var out []string
	for name := range bound {
		if !declared[name] {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

func entityNames(entities []pagegen.EntitySpec) []string {
	out := make([]string, 0, len(entities))
	for _, e := range entities {
		out = append(out, e.Name)
	}
	return out
}

func slotNames(t Template) []string {
	out := make([]string, 0, len(t.Slots))
	for _, s := range t.Slots {
		out = append(out, s.Name)
	}
	return out
}
