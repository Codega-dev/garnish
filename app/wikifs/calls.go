package wikifs

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"example.com/garnish/app/server/gql"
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
}

// Access asks what the caller may do (wiki.access).
func (w *WikiFS) Access(done func(Access, error)) {
	ask(w, "access", nil, map[string]any{}, done)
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
	StatusMoved      = "moved"       // the draft changed after it was checked
	StatusTrunkMoved = "trunk_moved" // the published pages kept changing
	StatusConflict   = "conflict"    // Conflicts were changed on both sides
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
	Unreadable bool   `json:"unreadable"`
}

// ConflictFile is a page changed both in the draft and since on trunk.
type ConflictFile struct {
	Path string `json:"path"`
}

// PublishDraft publishes a draft (wiki.draft.publish). A refusal is a result
// with another status, not an error, except from a plugin too old to say.
func (w *WikiFS) PublishDraft(ref files.Ref, done func(PublishResult, error)) {
	req := map[string]any{"draft": string(ref), "statuses": true}
	ask(w, "draft.publish", nil, req, func(r PublishResult, err error) {
		if err == nil && r.Status == "" {
			r.Status = StatusPublished
		}
		fsPaths(r.NewErrors, nil)
		for i := range r.Unsigned {
			r.Unsigned[i].Path = cleanPath(r.Unsigned[i].Path)
		}
		for i := range r.Suggestions {
			r.Suggestions[i].Path = cleanPath(r.Suggestions[i].Path)
		}
		for i := range r.Conflicts {
			r.Conflicts[i].Path = cleanPath(r.Conflicts[i].Path)
		}
		done(r, err)
	})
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
	req := map[string]any{"folder": strings.Trim(cleanPath(folder), "/"), "title": title, "folder_page": folderPage, "draft": string(ref)}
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

// PagesUnder lists every page beneath folder dir at ref, folder pages included,
// from the current tree.
func (w *WikiFS) PagesUnder(ref files.Ref, dir string, done func([]string, error)) {
	dir = cleanPath(dir)
	w.loadTree(ref, func(t *wikiTree, err error) {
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
		for d, l := range t.dirs {
			if l.shadowed != "" && (d == dir || strings.HasPrefix(d, dirPrefix(dir))) {
				out = append(out, l.shadowed)
			}
		}
		slices.Sort(out)
		done(out, nil)
	})
}

// PageVersion reads one stored version of a page: the text an edit started
// from, for a merge.
func (v *View) PageVersion(p, version string, done func(string, error)) {
	req := map[string]any{"path": strings.TrimPrefix(cleanPath(p), "/"), "draft": string(v.ref), "version": version}
	ask(v.w, "page", nil, req, func(a pageAnswer, err error) { done(a.Source, err) })
}

// Revision is one entry of a page's history.
type Revision struct {
	Sha     string `json:"sha"`
	Date    string `json:"date"`
	Message string `json:"message"`
	Diff    string `json:"diff"`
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

// SignatureState is a draft's wiki.signatures.state. Row is the whole answer,
// for the plugin's served view.
type SignatureState struct {
	Available bool            `json:"available"`
	Message   string          `json:"message"`
	Requested bool            `json:"requested"`
	Satisfied bool            `json:"satisfied"`
	CanSign   bool            `json:"can_sign"`
	LastTitle string          `json:"last_title"`
	Pages     []SignaturePage `json:"pages"`
	Row       map[string]any  `json:"-"`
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
// from image when that name was taken (wiki.image.save).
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

// PDF makes the PDF of a page as it is saved, and reads it (wiki.pdf). The
// plugin stores it in the files of one of the caller's groups.
func (v *View) PDF(p string, done func(name string, data []byte, err error)) {
	w, c := v.w, v.w.current()
	go func() {
		name, data, err := w.readPDF(context.Background(), c, v.ref, strings.TrimPrefix(cleanPath(p), "/"))
		w.enqueue(func() {
			if err == nil && !w.bound(c) {
				err = ErrServerSwitched
			}
			done(name, data, err)
		})
	}()
}

func (w *WikiFS) readPDF(ctx context.Context, c conn, ref files.Ref, rel string) (string, []byte, error) {
	raw, err := gql.New(c.base+"/query", c.token).Execute(ctx, `query { groups(limit: 1) { id } }`, nil)
	if err != nil {
		return "", nil, fmt.Errorf("wiki.pdf: %w", err)
	}
	var g struct {
		Groups []struct {
			ID string `json:"id"`
		} `json:"groups"`
	}
	if err := json.Unmarshal(raw, &g); err != nil || len(g.Groups) == 0 {
		return "", nil, fmt.Errorf("wiki.pdf: you are in no group that could hold the file")
	}
	var a struct {
		FileID string `json:"file_id"`
		Name   string `json:"name"`
	}
	if err := w.callWith(ctx, c, "pdf", nil, map[string]any{"path": rel, "draft": string(ref), "group_id": g.Groups[0].ID}, &a); err != nil {
		return "", nil, err
	}
	data, err := w.readStored(ctx, c, a.FileID, maxPDFBytes)
	return a.Name, data, err
}

// readStored reads a file of the Files store as the caller.
func (w *WikiFS) readStored(ctx context.Context, c conn, id string, limit int64) ([]byte, error) {
	raw, err := gql.New(c.base+"/query", c.token).Execute(ctx, `query($id: ID!) { filesDownloadURL(id: $id) }`, map[string]any{"id": id})
	if err != nil {
		return nil, fmt.Errorf("wiki file: %w", err)
	}
	var link struct {
		URL string `json:"filesDownloadURL"`
	}
	if err := json.Unmarshal(raw, &link); err != nil {
		return nil, fmt.Errorf("wiki file: %w", err)
	}
	hr, err := http.NewRequestWithContext(ctx, http.MethodGet, link.URL, nil)
	if err != nil {
		return nil, fmt.Errorf("wiki file: %w", err)
	}
	resp, err := w.http.Do(hr)
	if err != nil {
		return nil, fmt.Errorf("wiki file: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("wiki file: %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err == nil && int64(len(b)) > limit {
		err = fmt.Errorf("wiki file: larger than %d bytes", limit)
	}
	return b, err
}
