package wikifs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/ricochet2200/glimmer/files"
)

// This file is the plugin's other handlers, typed: what the person may do, the
// life of a draft, checks, history, signatures, stored images and PDFs. Each
// call returns at once and runs done once, from Poll. A call that was out when
// the server was switched answers ErrServerSwitched. Failures reach only done,
// not SubscribeError.

// SigningHeader carries a signing proof beside the call it is for.
const SigningHeader = "X-Omni-Signing-Proof"

func (w *WikiFS) bound(c conn) bool { return w.current().epoch == c.epoch }

// ask runs one handler in the background.
func ask[T any](w *WikiFS, op string, header map[string]string, req any, done func(T, error)) {
	c := w.current()
	go func() {
		var out T
		err := w.callWith(context.Background(), c, op, header, req, &out)
		w.enqueue(func() {
			if !w.bound(c) {
				err = ErrServerSwitched
			}
			if err != nil {
				var zero T
				done(zero, err)
				return
			}
			done(out, nil)
		})
	}()
}

// Access is what the caller may do. It is advice: the server decides each call.
type Access struct {
	Read    bool `json:"read"`
	Edit    bool `json:"edit"`
	Publish bool `json:"publish"`
	// Improve: a text can be improved, once the server has a model (chat.models).
	Improve bool `json:"improve"`
}

// Access asks what the caller may do (wiki.access).
func (w *WikiFS) Access(done func(Access, error)) {
	ask(w, "access", nil, map[string]any{}, done)
}

// Improve has the server's AI model write a better version of a piece of markdown
// (wiki.improve). It can take minutes, and changes nothing.
func (w *WikiFS) Improve(text string, done func(better string, err error)) {
	ask(w, "improve", nil, map[string]any{"text": text}, func(a struct {
		Text string `json:"text"`
	}, err error) {
		done(a.Text, err)
	})
}

// Autolink answers a piece of the page p with links on the other pages it names
// (wiki.autolink), and how many there are. It changes nothing.
func (v *View) Autolink(p, text string, done func(linked string, links int, err error)) {
	req := map[string]any{"path": strings.TrimPrefix(cleanPath(p), "/"), "text": text, "draft": string(v.ref)}
	ask(v.w, "autolink", nil, req, func(a struct {
		Text  string `json:"text"`
		Links int    `json:"links"`
	}, err error) {
		done(a.Text, a.Links, err)
	})
}

// CreateDraft makes an empty draft (wiki.draft.create).
func (w *WikiFS) CreateDraft(name string, done func(Draft, error)) {
	ask(w, "draft.create", nil, map[string]any{"name": name}, func(d Draft, err error) {
		if err == nil && d.ID == "" {
			err = fmt.Errorf("wiki.draft.create: the answer names no draft")
		}
		if err == nil {
			w.mu.Lock()
			w.names[d.ID] = d.Name
			w.mu.Unlock()
		}
		done(d, err)
	})
}

// DraftDetails reads one draft's row with its comments and changes, as the
// plugin answers it (wiki.draft.details).
func (w *WikiFS) DraftDetails(ref files.Ref, done func(map[string]any, error)) {
	ask(w, "draft.details", nil, map[string]any{"draft": string(ref)}, done)
}

// DiscardDraft deletes a draft without publishing it: the caller's own, or with
// anyones, for publishers, any.
func (w *WikiFS) DiscardDraft(ref files.Ref, anyones bool, done func(error)) {
	op := "draft.discard"
	if anyones {
		op = "draft.discard_any"
	}
	ask(w, op, nil, map[string]any{"draft": string(ref)}, func(_ struct{}, err error) { done(err) })
}

// The statuses a publish ends in; only StatusPublished changed anything.
const (
	StatusPublished  = "published"
	StatusInvalid    = "invalid"     // NewErrors would be published
	StatusUnsigned   = "unsigned"    // Unsigned pages lack signatures
	StatusUnresolved = "unresolved"  // Suggestions are still pending
	StatusChangeLog  = "change_log"  // ChangeLogs say nothing about the change
	StatusMoved      = "moved"       // the draft changed after it was checked
	StatusTrunkMoved = "trunk_moved" // the published pages kept changing
	StatusConflict   = "conflict"    // Conflicts were changed on both sides
	StatusScheduled  = "scheduled"   // of ScheduleDraft: it will be published
)

// PublishResult is how a publish ended. Paths are FS paths.
type PublishResult struct {
	Status      string          `json:"status"`
	Commit      string          `json:"commit"`
	Message     string          `json:"message"`
	Unrecorded  bool            `json:"unrecorded"` // published, its signature record unfinished
	NewErrors   []Finding       `json:"new_errors"`
	Counts      Counts          `json:"counts"`
	Unsigned    []UnsignedPage  `json:"unsigned"`
	Suggestions []SuggestionsOn `json:"suggestions"`
	Conflicts   []ConflictFile  `json:"files"`
	ChangeLogs  []OwedLog       `json:"change_logs"`
	Schedule    *Schedule       `json:"schedule"` // of ScheduleDraft
}

