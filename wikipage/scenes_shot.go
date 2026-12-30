//go:build shots

package wikipage

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"maps"
	"slices"
	"strings"
	"time"

	"example.com/garnish/app/wikifs"
	"example.com/garnish/docpage"
	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/clock"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/overlay"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/slides"
)

// Scenes are the states cmd/widget-shots draws of the whole page, each a name
// and the steps that reach it over the fake plugin.
var Scenes = map[string]func(*Stage){
	"loading": func(s *Stage) {},
	"reader": func(s *Stage) {
		s.srv.With(func() { s.srv.Access = map[string]any{"read": true, "edit": false, "publish": false} })
		s.page("", "/guides/setup.md")
	},
	"published": func(s *Stage) { s.page("", "/guides/setup.md") },
	"site":      func(s *Stage) { s.page("", "/guides/setup.md") },
	"draft": func(s *Stage) {
		s.srv.With(func() {
			d := s.srv.Drafts["d1"]
			d.Signatures = map[string]any{"needed": true, "waiting": true, "people": 1}
			d.Review = map[string]any{"comments_open": 1, "suggestions": 2}
		})
		s.page("d1", "/guides/setup.md")
		s.until(func() bool { return s.p.schema != nil })
		core.FindByID(s.p, "editor-/guides/setup.md-meta").(*editors.MetaPanel).SetExpanded(true)
	},
	"suggesting": func(s *Stage) {
		s.reviewed()
		s.page("d1", "/guides/setup.md")
		ed := s.p.docs.EditorAt("/guides/setup.md")
		ed.SetSuggesting(true)
		ed.InsertText(s.at(ed, "Read", 0), "First ")
		s.until(func() bool { return !s.p.HasUnsavedChanges() && strings.Contains(s.p.statusText(), "3 suggestions") })
		ed.NextSuggestion(-1)
	},
	"comments": func(s *Stage) {
		s.reviewed()
		s.page("d1", "/guides/setup.md")
		s.p.docs.CommentSource("/guides/setup.md").SetFilter("comments")
		s.until(func() bool { return core.FindByID(s.p, "editor-/guides/setup.md-comments.c1.row-reply") != nil })
		reply := core.FindByID(s.p, "editor-/guides/setup.md-comments.c1.row-reply")
		reply.Base().OnClick(&core.MouseEvent{Button: core.MouseButtonLeft})
		core.FindByID(s.p, "editor-/guides/setup.md-comments.c1.inline-text").(*inputs.TextInput).SetText("I will time it again on")
	},
	"orphans": func(s *Stage) {
		s.reviewed()
		s.srv.With(func() { s.srv.Pages["d1"]["guides/setup.md"] = sceneDoc("Setup guide", "Rewritten from the start.") })
		s.page("d1", "/guides/setup.md")
	},
	"reader-comments": func(s *Stage) {
		s.srv.With(func() { s.srv.Access = map[string]any{"read": true, "edit": false, "publish": false} })
		s.reviewed()
		s.page("d1", "/guides/setup.md")
	},
	"picture": func(s *Stage) {
		s.page("d1", "/about.md")
		s.srv.With(func() {
			s.srv.Answer = func(op string, _ map[string]any) (int, any, bool) {
				return 502, map[string]any{"code": "", "message": "the repository is busy"}, op == "image.save"
			}
		})
		var data bytes.Buffer
		_ = png.Encode(&data, image.NewGray(image.Rect(0, 0, 2, 2)))
		_, _ = s.p.docs.EditorAt("/about.md").OnInsertImage(data.Bytes(), "png")
		s.until(func() bool { return s.p.pictureNotice() != nil })
	},
	"cannot-sign": func(s *Stage) {
		signs := maps.Clone(sceneSigns)
		signs["can_sign"] = false
		signs["cannot_sign"] = map[string]any{"reason": "no_name", "message": "your account has no name", "pages": []any{"about.md", "guides/setup.md"}}
		s.srv.With(func() { s.srv.Signs = signs })
		s.page("d1", "/about.md")
		s.p.openSignatures()
		s.until(func() bool { return s.p.review.signView != nil })
	},
	"not-stored": func(s *Stage) {
		s.srv.With(func() { s.srv.ReviewDown = "the server is busy" })
		s.page("d1", "/about.md")
		s.p.docs.CommentSource("/about.md").Add(true, "Who wrote this?")
		s.until(func() bool { return s.p.docs.ReviewStatus().Failed != nil })
	},
	"not-live": func(s *Stage) {
		s.srv.Subs.Drop(true)
		s.page("d1", "/about.md")
		s.until(func() bool { return !s.p.live.on() })
	},
	"stale": staleScene,
	"clash": func(s *Stage) {
		staleScene(s)
		s.p.merge("/about.md")
		s.until(func() bool { n := s.p.problems["/about.md"]; return n != nil && n.clash })
	},
	"findings": func(s *Stage) {
		s.page("d1", "/about.md")
		ed := s.p.docs.EditorAt("/about.md")
		ed.SetSource(sceneDoc("About us", "See [the tools](/guides/tols/) and [more](/nowhere/)."))
		s.p.SaveAll()
		s.until(func() bool { return s.p.problems["/about.md"] != nil && s.p.bar.pill.Errors() == 2 })
	},
	"refused": func(s *Stage) {
		s.page("d1", "/about.md")
		s.srv.With(func() {
			s.srv.Answer = func(op string, _ map[string]any) (int, any, bool) {
				return 200, map[string]any{"status": "unresolved", "suggestions": []any{
					map[string]any{"path": "about.md", "count": 2}, map[string]any{"path": "guides/setup.md", "count": 1}}}, op == "draft.publish"
			}
		})
		s.p.sendPublish("d1", wikifs.PublishOptions{})
		s.until(func() bool { return s.p.general != nil })
	},
	"missing": func(s *Stage) {
		s.page("", "/_index.md")
		s.p.OpenHref("/guides/instal/")
		s.until(func() bool { return s.p.missing != nil })
	},
	"language": func(s *Stage) {
		s.srv.With(func() { s.srv.Older = []string{"de/tides.md"} })
		s.inGerman()
		s.page("", "/de/tides.md")
		s.until(func() bool { return s.p.olderText() != "" })
	},
	"language-menu": func(s *Stage) {
		s.srv.With(func() { s.srv.Older = []string{"de/tides.md"} })
		s.page("", "/en/tides.md")
		s.until(func() bool { l := s.p.langs[s.p.active]; return l != nil && l.in })
		s.p.bar.language()
	},
	"not-translated": func(s *Stage) {
		s.inGerman()
		s.page("d1", "/en/ropes.md")
		s.until(func() bool { return s.p.languageNotice() != nil })
	},
	"guide-outline": func(s *Stage) {
		g := s.guidePane()
		for row := range g.ids {
			if row.Label == "Ropes on deck" {
				g.tree.Select(row)
			}
		}
	},
	"guide": func(s *Stage) {
		s.open("d1", "/en/deck/ropes.md")
		fe := s.p.docs.Explorer()
		for _, row := range [][2]string{{"Crew book", "On board"}, {"On board", "At night"}, {"At night", "The watch"}} {
			s.until(func() bool {
				in := false
				for _, n := range fe.VisibleNodes() {
					if n.Label == row[0] && !n.Expanded {
						fe.Tree.ToggleExpand(n)
					}
					in = in || n.Label == row[1]
				}
				return in
			})
		}
		if s.w < 600 {
			s.p.docs.Show(docpage.PartFiles)
		}
	},
	"signatures": func(s *Stage) {
		s.srv.With(func() { s.srv.Signs = sceneSigns })
		s.page("d1", "/about.md")
		s.p.openSignatures()
		s.until(func() bool { return s.p.review.signView != nil })
	},
	"signing": func(s *Stage) {
		s.srv.With(func() { s.srv.Signs = sceneSigns })
		s.p.opts.SigningProof = func(func(string, error)) func() { return func() {} }
		s.page("d1", "/about.md")
		s.p.openSignatures()
		s.until(func() bool { return s.p.review.signView != nil })
		s.p.sendSignature("d1", "QA lead", nil)
	},
	"compare": func(s *Stage) {
		s.srv.With(func() {
			s.srv.Pages["d1"]["guides/setup.md"] = strings.Replace(s.srv.Pages["d1"]["guides/setup.md"], "about ten minutes", "less than five minutes", 1)
		})
		s.page("d1", "/guides/setup.md")
		s.p.openChanges()
		s.until(func() bool { return s.p.find("wiki-compare-box").IsVisible() })
	},
	"repos": func(s *Stage) {
		s.page("", "/guides/setup.md")
		if s.w < 600 {
			s.p.docs.Show(docpage.PartFiles)
		}
	},
	"find": func(s *Stage) {
		s.page("", "/about.md")
		s.p.Find("setup")
	},
	"chat": func(s *Stage) {
		s.page("", "/about.md")
		s.p.OfferChat(func() core.Widget {
			chat := inputs.NewChat("chat")
			chat.SetPlaceholder("Ask the wiki…")
			chat.SetStretch(1, 1)
			chat.AppendMessage(inputs.ChatRoleUser, "How long does the setup take?")
			chat.AppendMessage(inputs.ChatRoleAssistant, "About ten minutes, says the [setup guide](/guides/setup/).")
			return chat
		})
		s.p.toggleChat()
	},
	"history-version": func(s *Stage) {
		s.page("", "/guides/setup.md")
		var was string
		s.srv.With(func() {
			was = s.srv.Keep("---\ntitle: Setup guide\nversion: 1\n---\n\nDo this.\n\n## Next steps\n\nRead [about us](/about/).\n")
		})
		s.p.showVersion(pastState{file: "/guides/setup.md"}, wikifs.Revision{Version: was, Date: "2026-12-18T16:30:00Z", Message: "Add the setup guide"})
		s.until(func() bool { return s.p.lookup("wiki-version-page") != nil })
	},
	"new-page": func(s *Stage) {
		s.page("d1", "/guides/setup.md")
		s.p.openNew("/guides", "Moving day", false)
	},
	"deck":        func(s *Stage) { s.page("", "/talks/tour.ss") },
	"deck-edited": func(s *Stage) { s.page("d1", "/talks/tour.ss") },
	"deck-source": func(s *Stage) {
		s.page("d1", "/talks/tour.ss")
		core.FindByID(s.p, "editor-/talks/tour.ss-show-source").(*inputs.Button).TriggerClick()
	},
	"deck-presented": func(s *Stage) {
		s.page("", "/talks/tour.ss")
		s.present(1)
	},
	"new-deck": func(s *Stage) {
		s.page("d1", "/talks/tour.ss")
		s.p.openNewDeck("/talks", "Evening walk")
	},
	"edit": func(s *Stage) {
		s.page("", "/guides/setup.md")
		s.p.openEdit()
	},
	"links": func(s *Stage) {
		s.page("d1", "/guides/setup.md")
		_ = s.p.renameEntry(files.FileEntry{Path: "/guides/setup.md", Name: "setup.md", Label: "Setup guide"}, "start")
		s.until(func() bool { return s.p.dialog("wiki-ask-dialog").IsOpen() })
	},
}

