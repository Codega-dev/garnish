package wikipage

import (
	"cmp"
	"time"

	"example.com/garnish/app/discussion"
	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/inputs"
)

// This file is what the discussion of a draft needs beside its comments.

// mentionsShown is how many people an "@" offers.
const mentionsShown = 6

var draftTalkModes = []inputs.DiscussionMode{{Key: "comment", Label: "Comment", Placeholder: "Comment on this draft…", SubmitLabel: "Comment"}}

// commentItems are the comments on a draft as a discussion shows them.
func (p *Page) commentItems(comments []wikifs.DraftComment) []inputs.Comment {
	items := make([]inputs.Comment, len(comments))
	for i, c := range comments {
		it := &items[i]
		it.ID, it.Body = "c"+itoa(i), c.Text
		it.Author.Name = cmp.Or(c.AuthorName, p.personName(c.Author))
		it.Author.Initials = discussion.Initials(it.Author.Name)
		it.At, _ = time.Parse(time.RFC3339, c.At)
		it.NoReply, it.NoResolve = true, true
	}
	return items
}

// mentions offers people for an "@". Who may not ask for them is offered nobody.
func (p *Page) mentions(query string, deliver func([]inputs.MentionCandidate)) {
	p.aside.mentions++
	n := p.aside.mentions
	p.wiki.People(query, func(people []wikifs.Person, err error) {
		if n != p.aside.mentions {
			return
		}
		var out []inputs.MentionCandidate
		for _, who := range people {
			if who.Name != "" && len(out) < mentionsShown {
				out = append(out, inputs.MentionCandidate{ID: who.ID, Name: who.Name, Detail: who.Email})
			}
		}
		deliver(out)
	})
}