// OwedLog is a guide whose Pages change while its own Page, which should say what
// changed in it, does not.
type OwedLog struct {
	Guide string   `json:"guide"`
	Title string   `json:"title"`
	Page  string   `json:"page"`
	Pages []string `json:"pages"`
}

// UnsignedPage is a page that lacks signatures: Missing must all sign, and one
// of AnyOf.
type UnsignedPage struct {
	Path    string   `json:"path"`
	Reason  string   `json:"reason"`
	Message string   `json:"message"`
	Missing []string `json:"missing"`
	AnyOf   []string `json:"any_of"`
}

// SuggestionsOn is a page with pending suggestions, or whose review cannot be
// read and may hold some.
type SuggestionsOn struct {
	Path       string `json:"path"`
	Count      int    `json:"count"`
	Published  int    `json:"published"` // of Count, published text a sync brought
	Unreadable bool   `json:"unreadable"`
}

// ConflictFile is a page changed both in the draft and since on trunk.
type ConflictFile struct {
	Path string `json:"path"`
}

// PublishDraft publishes a draft (wiki.draft.publish). A refusal is a result
// with another status, not an error, except from a plugin too old to say.
func (w *WikiFS) PublishDraft(ref files.Ref, done func(PublishResult, error)) {
	w.PublishDraftWith(ref, PublishOptions{}, done)
}

// Validate checks source as the text of page p at ref, and answers p's own
// findings (wiki.validate, scope change). Unlike the other calls it blocks, for
// an editor's checker that runs on a goroutine of its own.
func (v *View) Validate(ctx context.Context, p, source string) ([]Finding, error) {
	var out struct {
		Files []FileFindings `json:"files"`
	}
	rel := strings.TrimPrefix(cleanPath(p), "/")
	req := map[string]any{"draft": string(v.ref), "files": []map[string]string{{"path": rel, "source": source}}}
	if err := v.w.callWith(ctx, v.w.current(), "validate", nil, req, &out); err != nil {
		return nil, err
	}
	fsPaths(nil, out.Files)
	for _, f := range out.Files {
		if f.Path == cleanPath(p) {
			return f.Findings, nil
		}
	}
	return nil, nil
}

// MetaSchema answers the front-matter keys the wiki acts on, as the plugin
// sends them: {fields, groups_in_use} (wiki.meta_schema).
func (w *WikiFS) MetaSchema(done func(json.RawMessage, error)) {
	ask(w, "meta_schema", nil, map[string]any{}, done)
}

// NewPagePath answers the path a new page called title gets in folder, or with
// folderPage the page of a new folder called title (wiki.page_path). Nothing is
// written.
func (w *WikiFS) NewPagePath(ref files.Ref, folder, title string, folderPage bool, done func(string, error)) {
	w.newPath(ref, folder, title, map[string]any{"folder_page": folderPage}, done)
}

// newPath asks for the path of a new page; req says of which kind.
func (w *WikiFS) newPath(ref files.Ref, folder, title string, req map[string]any, done func(string, error)) {
	req["folder"], req["title"], req["draft"] = strings.Trim(cleanPath(folder), "/"), title, string(ref)
	ask(w, "page_path", nil, req, func(a struct {
		Path string `json:"path"`
	}, err error) {
		if err == nil && !isPagePath(a.Path) {
			err = fmt.Errorf("wiki.page_path: the answer %q is no page", a.Path)
		}
		if err != nil {
			done("", err)
			return
		}
		done(cleanPath(a.Path), nil)
	})
}

// InboundLink is a link into a page: Target as page From writes it, its
// Occurrence among From's links with that target, and its Line in the file.
type InboundLink struct {
	From       string `json:"from"`
	To         string `json:"to"`
	Target     string `json:"target"`
	Occurrence int    `json:"occurrence"`
	Line       int    `json:"line"`
	Text       string `json:"text"`
}

// Inbound lists the links into paths from every other page (wiki.inbound).
func (w *WikiFS) Inbound(ref files.Ref, paths []string, done func([]InboundLink, error)) {
	rel := make([]string, len(paths))
	for i, p := range paths {
		rel[i] = strings.TrimPrefix(cleanPath(p), "/")
	}
	ask(w, "inbound", nil, map[string]any{"draft": string(ref), "paths": rel}, func(a struct {
		Links []InboundLink `json:"links"`
	}, err error) {
		for i := range a.Links {
			a.Links[i].From, a.Links[i].To = cleanPath(a.Links[i].From), cleanPath(a.Links[i].To)
		}
		done(a.Links, err)
	})
}

