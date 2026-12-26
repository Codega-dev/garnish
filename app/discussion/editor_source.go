package discussion

import (
	"fmt"
	"strings"
	"time"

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

// replySep joins a thread id and a reply's index into the reply's row id.
const replySep = ".r"

// EditorSource is the inputs.DiscussionSource over one editor's comment
// store: each thread is a root Comment (anchor from Resolve, status
// attached or orphaned, resolution from Open) with its replies as its
// children. The store is session-local (DOCX tabs seed it from the
// flavor); this source persists nothing.
//
// It also owns the host behaviour the margin needs: opening threads on the
// selection or the whole document, replying, resolving, and Jump, which
// moves the caret to a thread's range and tints every open thread.
//
// **invariant:** rows are always a rebuild of the store — Page reads it
// fresh, and every mutation (or editor change, which can orphan an anchor)
// republishes ChangeReload.
type EditorSource struct {
	// OnThreadsChanged, when set, runs after a thread is opened, answered,
	// resolved or reopened here. It does not run for an edit to the text or
	// for SetStore, so a host can save on it.
	OnThreadsChanged func()
	// NameOf is the name shown for an author id. Nil, or an empty answer, shows
	// the id.
	NameOf func(id string) string

	store    *editors.CommentStore
	ed       *editors.Editor
	author   string
	readOnly bool
	changes  core.Publisher[data.Change[inputs.Comment]]
}

var _ inputs.DiscussionSource = (*EditorSource)(nil)

// NewEditorSource binds store (the editor's own store when nil, created on
// demand) to ed. author signs new threads and replies; "" is "author".
func NewEditorSource(store *editors.CommentStore, ed *editors.Editor) *EditorSource {
	if store == nil && ed != nil {
		if ed.Comments == nil {
			ed.Comments = editors.NewCommentStore()
		}
		store = ed.Comments
	}
	s := &EditorSource{store: store, ed: ed, author: "author"}
	if ed != nil {
		ed.SubscribeChanged(func(string) { s.Reload() })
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
	s.SyncHighlights()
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

// SetReadOnly turns commenting off (true) or on. While it is off, Add, Reply
// and SetOpen do nothing; the threads still show and Jump still works.
func (s *EditorSource) SetReadOnly(on bool) { s.readOnly = on }

func (s *EditorSource) name(id string) string {
	if s.NameOf != nil {
		if n := s.NameOf(id); n != "" {
			return n
		}
	}
	return id
}

// Count is the number of threads.
func (s *EditorSource) Count() int {
	if s.store == nil {
		return 0
	}
	return len(s.store.Threads())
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

// Reload republishes the whole set.
func (s *EditorSource) Reload() {
	s.changes.Publish(data.Change[inputs.Comment]{Kind: data.ChangeReload})
}

// Page serves every thread, synchronously.
func (s *EditorSource) Page(_ data.Key, offset, limit int, done func(data.Page[inputs.Comment], error)) {
	if done == nil {
		return
	}
	done(Window(s.rows(), offset, limit), nil)
}

func (s *EditorSource) rows() []inputs.Comment {
	if s.store == nil {
		return nil
	}
	var out []inputs.Comment
	for _, th := range s.store.Threads() {
		root := s.rootOf(th)
		out = append(out, root)
		for i, rp := range th.Replies {
			var c inputs.Comment
			c.ID, c.ParentID, c.Body = fmt.Sprintf("%s%s%d", th.ID, replySep, i), th.ID, rp.Text
			c.Author.Name = s.name(rp.Author)
			c.Author.Initials = Initials(c.Author.Name)
			c.Mine = rp.Author == s.author
			if rp.At > 0 {
				c.At = time.Unix(rp.At, 0)
			}
			out = append(out, c)
		}
		out[len(out)-len(th.Replies)-1].ReplyCount = len(th.Replies)
	}
	return out
}

func (s *EditorSource) rootOf(th *editors.CommentThread) inputs.Comment {
	var c inputs.Comment
	c.ID, c.Body = th.ID, th.Text
	c.Author.Name = s.name(th.Author)
	c.Author.Initials = Initials(c.Author.Name)
	c.Mine = th.Author == s.author
	if th.At > 0 {
		c.At = time.Unix(th.At, 0)
	}
	a := th.Anchor
	c.Anchor.Before, c.Anchor.Target, c.Anchor.After = a.Before, a.Target, a.After
	var status editors.AnchorStatus = editors.AnchorOrphaned
	if s.ed != nil && s.store != nil {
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

// threadOf resolves a row id (a thread or one of its replies) to its thread.
func (s *EditorSource) threadOf(id string) *editors.CommentThread {
	if s.store == nil {
		return nil
	}
	if i := strings.Index(id, replySep); i >= 0 {
		id = id[:i]
	}
	return s.store.Get(id)
}

// Modes are the composer's two ways to open a thread.
func Modes() []inputs.DiscussionMode {
	return []inputs.DiscussionMode{
		{Key: ModeSelection, Label: "Selection", Placeholder: "Comment on the selection…", SubmitLabel: "Comment"},
		{Key: ModeDocument, Label: "Document", Placeholder: "Comment on the document…", SubmitLabel: "Comment"},
	}
}

// Add opens a thread on the editor's selection (or the whole document when
// onDocument) and returns its id; "" when there is nothing to anchor to.
func (s *EditorSource) Add(onDocument bool, text string) string {
	if s.readOnly || s.store == nil || s.ed == nil || strings.TrimSpace(text) == "" {
		return ""
	}
	anchor := editors.AnchorForRange(s.ed.Doc, s.ed.Selection)
	if onDocument {
		anchor = editors.AnchorForDoc(s.ed.Doc)
	}
	th := s.store.Add(anchor, s.author, text)
	s.SyncHighlights()
	s.threadsChanged()
	return th.ID
}

// Reply appends a follow-up to the thread id (or the thread of a reply id).
func (s *EditorSource) Reply(id, text string) {
	th := s.threadOf(id)
	if s.readOnly || th == nil || strings.TrimSpace(text) == "" {
		return
	}
	s.store.Reply(th.ID, s.author, text, time.Now().Unix())
	s.threadsChanged()
}

// SetOpen resolves (false) or reopens (true) a thread.
func (s *EditorSource) SetOpen(id string, open bool) {
	if th := s.threadOf(id); th != nil && !s.readOnly {
		s.store.SetOpen(th.ID, open)
		s.SyncHighlights()
		s.threadsChanged()
	}
}

// Jump moves the caret to the thread's range and tints every open thread.
// Orphaned and document-level threads have nowhere to land.
func (s *EditorSource) Jump(id string) {
	th := s.threadOf(id)
	if th == nil || s.ed == nil {
		return
	}
	r, status := s.store.Resolve(th, s.ed.Doc)
	if status != editors.AnchorAttached {
		return
	}
	s.ed.Selection = r
	s.SyncHighlights()
	s.ed.Repaint()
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

// Bind mounts the source on d: Selection / Document modes, the source
// itself, and the commands — submit opens a thread or replies, Resolve and
// Reopen flip a thread, Jump moves the caret.
func (s *EditorSource) Bind(d *inputs.Discussion) {
	d.SetModes(Modes())
	d.SetSource(s)
	d.SubscribeSubmitted(func(sub inputs.DiscussionSubmission) {
		if sub.ParentID != "" {
			s.Reply(sub.ParentID, sub.Text)
			return
		}
		s.Add(sub.ModeKey == ModeDocument, sub.Text)
	})
	d.SubscribeResolveRequested(func(r inputs.DiscussionResolve) {
		s.SetOpen(r.ID, r.State != inputs.Resolved)
	})
	d.SubscribeJumpRequested(s.Jump)
	s.SyncHighlights()
}
