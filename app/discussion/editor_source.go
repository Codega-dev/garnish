package discussion

import (
	"fmt"
	"strings"
	"time"

	"github.com/ricochet2200/glimmer/clock"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// Composer modes of a document discussion.
const (
	ModeSelection = "selection"
	ModeDocument  = "document"
)

// FilterComments is the key of the margin's filter that leaves suggestions out; ""
// is everything.
const FilterComments = "comments"

// Role is what the person may do in a margin.
type Role int

const (
	// RoleRead sees everything and changes nothing.
	RoleRead Role = iota
	// RoleComment also opens threads and replies, and changes, closes and
	// removes their own.
	RoleComment
	// RoleEdit also closes and removes everybody's, and settles suggestions.
	RoleEdit
)

const (
	// replySep joins a thread id and a reply's id, or its index when it has
	// none, into the reply's row id.
	replySep = ".r"
	// suggestionPrefix starts the row id of a suggestion.
	suggestionPrefix = "suggestion:"
	// maxShown bounds the text of a suggestion shown in its row, in runes.
	maxShown = 160
)

// EditorSource is the inputs.DiscussionSource over one editor's review: each
// pending suggestion is a Proposal, and each comment thread a root Comment
// (anchor from Resolve, resolution from Open) with its replies as children. It
// persists nothing.
//
// It also owns the host behaviour the margin needs: opening threads on the
// selection or the whole document, replying, changing, resolving and removing,
// settling suggestions, and Jump, which moves the caret to a row's text and tints
// every open thread.
//
// **invariant:** rows are always a rebuild of the editor's state: Page reads it
// fresh, and every mutation (or editor change, which can orphan an anchor)
// republishes ChangeReload.
// **invariant:** what the Role does not allow changes nothing, whoever asks.
type EditorSource struct {
	// OnThreadsChanged, when set, runs after a thread is opened, answered,
	// changed, resolved, reopened or removed here. It does not run for an edit to
	// the text, a settled suggestion or SetStore, so a host can save on it.
	OnThreadsChanged func()
	// OnText, when set, hears every change to the text, a co-editor's too.
	OnText func()
	// OnRefused, when set, hears why something the person wrote was not taken.
	// The text is back where it was typed.
	OnRefused func(why string)
	// NameOf is the name shown for an author id. Nil, or an empty answer, shows
	// the id.
	NameOf func(id string) string
	// Mentions, when set, offers the people for an "@" in a new comment or reply, as
	// inputs.Discussion.SetMentionSupplier says. One who is picked is written as
	// WriteMentions does. Bind reads it.
	Mentions func(query string, deliver func([]inputs.MentionCandidate))

	store   *editors.CommentStore
	ed      *editors.Editor
	author  string
	role    Role
	filter  string
	d       *inputs.Discussion
	changes core.Publisher[data.Change[inputs.Comment]]
}

var (
	_ inputs.DiscussionSource   = (*EditorSource)(nil)
	_ inputs.DiscussionFilterer = (*EditorSource)(nil)
)

// NewEditorSource binds store (the editor's own store when nil, created on
// demand) to ed, for someone who may edit. author signs new threads and replies;
// "" is "author".
func NewEditorSource(store *editors.CommentStore, ed *editors.Editor) *EditorSource {
	if store == nil && ed != nil {
		if ed.Comments == nil {
			ed.Comments = editors.NewCommentStore()
		}
		store = ed.Comments
	}
	s := &EditorSource{store: store, ed: ed, author: "author", role: RoleEdit}
	if ed != nil {
		ed.SubscribeChanged(func(string) {
			s.Reload()
			if s.OnText != nil {
				s.OnText()
			}
		})
	}
	return s
}

// SetStore points the source at store — a host that loads a new document
// into the same editor gives it a fresh store — and republishes the set and
// the highlights. A nil store is ignored.
func (s *EditorSource) SetStore(store *editors.CommentStore) {
	if store == nil {
		return
	}
	s.store = store
	s.Reload()
}

// SetAuthor re-signs future threads and replies (a live collab session
// promotes the OS-username default to the vouched peer id). "" is ignored.
func (s *EditorSource) SetAuthor(author string) {
	if author == "" {
		return
	}
	s.author = author
	s.Reload()
}

// SetRole sets what the person may do. It starts as RoleEdit.
func (s *EditorSource) SetRole(r Role) {
	s.role = r
	s.Reload()
}

func (s *EditorSource) name(id string) string {
	if s.NameOf != nil {
		if n := s.NameOf(id); n != "" {
			return n
		}
	}
	return id
}

// Count is the number of threads and suggestions.
func (s *EditorSource) Count() int {
	n := 0
	if s.store != nil {
		n = len(s.store.Threads())
	}
	if s.ed != nil {
		n += len(s.ed.Suggestions())
	}
	return n
}

// threadsChanged republishes the set after a change made here.
func (s *EditorSource) threadsChanged() {
	s.Reload()
	if s.OnThreadsChanged != nil {
		s.OnThreadsChanged()
	}
}

// Changes is the broadcast point the bound Discussion watches.
func (s *EditorSource) Changes() *core.Publisher[data.Change[inputs.Comment]] { return &s.changes }

// SetFilter implements inputs.DiscussionFilterer.
func (s *EditorSource) SetFilter(key string) {
	s.filter = key
	s.changes.Publish(data.Change[inputs.Comment]{Kind: data.ChangeReload})
}

// Reload republishes the whole set, with the threads whose surroundings have
// changed found again, and tints the text of the open ones.
func (s *EditorSource) Reload() {
	if s.ed != nil && s.store != nil && s.store == s.ed.Comments {
		s.ed.ReattachComments()
	}
	s.SyncHighlights()
	s.offerFilters()
	s.changes.Publish(data.Change[inputs.Comment]{Kind: data.ChangeReload})
}

// offerFilters shows the filter while there is something to tell apart.
func (s *EditorSource) offerFilters() {
	if s.d == nil || s.ed == nil {
		return
	}
	both := len(s.ed.Suggestions()) > 0 && s.store != nil && len(s.store.Threads()) > 0
	if both == s.d.HasFilters() {
		return
	}
	if !both {
		s.filter = ""
		s.d.SetFilters(nil)
		return
	}
	// Suggestions come first and have a bar of their own, so the filter only has to
	// get them out of the way.
	s.d.SetFilters([]inputs.ComboOption{{Value: "", Label: "All"}, {Value: FilterComments, Label: "Comments"}})
}

// Page serves every row, synchronously.
func (s *EditorSource) Page(_ data.Key, offset, limit int, done func(data.Page[inputs.Comment], error)) {
	if done == nil {
		return
	}
	done(Window(s.rows(), offset, limit), nil)
}

func (s *EditorSource) rows() []inputs.Comment {
	var out []inputs.Comment
	if s.ed != nil && s.filter != FilterComments {
		for _, g := range s.ed.Suggestions() {
			out = append(out, s.suggestionRow(g))
		}
	}
	if s.store == nil {
		return out
	}
	for _, th := range s.store.Threads() {
		root := s.rootOf(th)
		root.ReplyCount = len(th.Replies)
		out = append(out, root)
		for i, rp := range th.Replies {
			c := s.post(replyRow(th, i), rp.Author, rp.Text, rp.At)
			c.ParentID = th.ID
			out = append(out, c)
		}
	}
	return out
}

func replyRow(th *editors.CommentThread, i int) string {
	if id := th.Replies[i].ID; id != "" {
		return th.ID + replySep + id
	}
	return fmt.Sprintf("%s%s%d", th.ID, replySep, i)
}

// post is a row with what every post shows.
func (s *EditorSource) post(id, author, text string, at int64) inputs.Comment {
	var c inputs.Comment
	c.ID, c.Body = id, text
	c.Author.Name = s.name(author)
	c.Author.Initials = Initials(c.Author.Name)
	c.Mine = author == s.author && s.role >= RoleComment
	c.CanDelete = s.role == RoleEdit
	c.NoReply = s.role == RoleRead
	c.NoResolve = !c.Mine && s.role != RoleEdit
	if at > 0 {
		c.At = time.Unix(at, 0)
	}
	return c
}

func (s *EditorSource) suggestionRow(g editors.Suggestion) inputs.Comment {
	c := s.post(suggestionPrefix+g.ID(), g.By, "", g.At)
	c.Mine, c.CanDelete, c.NoReply = false, false, true
	c.Proposal = &inputs.CommentProposal{Summary: summary(g), Unplaced: g.Lost, Undecidable: s.role != RoleEdit}
	c.Anchor.Kind = inputs.AnchorQuote
	c.Anchor.Before, c.Anchor.Target, c.Anchor.After = g.Before, clip(g.Delete), g.After
	if g.Lost {
		c.Anchor.Status = inputs.AnchorOrphaned
	}
	return c
}

// summary says what a suggestion does.
func summary(g editors.Suggestion) string {
	switch {
	case g.Restyled:
		return "Change how “" + clip(g.Delete) + "” looks or where it links"
	case g.Insert != "" && g.Delete != "":
		return "Replace “" + clip(g.Delete) + "” with “" + clip(g.Insert) + "”"
	case g.Delete != "":
		return "Delete “" + clip(g.Delete) + "”"
	}
	return "Add “" + clip(g.Insert) + "”"
}

func clip(s string) string {
	r := []rune(s)
	if len(r) <= maxShown {
		return s
	}
	return string(r[:maxShown]) + "…"
}

func (s *EditorSource) rootOf(th *editors.CommentThread) inputs.Comment {
	c := s.post(th.ID, th.Author, th.Text, th.At)
	a := th.Anchor
	c.Anchor.Before, c.Anchor.Target, c.Anchor.After = a.Before, a.Target, a.After
	var status editors.AnchorStatus = editors.AnchorOrphaned
	if s.ed != nil {
		_, status = s.store.Resolve(th, s.ed.Doc)
	}
	switch {
	case status == editors.AnchorDocLevel:
		c.Anchor.Kind = inputs.AnchorDocument
	case a.Before == "" && a.Target == "" && a.After == "":
		c.Anchor.Kind = inputs.AnchorBlock
	default:
		c.Anchor.Kind = inputs.AnchorQuote
	}
	if status == editors.AnchorOrphaned {
		c.Anchor.Status = inputs.AnchorOrphaned
	}
	if !th.Open {
		c.Resolution.State = inputs.Resolved
	}
	return c
}

// threadOf resolves a row id (a thread or one of its replies) to its thread,
// and the index of the reply, -1 for the thread itself.
func (s *EditorSource) threadOf(id string) (*editors.CommentThread, int) {
	if s.store == nil {
		return nil, -1
	}
	top, _, isReply := strings.Cut(id, replySep)
	th := s.store.Get(top)
	if th == nil || !isReply {
		return th, -1
	}
	for i := range th.Replies {
		if replyRow(th, i) == id {
			return th, i
		}
	}
	return nil, -1
}

// suggestionOf resolves a row id to a pending suggestion.
func (s *EditorSource) suggestionOf(row string) (editors.Suggestion, bool) {
	id, ok := strings.CutPrefix(row, suggestionPrefix)
	if !ok || s.ed == nil {
		return editors.Suggestion{}, false
	}
	for _, g := range s.ed.Suggestions() {
		if g.ID() == id {
			return g, true
		}
	}
	return editors.Suggestion{}, false
}

// Modes are the composer's two ways to open a thread.
func Modes() []inputs.DiscussionMode {
	return []inputs.DiscussionMode{
		{Key: ModeSelection, Label: "Selection", Placeholder: "Comment on the selection…", SubmitLabel: "Comment"},
		{Key: ModeDocument, Label: "Document", Placeholder: "Comment on the document…", SubmitLabel: "Comment"},
	}
}

// Add opens a thread on the editor's selection (or the whole document when
// onDocument) and returns its id; "" when there is nothing to anchor to or the
// person may not comment.
func (s *EditorSource) Add(onDocument bool, text string) string {
	if s.role < RoleComment || s.store == nil || s.ed == nil || strings.TrimSpace(text) == "" {
		return ""
	}
	anchor := editors.AnchorForDoc(s.ed.Doc)
	if !onDocument {
		if anchor = editors.AnchorForRange(s.ed.Doc, s.ed.Selection); anchor.BlockHint == "" {
			return ""
		}
	}
	th := s.store.Add(anchor, s.author, text)
	th.At = clock.Now().Unix()
	s.threadsChanged()
	return th.ID
}

// Reply appends a follow-up to the thread id (or the thread of a reply id), and
// reports whether it did.
func (s *EditorSource) Reply(id, text string) bool {
	th, _ := s.threadOf(id)
	if s.role < RoleComment || th == nil || strings.TrimSpace(text) == "" {
		return false
	}
	s.store.Reply(th.ID, s.author, text, clock.Now().Unix())
	s.threadsChanged()
	return true
}

// may reports whether the person may close or remove what author wrote.
func (s *EditorSource) may(author string) bool {
	return s.role == RoleEdit || s.role == RoleComment && author == s.author
}

// Edit changes the text of a post of the person's own.
func (s *EditorSource) Edit(id, text string) {
	th, i := s.threadOf(id)
	switch text = strings.TrimSpace(text); {
	case th == nil || text == "" || s.role < RoleComment:
		return
	case i >= 0 && th.Replies[i].Author == s.author:
		th.Replies[i].Text = text
	case i < 0 && th.Author == s.author:
		th.Text = text
	default:
		return
	}
	s.threadsChanged()
}

// Remove deletes a post: a thread with its replies, or one reply.
func (s *EditorSource) Remove(id string) {
	th, i := s.threadOf(id)
	switch {
	case th == nil:
		return
	case i >= 0 && s.may(th.Replies[i].Author):
		th.Replies = append(th.Replies[:i:i], th.Replies[i+1:]...)
	case i < 0 && s.may(th.Author):
		s.store.Remove(th.ID)
	default:
		return
	}
	s.threadsChanged()
}

// SetOpen resolves (false) or reopens (true) a thread.
func (s *EditorSource) SetOpen(id string, open bool) {
	if th, _ := s.threadOf(id); th != nil && s.may(th.Author) {
		s.store.SetOpen(th.ID, open)
		s.threadsChanged()
	}
}

// Settle accepts or rejects a suggestion, in one undo step.
func (s *EditorSource) Settle(row string, accept bool) {
	g, ok := s.suggestionOf(row)
	if !ok || s.role != RoleEdit {
		return
	}
	if accept {
		s.ed.AcceptSuggestion(g.IDs...)
	} else if s.ed.RejectSuggestion(g.IDs...) && g.Lost {
		s.Reload() // it was in no text, so no edit announces it
	}
}

// Jump moves the caret to the row's text and tints every open thread. Orphaned
// and document-level rows have nowhere to land.
func (s *EditorSource) Jump(id string) {
	if s.ed == nil {
		return
	}
	if g, ok := s.suggestionOf(id); ok {
		s.ed.GoToSuggestion(g.ID())
		return
	}
	th, _ := s.threadOf(id)
	if th == nil {
		return
	}
	r, status := s.store.Resolve(th, s.ed.Doc)
	if status != editors.AnchorAttached {
		return
	}
	s.ed.GoTo(r)
	s.SyncHighlights()
}

// SyncHighlights tints every open attached thread's range in the editor.
func (s *EditorSource) SyncHighlights() {
	if s.ed == nil || s.store == nil {
		return
	}
	tint := theme.Active().Tokens.Primary
	tint.A = 0x40
	var marks []editors.MarkHighlight
	for _, h := range s.store.Highlights(s.ed.Doc) {
		marks = append(marks, editors.MarkHighlight{Range: h.Range, Color: tint})
	}
	s.ed.SetMarkHighlights(marks)
}

// GiveBack puts text the person wrote in the composer.
func (s *EditorSource) GiveBack(text string) {
	if s.d != nil {
		s.d.GiveBack(inputs.DiscussionSubmission{Text: text})
	}
}

// Unsent reports whether the person is writing a comment or a reply that they have not sent.
func (s *EditorSource) Unsent() bool { return s.d != nil && s.d.Unsent() }

// Bind mounts the source on d: Selection / Document modes, the source
// itself, and the commands. Text that cannot be taken goes back to where it was
// typed.
func (s *EditorSource) Bind(d *inputs.Discussion) {
	s.d = d
	d.SetFollowNewest(false)
	d.SetModes(Modes())
	d.SetSource(s)
	if s.Mentions != nil { // else a host may have set one itself
		d.SetMentionSupplier(s.Mentions)
	}
	d.SubscribeSubmitted(func(sub inputs.DiscussionSubmission) {
		text := WriteMentions(sub.Text, sub.Mentions)
		took, why := false, ""
		if sub.ParentID != "" {
			took, why = s.Reply(sub.ParentID, text), "The comment you answered is gone, or you may not comment here."
		} else {
			took, why = s.Add(sub.ModeKey == ModeDocument, text) != "", "There is no text to attach it to: click in the text first, or comment on the document."
		}
		if took {
			return
		}
		if s.role < RoleComment {
			why = "You cannot comment here now."
		}
		d.GiveBack(sub)
		if s.OnRefused != nil {
			s.OnRefused(why)
		}
	})
	d.SubscribeEditRequested(func(e inputs.DiscussionEdit) { s.Edit(e.ID, e.Text) })
	d.SubscribeDeleteRequested(s.Remove)
	d.SubscribeResolveRequested(func(r inputs.DiscussionResolve) {
		if strings.HasPrefix(r.ID, suggestionPrefix) {
			s.Settle(r.ID, r.State == inputs.Accepted)
			return
		}
		s.SetOpen(r.ID, r.State != inputs.Resolved)
	})
	d.SubscribeJumpRequested(s.Jump)
	s.Reload()
}
