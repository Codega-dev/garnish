//go:build shots

package wikipage

import (
	"slices"
	"time"

	"example.com/garnish/internal/wikifake"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/render"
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
		s.p.sendPublish("d1")
		s.until(func() bool { return s.p.general != nil })
	},
	"missing": func(s *Stage) {
		s.page("", "/_index.md")
		s.p.OpenHref("/guides/instal/")
		s.until(func() bool { return s.p.missing != nil })
	},
	"signatures": func(s *Stage) {
		s.srv.With(func() { s.srv.Signs = sceneSigns })
		s.page("d1", "/about.md")
		s.p.openSignatures()
		s.until(func() bool { return s.p.review.signView != nil })
	},
	"drafts": func(s *Stage) {
		s.srv.With(func() {
			s.srv.Pages["d1"]["about.md"] = sceneDoc("About us", "Changed.")
			s.srv.Drafts["d1"].Comments = "2026-12-21 09:12 ada@example.com: Please check the numbers on About us."
			s.srv.Pages["d2"] = map[string]string{}
			s.srv.Drafts["d2"] = &wikifake.Draft{Name: "Winter schedule", Creator: "bob@example.com", Errors: 1}
		})
		s.page("d1", "/about.md")
		s.p.openDrafts()
		s.until(func() bool { return s.p.review.draftView != nil && s.p.find("wiki-drafts-view").IsVisible() })
	},
	"history": func(s *Stage) {
		s.srv.With(func() {
			s.srv.History = []map[string]any{
				{"sha": "abc", "date": "2026-12-21T10:00:00Z", "message": "Say when to start", "diff": "@@ -5 +5 @@\n-Do this.\n+Do this first."},
				{"sha": "def", "date": "2026-12-18T16:30:00Z", "message": "Add the setup guide", "diff": "+Do this."}}
		})
		s.page("", "/guides/setup.md")
		s.p.openHistory()
		s.until(func() bool { return len(s.p.review.revisions) > 0 })
	},
	"new-page": func(s *Stage) {
		s.page("d1", "/guides/setup.md")
		s.p.openNew("/guides", "Moving day", false)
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

// Scene builds the page in the named state, w by h pixels.
func Scene(name string, w, h int) *Page {
	pages := map[string]string{
		"_index.md":        sceneDoc("Welcome", "Start with the [setup guide](/guides/setup/)."),
		"about.md":         sceneDoc("About us", "Who we are."),
		"guides/_index.md": sceneDoc("Guides", "All guides."),
		"guides/setup.md": sceneDoc("Setup guide", "Do this first. It takes about ten minutes.\n\n## Next steps\n\n1. Read [about us](/about/).\n2. Look at the [tools](/guides/tools/).\n\n"+
			"| Tool | Use |\n|---|---|\n| Scale | Weigh the sample |\n| Label printer | Print the label |"),
		"guides/tools.md":  sceneDoc("Tools", "See the [setup guide](/guides/setup/#next-steps)."),
		"guides/secret.md": "---\ntitle: Not ready yet\nhidden: true\n---\n\nHidden.\n",
	}
	s := &Stage{p: New(Options{ChatPanel: func() core.Widget { return core.NewBaseWidget("chat") }}), srv: wikifake.New(pages), w: w, h: h}
	s.p.Wire(Binding{Endpoint: s.srv.Endpoint(), Token: wikifake.Token, Viewer: Viewer{ID: "u1", Name: "Ada"}})
	answer := make(chan struct{})
	if name == "loading" {
		s.srv.Hold = func(string, map[string]any) { <-answer }
	}
	s.p.AddUnmountCancel(func() { close(answer); s.srv.Close() })
	s.frame()
	Scenes[name](s)
	s.p.Draw(canvas.NewCPUSurface(w, h)) // some widgets make their parts as they are drawn
	for range 40 {                       // motion settles
		s.frame()
	}
	return s.p
}

// SceneOverlay draws the dialog that is open over a scene.
func SceneOverlay(w core.Widget, surf canvas.Surface) {
	for _, d := range w.(*Page).modals {
		if d.IsOpen() {
			d.DrawOverlay(surf)
		}
	}
	dispatch.SetFocus(nil)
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
}

func (s *Stage) until(cond func() bool) {
	for end := time.Now().Add(20 * time.Second); !cond(); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(end) {
			panic("wikipage: a scene did not come about")
		}
		s.frame()
	}
}

func (s *Stage) page(ref files.Ref, path string) {
	s.until(func() bool { return s.p.accessIn && s.p.draftsIn && s.p.active != "" })
	if ref != s.p.ref {
		s.p.OpenDraft(ref)
	}
	s.p.openPath(path, "")
	s.until(func() bool { return s.p.active == path && s.p.PageTitle(path) != "" && s.p.pages() != nil })
	s.p.docs.Explorer().Tree.ToggleExpand(s.p.docs.Explorer().VisibleNodes()[len(s.p.docs.Explorer().VisibleNodes())-1])
	s.until(func() bool { return len(s.p.docs.Explorer().VisibleNodes()) > 4 })
}

func (s *Stage) typeText(text string) {
	ed := s.p.docs.EditorAt(s.p.active)
	ed.InsertText(editors.Position{NodeID: editors.LeavesInOrder(ed.Doc)[0].NodeID()}, text)
}