// Two people who are not looking at the page now.
const sceneBen, sceneCleo = "6f1c2a34-0000-4000-8000-00000000be00", "6f1c2a34-0000-4000-8000-00000000c1e0"

// reviewed gives the draft's setup guide comments and suggestions by two people.
func (s *Stage) reviewed() {
	quote := func(before, text, after string) editors.ReviewAnchor {
		return editors.ReviewAnchor{Before: before, Quote: text, After: after}
	}
	s.srv.With(func() { s.srv.Names = map[string]string{sceneBen: "Ben Berg", sceneCleo: "Cleo Diaz"} })
	const page = "guides/setup.md"
	s.srv.PutReview("d1", page, sceneBen, editors.Review{
		Comments: []editors.ReviewThread{{ID: "c1", Text: "Is it still ten? It took me twenty.", Open: true, Anchor: quote("It takes about ", "ten minutes", ".")}},
		Suggestions: []editors.ReviewSuggestion{
			{ID: "s1", Kind: editors.ReviewDelete, By: sceneBen, Anchor: quote("Do this ", "first", ". It takes about")},
			{ID: "s2", Kind: editors.ReviewInsert, Text: "before anything else", By: sceneBen, Anchor: quote("Do this first", "", ". It takes about")},
			{ID: "s3", Kind: editors.ReviewDelete, By: sceneCleo, Anchor: quote("It takes ", "about ", "ten minutes")}}})
	s.srv.PutReview("d1", page, sceneCleo, editors.Review{Comments: []editors.ReviewThread{
		{ID: "c1", Open: true, Text: "Is it still ten? It took me twenty.", Anchor: quote("It takes about ", "ten minutes", "."), Replies: []editors.ReviewReply{{ID: "r1", Text: "Fifteen for me, with the new scale."}}},
		{ID: "c2", Open: true, Text: "This page needs a picture.", Anchor: editors.ReviewAnchor{Block: "doc"}}}})
}

