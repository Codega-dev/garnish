//go:build shots

package wikipage

import (
	"example.com/garnish/wikipage/wikifake"
)

func init() {
	Scenes["answers"] = func(s *Stage) {
		s.searchable()
		s.srv.With(func() {
			s.srv.Search.Answers["Who keeps the watch, and what do they wear?"] = map[string]any{
				"confidence": "partial", "text": "Two people keep it, for four hours at a time.",
				"parts": []any{map[string]any{"question": "Who keeps the watch?", "answered": true}, map[string]any{"question": "What do they wear?", "answered": false}},
				"sources": []any{
					map[string]any{"path": "deck/watch.md", "title": "The watch", "cited": true, "sections": []any{map[string]any{}}},
					map[string]any{"path": "deck/ropes.md", "title": "Ropes on deck", "sections": []any{map[string]any{}}},
				}}
		})
		s.p.OpenAnswers()
		sheet := s.p.search.sheet
		s.until(func() bool { return len(sheet.jobs) > 0 })
		sheet.empty() // of a shot before
		sheet.insert(0, sheetRow{})
		s.frame()
		sheet.shown[sheet.jobs[0].id].input("wiki-row-question").SetText("How do I moor the boat?\nWho keeps the watch, and what do they wear?")
		s.until(func() bool { return sheet.done == 2 })
	}
}

// searchable gives the wiki something to find, and two guides.
func (s *Stage) searchable() {
	s.srv.With(func() {
		for p, src := range map[string]string{
			"deck/ropes.md":   sceneDoc("Ropes on deck", "Coil a rope after use, with the sun.\n\n## Mooring\n\nTo moor the boat, take two turns around the bollard, then a hitch. A second rope from the stern keeps it from swinging.\n\n## Care\n\nRinse each rope in fresh water once a month."),
			"deck/watch.md":   sceneDoc("The watch", "Two people, four hours.\n\n## In harbour\n\nLook after every rope at high water, when the boat rises."),
			"deck/fenders.md": sceneDoc("Fenders", "Hang them out before you moor, at the height of the quay."),
		} {
			s.srv.Pages[""][p] = src
		}
		s.srv.Guides = map[string]string{"crew.manifest": "# On board\ndeck/ropes.md\ndeck/watch.md\n", "visitor.manifest": "about.md\n"}
		s.srv.Search = wikifake.Search{Answers: map[string]map[string]any{"How do I moor the boat?": {
			"confidence": "partial",
			"text":       "Hang the fenders out at the height of the quay. Then take two turns around the bollard and a hitch, with a second rope from the stern.",
			"sources": []any{
				map[string]any{"path": "deck/ropes.md", "title": "Ropes on deck", "cited": true, "sections": []any{map[string]any{"title": "Mooring", "anchor": "mooring"}}},
				map[string]any{"path": "deck/fenders.md", "title": "Fenders", "cited": true, "sections": []any{map[string]any{}}},
			}}}}
	})
	s.until(func() bool { return s.p.accessIn && s.p.draftsIn && s.p.active != "" })
	s.p.refresh()
	s.until(func() bool { return len(s.p.wiki.Guides()) == 2 })
}