// PagesUnder lists every page and data file beneath folder dir at ref, folder pages included. A
// tree that is one language's need not have them all, so then the whole one is read.
func (w *WikiFS) PagesUnder(ref files.Ref, dir string, done func([]string, error)) {
	dir = cleanPath(dir)
	under := func(t *wikiTree, err error) {
		if err != nil {
			done(nil, err)
			return
		}
		var out []string
		for _, pg := range t.pages {
			if strings.HasPrefix(pg.Path, dirPrefix(dir)) {
				out = append(out, pg.Path)
			}
		}
		for _, p := range t.data {
			if strings.HasPrefix(p, dirPrefix(dir)) {
				out = append(out, p)
			}
		}
		for d, l := range t.dirs {
			if l.shadowed != "" && (d == dir || strings.HasPrefix(d, dirPrefix(dir))) {
				out = append(out, l.shadowed)
			}
		}
		slices.Sort(out)
		done(out, nil)
	}
	w.loadTree(ref, func(t *wikiTree, err error) {
		if err != nil || t.whole() {
			under(t, err)
			return
		}
		c := w.current()
		go func() {
			all, err := w.fetchTree(c, ref, "", true)
			w.enqueue(func() {
				if !w.bound(c) {
					err = ErrServerSwitched
				}
				under(all, err)
			})
		}()
	})
}

// PageVersion reads one stored version of a page: the text an edit started
// from, for a merge.
func (v *View) PageVersion(p, version string, done func(string, error)) {
	req := map[string]any{"draft": string(v.ref), "version": version}
	if !IsGuidePath(p) { // the handler takes a page's path only, and a version needs none
		req["path"] = strings.TrimPrefix(cleanPath(p), "/")
	}
	ask(v.w, "page", nil, req, func(a pageAnswer, err error) { done(a.Source, err) })
}

// History reads a page's log, newest first (wiki.history).
func (w *WikiFS) History(ref files.Ref, p string, done func([]Revision, error)) {
	req := map[string]any{"path": strings.TrimPrefix(cleanPath(p), "/"), "draft": string(ref)}
	ask(w, "history", nil, req, func(a struct {
		History []Revision `json:"history"`
	}, err error) {
		done(a.History, err)
	})
}

// SignaturePage is one page of a draft that somebody has to sign. CanSign is
// about the caller. Path is an FS path.
type SignaturePage struct {
	Path        string `json:"path"`
	Change      string `json:"change"` // "D": the draft deletes it
	Fingerprint string `json:"fingerprint"`
	Problem     string `json:"problem"`
	CanSign     bool   `json:"can_sign"`
	Signed      []struct {
		Email string `json:"email"`
		Name  string `json:"name"`
	} `json:"signed"`
}

// ReasonNoName is the CannotSign.Reason of an account without a name, which a
// signature needs.
const ReasonNoName = "no_name"

// CannotSign is why somebody a page names cannot sign it. Message is the
// server's; a client tests Reason. Pages are FS paths.
type CannotSign struct {
	Reason  string   `json:"reason"`
	Message string   `json:"message"`
	Pages   []string `json:"pages"`
}

// SignatureState is a draft's wiki.signatures.state. Row is the whole answer,
// for the plugin's served view.
type SignatureState struct {
	Available bool   `json:"available"`
	Message   string `json:"message"`
	Requested bool   `json:"requested"`
	Satisfied bool   `json:"satisfied"`
	CanSign   bool   `json:"can_sign"`
	// CannotSign says why the caller cannot sign the Pages that wait for them. It
	// is nil when nothing about the caller stands in the way.
	CannotSign *CannotSign     `json:"cannot_sign"`
	LastTitle  string          `json:"last_title"`
	Pages      []SignaturePage `json:"pages"`
	Row        map[string]any  `json:"-"`
}

// Signatures reads who has signed a draft and who still has to.
func (w *WikiFS) Signatures(ref files.Ref, done func(SignatureState, error)) {
	ask(w, "signatures.state", nil, map[string]any{"draft": string(ref)}, func(raw json.RawMessage, err error) {
		var s SignatureState
		if err == nil {
			err = json.Unmarshal(raw, &s)
		}
		if err == nil {
			err = json.Unmarshal(raw, &s.Row)
		}
		for i := range s.Pages {
			s.Pages[i].Path = cleanPath(s.Pages[i].Path)
		}
		if s.CannotSign != nil {
			for i, p := range s.CannotSign.Pages {
				s.CannotSign.Pages[i] = cleanPath(p)
			}
		}
		done(s, err)
	})
}