func (s *Stage) at(ed *editors.Editor, text string, off int) editors.Position {
	for _, l := range editors.LeavesInOrder(ed.Doc) {
		if i := strings.Index(l.Text(), text); i >= 0 {
			return editors.Position{NodeID: l.NodeID(), Offset: len([]rune(l.Text()[:i])) + off}
		}
	}
	panic("wikipage: no " + text + " in the scene")
}

func staleScene(s *Stage) {
	s.srv.With(func() { s.srv.Quiet = true })
	s.page("d1", "/about.md")
	s.typeText("Mine: ")
	s.srv.Put("d1", "about.md", sceneDoc("About us", "Who they are."))
	s.p.SaveAll()
	s.until(func() bool { return s.p.problems["/about.md"] != nil })
}

var sceneSigns = map[string]any{"available": true, "draft": "d1", "requested": true, "satisfied": false, "can_sign": true, "last_title": "QA lead",
	"status_text":  "Asked for by bob@example.com on 2026-12-20. Waiting for 1 person.",
	"signers_text": "About us: ada@example.com, bob@example.com\nSetup guide: ada@example.com",
	"signed_text":  "About us: Bob Berg, Lab manager, 2026-12-21 09:12",
	"waiting_text": "About us: ada@example.com\nSetup guide: ada@example.com",
	"pages": []any{map[string]any{"path": "about.md", "change": "M", "fingerprint": "v1:aa", "can_sign": true,
		"signed": []any{map[string]any{"name": "Bob Berg", "email": "bob@example.com"}}}}}

