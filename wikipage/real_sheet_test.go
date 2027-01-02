//go:build wikireal

package wikipage

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"example.com/garnish/servedhost"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/overlay"
)

// inCards are the widgets with an ID in all cards of a page.
func inCards[W core.Widget](in core.Widget, id string) (out []W) {
	if in == nil {
		return nil
	}
	if w, ok := in.(W); ok && in.ID() == id {
		out = append(out, w)
	}
	for _, c := range in.Children() {
		out = append(out, inCards[W](c, id)...)
	}
	return out
}

// answersAList goes through the plugin's page for a list of questions: somebody who may not use
// it, and somebody who types a question, takes it out, opens a file, has it answered and keeps
// the answers.
func (s *story) answersAList() {
	s.srv.AddSearch("eli")
	rita, eli := s.enter("rita", solo()), s.enter("eli", solo())
	together(rita, eli)
	page := func(r *rig) core.Widget {
		if v := r.p.search.sheet.view; v != nil && r.visible("wiki-sheet-served") {
			return v
		}
		return nil
	}
	shown := func(r *rig, id string) bool {
		for w := core.FindByID(page(r), id); w != nil; w = w.Parent() {
			if !w.Base().IsVisible() {
				return false
			}
		}
		return true
	}
	for _, r := range []*rig{rita, eli} {
		r.p.OpenAnswers()
		r.until("the page", func() bool { return page(r) != nil })
	}

	why := func() string { return core.FindByID(page(rita), "wiki-sheet-progress").(*inputs.Label).Text }
	rita.until("a word that she may not", func() bool { return why() != "" && shown(rita, "wiki-sheet-progress") })
	for _, id := range []string{"wiki-sheet-upload", "wiki-sheet-download", "wiki-sheet-clear", "wiki-sheet-add"} {
		if shown(rita, id) {
			s.Errorf("somebody who may not is offered %s", id)
		}
	}
	if n := len(inCards[*inputs.TextInput](page(rita), "wiki-row-question")); n != 0 {
		s.Errorf("and %d questions", n)
	}
	rita.shot("answers-refused")

	questions := func() []*inputs.TextInput {
		return inCards[*inputs.TextInput](page(eli), "wiki-row-question")
	}
	asked := func() string {
		var out []string
		for _, in := range questions() {
			out = append(out, in.Text())
		}
		return strings.Join(out, "|")
	}
	s.Cleanup(func() {
		if s.Failed() {
			s.Logf("Eli's list has %q, with the notes %+v", asked(), eli.notes)
		}
	})
	tap := func(id string) {
		s.Helper()
		eli.frame() // what came last has its place now
		eli.tapIn(page(eli), id)
	}
	eli.until("an empty question", func() bool { return shown(eli, "wiki-sheet-add") && len(questions()) == 1 && asked() == "" })
	tap("wiki-row-question")
	eli.keys("Who winds the clock?")
	if asked() != "Who winds the clock?" {
		s.Fatalf("after typing, the list has %q", asked())
	}
	tap("wiki-sheet-add")
	eli.until("a second question", func() bool { return asked() == "Who winds the clock?|" })
	tap("wiki-row-delete")
	eli.until("the first to be gone", func() bool { return asked() == "" && len(questions()) == 1 })

	folder := s.TempDir()
	load := func(name, text string) {
		file := filepath.Join(folder, name)
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			s.Fatal(err)
		}
		tap("wiki-sheet-upload")
		dialog := func() core.Widget {
			for _, o := range overlay.Widgets() {
				if core.FindByID(o, "pick-file.name") != nil {
					return o
				}
			}
			return nil
		}
		eli.until("the dialog for the file", func() bool { return dialog() != nil })
		core.FindByID(dialog(), "pick-file.name").(*inputs.TextInput).SetText(file)
		core.FindByID(dialog(), "pick-file.open").(*inputs.Button).TriggerClick()
	}
	// The largest file that the page takes gets to the plugin, and a larger one is not sent.
	most := "Question\nWho paints the pier?\n" // and empty lines
	most += strings.Repeat("\n", servedhost.MaxFile-len(most))
	load("larger.csv", most+"\n")
	eli.until("a word that it is too large", func() bool {
		return strings.Contains(eli.note("wiki-served:").Text, "larger.csv could not be read: it is larger than 5 MB")
	})
	load("most.csv", most)
	eli.until("the question of the largest file", func() bool { return strings.HasSuffix(asked(), "Who paints the pier?") })
	load("questions.csv", "No.;Question\n1;Who should keep the light?\n2;What does nobody know?\n")
	eli.until("the questions of the file", func() bool { return strings.HasSuffix(asked(), "Who should keep the light?|What does nobody know?") })
	answers := func() []string {
		var out []string
		for _, in := range inCards[*inputs.TextInput](page(eli), "wiki-row-answer") {
			out = append(out, in.Text())
		}
		return out
	}
	states := func() []string {
		var out []string
		for _, l := range inCards[*inputs.Label](page(eli), "wiki-row-state") {
			out = append(out, l.Text)
		}
		return out
	}
	eli.until("the answers", func() bool {
		return strings.Contains(strings.ToLower(strings.Join(answers(), "")), "light") && slices.Contains(states(), "The pages do not say.")
	})
	eli.shot("answers")

	var name, text string
	eli.p.opts.SaveFile = func(n string, data []byte, done func(error)) { name, text = n, string(data); done(nil) }
	tap("wiki-sheet-download")
	eli.until("the file with the answers", func() bool { return name != "" })
	if name != "answers.csv" || !strings.Contains(text, "Who should keep the light?") || !strings.Contains(text, "||guides/watch.md") {
		s.Errorf("%s has %q", name, text)
	}
}
