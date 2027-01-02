//go:build wikireal

package wikipage

import (
	"slices"
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// listsDrafts has Eli look after the draft in the list: what it changes, a comment that
// mentions Emma, who it is given to, and its name. Rita reads along.
func (s *story) listsDrafts() {
	eli, rita, emma := s.eli, s.rita, s.srv.People["emma"]
	was := eli.p.draftRow(s.draft).Name
	opened := func(r *rig) {
		r.p.OpenDrafts()
		r.until("the drafts", func() bool { return r.p.servedList.view != nil && r.partOf(0, "wiki-listed-more") != nil })
		r.press("wiki-listed-more") // the story has one draft
		r.until("its discussion", func() bool { return len(r.p.servedList.talks) == 1 })
	}
	opened(eli)
	shown := func() string {
		if f, _ := core.FindByID(eli.p.servedList.view, "wiki-changed-file").(*ChangedFile); f != nil {
			return f.what()
		}
		return ""
	}
	eli.until("the draft's changes", func() bool { return strings.Contains(shown(), " · /guides/") })
	eli.until("the page with suggestions", func() bool {
		return slices.ContainsFunc(eli.rows("wiki-listed-todo"), func(row string) bool { return strings.Contains(row, "suggestions to settle") })
	})
	files := eli.widget("wiki-listed-files").(*inputs.Tree)
	eli.still(files) // what is to do comes by itself, and moves the files down
	eli.row(files, "Setup")
	eli.until("what changed on the page", func() bool {
		return strings.HasPrefix(shown(), "Changed · /guides/setup.md") && strings.Contains(shown(), " change")
	})
	eli.shot("5-draft-changes")

	var who []inputs.MentionCandidate
	eli.p.mentions("emma", func(c []inputs.MentionCandidate) { who = c })
	eli.until("Emma among the people", func() bool { return len(who) == 1 && who[0].Name == emma.Name })
	talk := eli.p.servedList.talks[0]
	talk.send(inputs.DiscussionSubmission{Text: "@" + emma.Name + " have a look", Mentions: []inputs.Mention{{ID: who[0].ID, Name: who[0].Name}}})
	eli.until("the comment", func() bool { return len(talk.source.Items) == 1 })
	eli.shot("5-draft-comments")

	opened(rita)
	other := rita.p.servedList.talks[0]
	rita.until("the comment, at the reader's", func() bool { return len(other.source.Items) == 1 })
	if got := other.source.Items[0]; got.Body != "[@"+emma.Name+"](user:"+emma.ID+") have a look" || got.Author.Name != s.srv.People["eli"].Name {
		rita.Errorf("the comment came as %+v", got)
	}

	eli.frame() // a dialog opens in the window drawn last, which was Rita's
	eli.p.openAssign(s.draft)
	eli.until("the page to assign it", func() bool { return eli.servedOpen() && !eli.p.servedPage.view.Missing() })
	eli.p.input("wiki-given-find").SetText("emma")
	eli.until("Emma to choose", func() bool {
		rows := eli.rows("wiki-given-list")
		return len(rows) == 1 && strings.HasPrefix(rows[0], emma.Name)
	})
	eli.row(eli.widget("wiki-given-list").(*inputs.Tree), eli.rows("wiki-given-list")[0])
	eli.until("the choice to be made", func() bool { return !eli.servedOpen() })
	for name, r := range map[string]*rig{"Eli": eli, "Rita": rita} {
		r.until("the assignee on "+name+"'s screen", func() bool { return r.p.draftRow(s.draft).AssigneeName == emma.Name })
	}

	rename := func(to string) {
		eli.frame()
		eli.p.openRename(s.draft)
		eli.until("the page to rename it", func() bool { return eli.servedOpen() && !eli.p.servedPage.view.Missing() })
		eli.p.input("wiki-named-name").SetText(to)
		eli.press("wiki-named-ok")
		for name, r := range map[string]*rig{"Eli": eli, "Rita": rita} {
			r.until("the name on "+name+"'s screen", func() bool { return r.p.draftRow(s.draft).Name == to })
		}
	}
	rename("Lights")
	rename(was) // the later steps know it by that
	for _, r := range []*rig{eli, rita} {
		r.chooseDraft(s.draft, "/guides/watch.md")
	}
}