func sceneDoc(title, body string) string { return "---\ntitle: " + title + "\n---\n\n" + body + "\n" }

// Stage is a page over its own fake plugin while a scene is set.
type Stage struct {
	p    *Page
	srv  *wikifake.Server
	w, h int
}

// inGerman shows the wiki in German, as after a choice that is not kept.
func (s *Stage) inGerman() {
	s.p.wiki.SetLanguage("de")
	s.p.loadPages()
	s.until(func() bool { _, now := s.p.languages(); return now == "de" })
}

// languageScenes are the scenes of a wiki in three languages, and in guideScenes its
// menu is guides.
var languageScenes = append([]string{"language", "language-menu", "not-translated"}, guideScenes...)

var guideScenes = []string{"guide", "guide-outline"}

func scenePagesInLanguages() map[string]string {
	return map[string]string{
		"en/_index.md":        sceneDoc("Harbour", "Start with the [tides](/tides/)."),
		"en/tides.md":         sceneDoc("Tides", "Twice a day the water comes and goes.\n\n## High water\n\nAt noon today."),
		"en/ropes.md":         sceneDoc("Ropes", "Coil them after use."),
		"en/boats/_index.md":  sceneDoc("Wooden boats", "All boats."),
		"en/boats/dory.md":    sceneDoc("Dory", "A small boat."),
		"de/_index.md":        sceneDoc("Hafen", "Zuerst die [Gezeiten](/tides/)."),
		"de/tides.md":         sceneDoc("Gezeiten", "Zweimal am Tag kommt und geht das Wasser. Siehe [Taue](/ropes/).\n\n## Hochwasser\n\nHeute Mittag."),
		"de/harbourmaster.md": sceneDoc("Hafenmeister", "Im Haus am Kai."),
		"de/lamps.md":         sceneDoc("Ampeln", "Rot und grün."),
		"de/boats/_index.md":  sceneDoc("Holzboote", "Alle Boote."),
		"de/boats/dory.md":    sceneDoc("Dory", "Ein kleines Boot."),
		"fr/_index.md":        sceneDoc("Port", "Le port."),
	}
}