// RequestSignatures opens a draft for signing and mails those it waits for.
// failed lists the addresses that could not be mailed.
func (w *WikiFS) RequestSignatures(ref files.Ref, done func(failed []string, err error)) {
	ask(w, "signatures.request", nil, map[string]any{"draft": string(ref)}, func(a struct {
		Emails []struct {
			Email  string `json:"email"`
			Status string `json:"status"`
		} `json:"emails"`
	}, err error) {
		var failed []string
		for _, e := range a.Emails {
			if e.Status == "failed" {
				failed = append(failed, e.Email)
			}
		}
		done(failed, err)
	})
}

// WithdrawSignature takes back the caller's own signature on one page.
func (w *WikiFS) WithdrawSignature(ref files.Ref, p string, done func(error)) {
	req := map[string]any{"draft": string(ref), "page": strings.TrimPrefix(cleanPath(p), "/")}
	ask(w, "sign.withdraw", nil, req, func(_ struct{}, err error) { done(err) })
}

// SignResult is how signing ended: Status "signed", or why nothing was recorded,
// with the pages at fault.
type SignResult struct {
	Status string `json:"status"`
	Pages  []struct {
		Path    string `json:"path"`
		Reason  string `json:"reason"`
		Message string `json:"message"`
	} `json:"pages"`
}

// Sign records the caller's signature on pages, each exactly as its fingerprint
// says it is now (wiki.sign).
//
// **Requires:** the signed-in person has just seen the pages and pressed Sign,
// and proof is the signing proof of the fresh sign-in they completed for it.
// **invariant:** the proof goes with this one call and is kept nowhere.
func (w *WikiFS) Sign(ref files.Ref, title string, pages []SignaturePage, proof string, done func(SignResult, error)) {
	list := make([]map[string]string, len(pages))
	for i, p := range pages {
		list[i] = map[string]string{"path": strings.TrimPrefix(p.Path, "/"), "fingerprint": p.Fingerprint}
	}
	req := map[string]any{"draft": string(ref), "title": title, "pages": list}
	ask(w, "sign", map[string]string{SigningHeader: proof}, req, func(r SignResult, err error) {
		for i := range r.Pages {
			r.Pages[i].Path = cleanPath(r.Pages[i].Path)
		}
		done(r, err)
	})
}

// StoreImage puts an uploaded file (a confirmed Files id) into the draft as an
// image of page p, and answers the reference the page must use, which differs
// from image when that name was taken (wiki.image.save). It is for a plugin that
// AddImage says has no links.
func (v *View) StoreImage(p, image, fileID string, done func(ref string, err error)) {
	if v.ref == "" {
		v.w.enqueue(func() { done("", ErrNoDraft) })
		return
	}
	req := map[string]any{"slug": Slug(cleanPath(p)), "ref": image, "file_id": fileID, "draft": string(v.ref)}
	ask(v.w, "image.save", nil, req, func(a struct {
		Ref string `json:"ref"`
	}, err error) {
		if err == nil && a.Ref == "" {
			err = fmt.Errorf("wiki.image.save: the answer names no image")
		}
		done(a.Ref, err)
	})
}

// ServedView is one of the plugin's own screens, as glimmer source.
type ServedView struct {
	Kind   string `json:"kind"`
	Source string `json:"source"`
}

// ServedViews reads the plugin's screens (wiki.views.describe).
func (w *WikiFS) ServedViews(done func([]ServedView, error)) {
	ask(w, "views.describe", nil, map[string]any{}, func(a struct {
		Views []ServedView `json:"views"`
	}, err error) {
		done(a.Views, err)
	})
}

// maxPDFBytes bounds one PDF read into memory.
const maxPDFBytes = 256 << 20

// PDF makes the PDF of a page as it is saved, and reads it (wiki.pdf). The plugin
// keeps it in the files of one of the caller's groups and answers a short link to
// it, so the caller needs no grant on Files or Groups.
//
// **On a plugin from before that:** an error, since it wants to be told the group.
func (v *View) PDF(p string, done func(name string, data []byte, err error)) {
	v.pdf(map[string]any{"path": strings.TrimPrefix(cleanPath(p), "/"), "draft": string(v.ref)}, done)
}

func (w *WikiFS) readPDF(ctx context.Context, c conn, target map[string]any) (string, []byte, error) {
	for again := true; ; again = false {
		var a struct {
			Name string `json:"name"`
			URL  string `json:"url"`
		}
		if err := w.callWith(ctx, c, "pdf", nil, target, &a); err != nil {
			return "", nil, err
		}
		if a.URL == "" {
			return "", nil, errors.New("wiki.pdf: the server answered no link to it")
		}
		data, err := w.readLink(ctx, a.URL, maxPDFBytes)
		if err == nil || !again || errors.Is(err, ErrTooLarge) || ctx.Err() != nil {
			return a.Name, data, err
		}
	}
}
