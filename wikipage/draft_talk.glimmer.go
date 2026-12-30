// Edit this file visually:
//
//	GARNISH_OPEN=wikipage/draft_talk.glimmer.go go run ./cmd/garnish
package wikipage

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (draftTalk *DraftTalk) Build() {
	draftTalk.SetLayout(layout.NewVerticalLayout(0))
	draftTalk.SetStretch(1, 0)
	wiki_draft_talk_thread := inputs.NewDiscussion("wiki-draft-talk-thread")
	wiki_draft_talk_thread.OverflowY = inputs.OverflowVisible
	wiki_draft_talk_thread.SetStretch(1, 0)
	draftTalk.AddChild(wiki_draft_talk_thread)

	// Wires
	wiki_draft_talk_thread.SubscribeSubmitted(func(v inputs.DiscussionSubmission) { draftTalk.send(v) })
}