// Scene builds the page in the named state, w by h pixels.
func Scene(name string, w, h int) *Page {
	systemLanguages = func() string { return "" } // a picture is the same everywhere
	pages := map[string]string{
		"_index.md":        sceneDoc("Welcome", "Start with the [setup guide](/guides/setup/)."),
		"about.md":         sceneDoc("About us", "Who we are."),
		"guides/_index.md": sceneDoc("Guides", "All guides."),
		"guides/setup.md": sceneDoc("Setup guide", "Do this first. It takes about ten minutes.\n\n## Next steps\n\n1. Read [about us](/about/).\n2. Look at the [tools](/guides/tools/).\n\n"+
			"| Tool | Use |\n|---|---|\n| Scale | Weigh the sample |\n| Label printer | Print the label |"),
		"guides/tools.md":  sceneDoc("Tools", "See the [setup guide](/guides/setup/#next-steps)."),
		"guides/secret.md": "---\ntitle: Not ready yet\nhidden: true\n---\n\nHidden.\n",
	}
	if slices.Contains(languageScenes, name) {
		pages = scenePagesInLanguages()
	}
	if slices.Contains(guideScenes, name) {
		maps.Copy(pages, map[string]string{
			"en/crew.md":       sceneDoc("Crew book", "For everybody on board."),
			"en/visitor.md":    sceneDoc("Visitor guide", "Report at the gate."),
			"en/deck/ropes.md": sceneDoc("Ropes on deck", "Coil them after use, with the sun.\n\n## Mooring\n\nTwo turns, then a hitch. See the [watch](/deck/watch/)."),
			"en/deck/watch.md": sceneDoc("The watch", "Two people, four hours."),
			"en/deck/night.md": sceneDoc("At night", "Lamps on."),
			"en/deck/fire.md":  sceneDoc("Fire", "Call out first."),
		})
	}
	if strings.Contains(name, "deck") {
		pages["talks/_index.md"] = sceneDoc("Talks", "What we show visitors.")
		pages["talks/tour.ss"] = sceneTour
	}
	if name == "site" {
		pages["guides/setup.md"] = strings.Replace(pages["guides/setup.md"], "\n---", "\nowner: Ada Moss\n---", 1)
	}
	s := &Stage{p: New(Options{App: "garnish-shots", AsSite: name == "site", ChatPanel: func() core.Widget { return core.NewBaseWidget("chat") }}), srv: wikifake.New(pages), w: w, h: h}
	if slices.Contains(languageScenes, name) {
		s.srv.Languages = []string{"en", "de", "fr"}
	}
	if slices.Contains(guideScenes, name) {
		s.srv.Guides = map[string]string{
			"books/crew.manifest":    "# On board\ntides.md\ndeck/ropes.md\n## Night\n$ deck/night.md\ndeck/watch.md\n# Safety\ndeck/fire.md\n",
			"books/visitor.manifest": "tides.md\n",
		}
	}
	if strings.HasPrefix(name, "repos") {
		s.srv.AddRepo("yard", "The yard", "g2", map[string]string{"_index.md": sceneDoc("The yard", "Cranes and rails.")})
		s.srv.AddRepo("runbooks", "Runbooks", "g3", map[string]string{"_index.md": sceneDoc("Runbooks", "What to do when.")})
	}
	if name == "guide-outline" {
		s.srv.Guides["books/crew.manifest"] += "$ deck/nets.md\nvisitor.manifest\n"
	}
	s.p.Wire(Binding{Endpoint: s.srv.Endpoint(), Token: wikifake.Token, Viewer: Viewer{ID: "u1", Name: "Ada"}})
	answer := make(chan struct{})
	if name == "loading" {
		s.srv.Hold = func(string, map[string]any) { <-answer }
	}
	zone = time.UTC // a picture is the same everywhere
	unpin := clock.Set(clock.Fixed(time.Unix(s.srv.Now+7200, 0)))
	s.p.AddUnmountCancel(func() { unpin(); close(answer); s.srv.Close() })
	s.frame()
	Scenes[name](s)
	s.p.Draw(canvas.NewCPUSurface(w, h)) // some widgets make their parts as they are drawn
	for range 40 {                       // motion settles
		s.frame()
	}
	return s.p
}

// SceneOverlay draws the dialogs that are open over a scene, a question on top.
func SceneOverlay(w core.Widget, surf canvas.Surface) {
	ask := w.(*Page).dialog("wiki-ask-dialog")
	for _, d := range w.(*Page).modals {
		if d.IsOpen() && d != ask {
			d.DrawOverlay(surf)
		}
	}
	if ask.IsOpen() {
		ask.DrawOverlay(surf)
	}
	if presentation != nil {
		presentation.DrawOverlay(surf)
		presentation = nil
	}
	if m := w.(*Page).bar.langs; m.IsOpen() {
		m.DrawOverlay(surf)
	}
	dispatch.SetFocus(nil)
}

// guidePane opens a guide and waits for what the server says of it.
func (s *Stage) guidePane() *GuidePane {
	const file = "/books/crew.manifest"
	s.open("d1", file)
	var g *GuidePane
	s.until(func() bool {
		for w := core.Widget(s.p.docs.EditorAt(file)); w != nil && g == nil; w = w.Parent() {
			g, _ = w.(*GuidePane)
		}
		return g != nil && g.checked != "" && g.editable
	})
	return g
}

func (s *Stage) frame() {
	s.p.Measure(render.Constraints{MaxW: s.w, MaxH: s.h})
	s.p.Layout(render.Rect{W: s.w, H: s.h})
	var update func(core.Widget)
	update = func(w core.Widget) {
		w.Update()
		for _, c := range slices.Clone(w.Children()) {
			if c.Base().IsVisible() {
				update(c)
			}
		}
	}
	update(s.p)
	for _, d := range s.p.modals {
		if d.IsOpen() {
			update(d)
		}
	}
	if presentation != nil {
		update(presentation)
	}
}

func (s *Stage) until(cond func() bool) {
	for end := time.Now().Add(20 * time.Second); !cond(); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(end) {
			panic(fmt.Sprintf("wikipage: a scene did not come about: page %q of %q, wanted %q, reading %v, opening %+v, access %v, notice %+v",
				s.p.active, s.p.ref, s.p.wanted, s.p.reading, s.p.opening, s.p.accessIn, s.p.notice()))
		}
		s.frame()
	}
}

func (s *Stage) page(ref files.Ref, path string) {
	s.open(ref, path)
	fe := s.p.docs.Explorer()
	for _, n := range slices.Backward(fe.VisibleNodes()) { // the last folder, which may be open for the page
		if e, ok := fe.EntryForNode(n); ok && e.IsDir {
			fe.ExpandKey(inputs.RowKey(e.Path))
			break
		}
	}
	s.until(func() bool { return len(s.p.docs.Explorer().VisibleNodes()) > 4 })
}

// open is page with the folders closed that do not lead to it.
func (s *Stage) open(ref files.Ref, path string) {
	s.until(func() bool { return s.p.accessIn && s.p.draftsIn && s.p.active != "" })
	if ref != s.p.ref {
		s.p.OpenDraft(ref)
	}
	s.p.openPath(path, "")
	s.until(func() bool { return s.p.active == path && s.p.PageTitle(path) != "" && s.p.pages() != nil })
}

func (s *Stage) typeText(text string) {
	ed := s.p.docs.EditorAt(s.p.active)
	ed.InsertText(editors.Position{NodeID: editors.LeavesInOrder(ed.Doc)[0].NodeID()}, text)
}

const sceneTour = `---
title: Harbour tour
---

---
title: Welcome
background: "#dbeafe"
---

# Welcome to the harbour

A walk of an hour, along the quay

---
title: What we see
---

# What we see

1. The fish market, open until noon
2. The [old crane](/about/)
3. The lighthouse

> Mind the ropes.

---
title: Boats
---

# Boats at the quay

| Boat | Built |
|---|---|
| Dory | 1931 |
| Tern | 1958 |
`

func (s *Stage) deck() *slides.Deck {
	return core.FindByID(s.p, "editor-/talks/tour.ss").(*docpage.SlidesTabPane).Deck()
}

// presentation is the dialog of the scene's deck while it is shown full screen. It is in
// no tree, as every overlay.
var presentation *dialogs.Dialog

// present shows slide i full screen.
func (s *Stage) present(i int) {
	d := dispatch.NewDispatcher()
	d.AttachOverlayLayer(overlay.NewLayer())
	defer dispatch.SetActiveDispatcher(dispatch.SetActiveDispatcher(d))
	s.deck().Present(i)
	presentation = overlay.Widgets()[0].(*dialogs.Dialog)
}
