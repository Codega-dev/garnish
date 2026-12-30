package wikifake

import (
	"cmp"
	"crypto/sha1" //nolint:gosec // git blob ids
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"example.com/garnish/internal/wstest"
)

// Token is the bearer the fake accepts.
const Token = "tok"

// Draft is one draft's row beside its pages.
type Draft struct {
	Name, Creator string
	CreatorName   string // of their account, "" when it has none
	Errors        int
	Signatures    map[string]any // the row's signatures, nil when none are needed
	Review        map[string]any // the row's review
	Comments      string
	Assignee      string
	Thread        []map[string]any // the comments as the plugin answers them one by one
	Schedule      map[string]any   // the row's schedule, nil without one
}

// Request is one call the fake received.
type Request struct {
	Op     string // handler without "wiki.", or "query"
	Body   map[string]any
	Header http.Header
}

// Server is the fake. Set fields before use, or inside With.
type Server struct {
	URL  string // the origin
	Subs wstest.Server

	mu       sync.Mutex
	srv      *httptest.Server
	Pages    map[string]map[string]string // draft ("" published) → path → source
	Drafts   map[string]*Draft
	Access   map[string]any // wiki.access's answer
	Schema   string         // wiki.meta_schema's answer
	History  []map[string]any
	Archived []map[string]any // the PDFs wiki.history names beside them
	Signs    map[string]any   // wiki.signatures.state's answer
	Views    []map[string]string
	Images   map[string][]byte // by repo path, every draft alike
	Sites    map[string][]byte // the pictures of other sites, by address
	// ReadOnly answers as the plugin does over its server backend, which only
	// reads: what needs more is refused, and Images are files of the Files store.
	ReadOnly bool
	// OldImages answers images as the plugin did before it had links: by Files ids,
	// for people with a grant on Files, and only for published pages.
	OldImages bool
	// DeadLinks is how many of the next uses of a link are refused, as after its time.
	DeadLinks int
	PDFBytes  []byte // wiki.pdf's file, behind a link; nil: the handler is not served
	Quiet     bool   // publish no events
	// Reviews are the stored reviews: draft → page → JSON. Now is the clock their
	// times come from; it moves on by a second with each change.
	Reviews map[string]map[string]string
	Now     int64
	// Users names the person behind each token; Token is "u1".
	Users map[string]string
	// Names are the accounts' names by user id, "" for an account without one. The
	// answers with a review name the people in it, as the plugin does; nobody may
	// read Users beyond asking who they are, as with the wiki's own roles.
	Names map[string]string
	// People are the accounts wiki.people answers, by name.
	People []map[string]string
	// NoNames answers reviews as the plugin did before it named people.
	NoNames bool
	// ReviewDown, when set, is why reviews cannot be written: the review handlers
	// fail, and a save answers it as review_error.
	ReviewDown string
	// Languages are the language folders (WIKI_LANGUAGE_FOLDERS), the default first;
	// none for a wiki with one language.
	Languages []string
	// Guides are guide files by path, for the published pages and every draft: the first
	// call puts them in Pages. None for a wiki whose menu is its folders.
	Guides map[string]string
	// ChangeLogs are the guides that a publish asks about, by wiki.draft.publish's keys.
	ChangeLogs []map[string]any
	// Outline is wiki.pdf.outline's answer; nil: it is read from the headings or the guide.
	Outline map[string]any
	// Older are the translations that have not changed since their source did.
	Older []string
	// Search is what the plugin has for searching beyond the pages (search.go).
	Search Search
	// Model: the server can translate. Each question about its jobs has them make one
	// translation more, unless StuckJobs. Unlucky are translations that fail, by path, with why.
	Model     bool
	StuckJobs bool
	Unlucky   map[string]string
	// NoLinks answers wiki.page as the plugin did before it followed links.
	NoLinks bool
	// Check are fields of wiki.draft.publish_check's answer beside those the fake
	// works out itself.
	Check map[string]any
	// Models is chat.models' answer, nil for a server without the chat plugin. Improve
	// is what its model makes of a text, and Heard what it hears in a recording.
	Models  map[string]any
	Improve func(text string) string
	Heard   func(wav []byte) string
	// Moved are the redirects out of these pages: an address without its outer slashes,
	// and the application's address it leads to.
	Moved map[string]string
	// NoData answers as the plugin did before it had data files: Pages may hold some, and
	// nothing names them.
	NoData bool
	// Answer may replace an answer; ok false means the usual one.
	Answer func(op string, req map[string]any) (status int, body any, ok bool)
	// Hold runs before an answer is sent, outside the lock.
	Hold func(op string, req map[string]any)

	repo    string // see AddRepo
	group   string
	title   string
	first   *Server
	beside  []*Server
	log     []Request
	blobs   map[string]string // version → source
	uploads map[string][]byte
	tickets map[string]ticket // uploads by link, by their secret
	next    int
	jobs    []*job
}

// New starts a fake with the given published pages, one draft "d1" named "My
// draft" holding the same pages, and a person who may do everything.
func New(pages map[string]string) *Server {
	s := &Server{
		Pages:   map[string]map[string]string{"": pages, "d1": maps.Clone(pages)},
		Drafts:  map[string]*Draft{"d1": {Name: "My draft", Creator: "ada@example.com"}},
		Access:  map[string]any{"read": true, "edit": true, "publish": true},
		Schema:  DefaultSchema,
		Images:  map[string][]byte{},
		blobs:   map[string]string{},
		uploads: map[string][]byte{},
		tickets: map[string]ticket{},
		Reviews: map[string]map[string]string{},
		Now:     1_798_000_000,
		Users:   map[string]string{Token: "u1"},
	}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	s.URL = s.srv.URL
	return s
}

// Endpoint is the GraphQL URL a client is given.
func (s *Server) Endpoint() string { return s.URL + "/query" }

// Close stops the fake.
func (s *Server) Close() {
	s.Subs.Drop(true)
	s.srv.CloseClientConnections()
	s.srv.Close()
}

// With runs fn under the fake's lock.
func (s *Server) With(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn()
}

// Put changes a page as somebody else would, and announces it.
func (s *Server) Put(draft, p, source string) {
	s.With(func() { s.Pages[draft][p] = source })
	s.announce(draft, p)
}

// Page is the source of a page.
func (s *Server) Page(draft, p string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	src, ok := s.Pages[draft][p]
	return src, ok
}

// Requests are the bodies sent to a handler.
func (s *Server) Requests(op string) []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Request
	for _, r := range s.log {
		if r.Op == op {
			out = append(out, r)
		}
	}
	return out
}

func (s *Server) announce(draft string, paths ...string) {
	s.mu.Lock()
	quiet := s.Quiet
	s.mu.Unlock()
	if quiet {
		return
	}
	if s.group != "" {
		s.announceInGroup(draft, paths)
	} else {
		s.Subs.Event("wiki.changed", map[string]any{"draft": draft, "paths": paths})
	}
}

// Version is the id the plugin gives a page's bytes: git's blob id.
func Version(source string) string {
	return fmt.Sprintf("%x", sha1.Sum(fmt.Appendf(nil, "blob %d\x00%s", len(source), source))) //nolint:gosec // git blob id
}

type refusal struct{ code, message string }

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/subscriptions":
		s.Subs.ServeHTTP(w, r)
		return
	case strings.HasPrefix(r.URL.Path, linkPath):
		s.useLink(w, r)
		return
	case strings.HasPrefix(r.URL.Path, "/blob/"):
		s.mu.Lock()
		id := strings.TrimPrefix(r.URL.Path, "/blob/")
		b := s.uploads[id]
		if b == nil {
			b = s.Images[id]
		}
		s.mu.Unlock()
		_, _ = w.Write(b)
		return
	case strings.HasPrefix(r.URL.Path, "/upload/"):
		b, _ := io.ReadAll(r.Body)
		s.With(func() { s.uploads[strings.TrimPrefix(r.URL.Path, "/upload/")] = b })
		return
	}
	raw, _ := io.ReadAll(r.Body)
	if r.URL.Path == "/plugin/chat.models" || r.URL.Path == "/plugin/transcribe" {
		s.chat(w, r.URL.Path, raw)
		return
	}
	req := map[string]any{}
	_ = json.Unmarshal(raw, &req)
	op, plugin := strings.CutPrefix(r.URL.Path, "/plugin/wiki.")
	if !plugin {
		op = "query"
	}
	s.mu.Lock()
	caller := s.Users[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
	// omni looks at the grants before it asks the plugin, and an old role has none
	// for a new handler.
	old := s.OldImages && (op == "image.upload" || op == "image.import")
	s.mu.Unlock()
	if caller == "" {
		http.Error(w, "auth: unknown token", http.StatusUnauthorized)
		return
	}
	if old {
		http.Error(w, "not authorized to invoke "+op, http.StatusForbidden)
		return
	}
	s.mu.Lock()
	s.log = append(s.log, Request{op, req, r.Header.Clone()})
	status, body, ok := 0, any(nil), false
	if s.Answer != nil {
		status, body, ok = s.Answer(op, req)
	}
	var after func()
	if !ok {
		status = http.StatusOK
		if plugin {
			body, after = s.inRepo(op, req, caller)
		} else {
			q := str(req, "query")
			if what := s.notGranted(q); what != "" {
				body = map[string]any{"data": nil, "errors": []any{map[string]any{"message": "not authorized to " + what}}}
			} else {
				body = map[string]any{"data": s.query(q, req, caller)}
			}
		}
		if ref, no := body.(refusal); no {
			status, body = http.StatusBadGateway, map[string]string{"code": ref.code, "message": ref.message}
		}
		if body == nil {
			status, body = http.StatusServiceUnavailable, map[string]string{"code": "", "message": "plugin router: no handler registered"}
		}
	}
	out, _ := json.Marshal(body)
	hold := s.Hold
	s.mu.Unlock()
	if after != nil {
		after() // the plugin announces a change before it answers
	}
	if hold != nil {
		hold(op, req)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(out)
}

func str(m map[string]any, k string) string { v, _ := m[k].(string); return v }

func list(m map[string]any, k string) []map[string]any {
	var out []map[string]any
	l, _ := m[k].([]any)
	for _, e := range l {
		if v, ok := e.(map[string]any); ok {
			out = append(out, v)
		}
	}
	return out
}

func strs(m map[string]any, k string) []string {
	var out []string
	l, _ := m[k].([]any)
	for _, e := range l {
		if v, ok := e.(string); ok {
			out = append(out, v)
		}
	}
	return out
}

// notGranted is what a wiki role may not do of a GraphQL document, "" when it may
// all of it. The roles have no grant outside the wiki.
func (s *Server) notGranted(q string) string {
	files := s.OldImages || s.ReadOnly
	switch {
	case strings.Contains(q, "users("):
		return "read Users"
	case strings.Contains(q, "viewer"), files:
	case strings.Contains(q, "groups"):
		return "read Groups"
	default:
		return "read Files"
	}
	return ""
}

// query answers the Files store's GraphQL.
func (s *Server) query(q string, req map[string]any, caller string) map[string]any {
	vars, _ := req["variables"].(map[string]any)
	switch {
	case strings.Contains(q, "filesDownloadURL"):
		return map[string]any{"filesDownloadURL": s.URL + "/blob/" + str(vars, "id")}
	case strings.Contains(q, "requestUploadFiles"):
		s.next++
		id := "up" + strconv.Itoa(s.next)
		return map[string]any{"requestUploadFiles": map[string]any{"id": id, "presignedUrl": s.URL + "/upload/" + id,
			"presignedURL": s.URL + "/upload/" + id, "method": "PUT"}}
	case strings.Contains(q, "confirmUploadFiles"):
		return map[string]any{"confirmUploadFiles": map[string]any{"id": str(vars, "id")}}
	case strings.Contains(q, "createFolders"):
		s.next++
		return map[string]any{"createFolders": map[string]any{"id": "folder" + strconv.Itoa(s.next)}}
	case strings.Contains(q, "groups"):
		return map[string]any{"groups": []any{map[string]any{"id": "g1"}}}
	case strings.Contains(q, "viewer"):
		return map[string]any{"viewer": map[string]any{"id": caller, "name": s.Names[caller]}}
	}
	files, folders := []any{}, []any{}
	if s.ReadOnly {
		seen := map[string]bool{"": true}
		for name := range s.Images {
			at := ""
			segs := strings.Split(name, "/")
			for _, seg := range segs[:len(segs)-1] {
				up := at
				if at = path.Join(at, seg); !seen[at] {
					seen[at] = true
					folders = append(folders, map[string]any{"id": at, "parentId": up, "name": seg})
				}
			}
			files = append(files, map[string]any{"id": name, "folderId": at, "filename": path.Base(name), "confirmedAt": "2026-12-01T00:00:00Z"})
		}
	}
	return map[string]any{"files": files, "folders": folders}
}

func (s *Server) handle(op string, req map[string]any, caller string) (any, func()) {
	s.placeGuides()
	draft := str(req, "draft")
	branch, known := s.Pages[draft]
	if !known {
		return refusal{"", "wiki: unknown draft " + draft}, nil
	}
	p := str(req, "path")
	if p == "" && str(req, "slug") != "" {
		p = fileOf(str(req, "slug"))
	}
	if s.ReadOnly {
		switch op {
		case "tree", "page", "languages", "meta_schema", "page_path", "inbound", "views.describe", "pdf", "search.options", "search.query", "search.answer", "search.feedback":
		case "access":
			return map[string]any{"read": true, "edit": false, "publish": false}, nil
		default:
			return refusal{"HANDLER_ERROR", `wiki: this needs the git backend: the store has no "drafts" capability`}, nil
		}
	}
	if answer := s.search(op, req, caller); answer != nil {
		return answer, nil
	}
	if strings.HasPrefix(op, "translat") {
		return s.translating(op, draft, branch, req, caller)
	}
	switch op {
	case "tree":
		files, _ := req["files"].(bool)
		out := s.tree(branch, str(req, "lang"), files)
		if data, _ := req["data"].(bool); data && !s.NoData {
			out["data"] = dataFiles(branch)
		}
		return out, nil
	case "languages":
		if _, ok := branch[p]; !ok {
			return refusal{"NOT_FOUND", "wiki: page not found: " + p}, nil
		}
		return s.languages(branch, p), nil
	case "page":
		if href := str(req, "link"); href != "" && !s.NoLinks {
			if to := s.Moved[strings.Trim(href, "/")]; to != "" {
				return map[string]any{"moved": to}, nil
			}
			if p = s.target(branch, str(req, "from"), href); p == "" {
				return refusal{"NOT_FOUND", "wiki: no page at " + href}, nil
			}
		}
		src, ok := branch[p]
		ok = ok && !(isData(p) && s.NoData)
		if v := str(req, "version"); v != "" {
			src, ok = s.blob(v)
		}
		if !ok {
			return refusal{"NOT_FOUND", "wiki: page not found: " + p}, nil
		}
		s.blobs[Version(src)] = src
		title, hidden := front(src)
		if isData(p) {
			title, hidden = path.Base(p), false
		}
		return map[string]any{"title": title, "path": p, "source": src, "version": Version(src), "head": "head-" + draft, "hidden": hidden}, nil
	case "access":
		return s.Access, nil
	case "improve":
		if s.Improve != nil {
			return map[string]any{"text": s.Improve(str(req, "text"))}, nil
		}
	case "autolink":
		return s.autolink(req), nil
	case "meta_schema":
		return json.RawMessage(s.Schema), nil
	case "drafts.list":
		rows := []any{}
		for _, id := range slices.Sorted(maps.Keys(s.Drafts)) {
			rows = append(rows, s.row(id))
		}
		return map[string]any{"drafts": rows}, nil
	case "draft.details":
		row := s.row(draft)
		row["comments_text"] = s.Drafts[draft].Comments
		s.details(row, draft)
		return row, nil
	case "draft.rename", "draft.assign", "draft.comment", "draft.comments", "people":
		return s.draftCall(op, draft, req, caller)
	case "draft.create":
		id := slug(str(req, "name"))
		s.Pages[id] = maps.Clone(s.Pages[""])
		delete(s.Reviews, id)
		s.Drafts[id] = &Draft{Name: str(req, "name"), Creator: "me@example.com"}
		return map[string]any{"id": id, "name": str(req, "name")}, func() { s.announce(id) }
	case "draft.discard", "draft.discard_any":
		delete(s.Pages, draft)
		delete(s.Drafts, draft)
		return map[string]any{"ok": true}, func() { s.announce(draft) }
	case "review.read", "review.comment", "review.write":
		if s.ReviewDown != "" {
			return refusal{"", s.ReviewDown}, nil
		}
		return s.review(strings.TrimPrefix(op, "review."), draft, p, req, caller)
	case "guides":
		return s.guides(branch, req), nil
	case "guide":
		return s.guide(branch, p, draft, req), nil
	case "pdf.outline":
		return s.outline(branch, req), nil
	case "draft.publish":
		if list, _, _ := s.pending(draft); len(list) > 0 {
			return map[string]any{"status": "unresolved", "draft": draft, "suggestions": list}, nil
		}
		if skip, _ := req["skip_change_logs"].(bool); len(s.ChangeLogs) > 0 && !skip {
			return map[string]any{"status": "change_log", "draft": draft, "change_logs": s.ChangeLogs}, nil
		}
		delete(s.Reviews, draft)
		s.Pages[""] = branch
		delete(s.Pages, draft)
		delete(s.Drafts, draft)
		return map[string]any{"ok": true, "status": "published", "draft": draft, "commit": "c9"}, func() { s.announce(""); s.announce(draft) }
	case "draft.publish_check", "draft.schedule", "draft.unschedule", "draft.sync", "draft.revert":
		return s.publishing(strings.TrimPrefix(op, "draft."), draft, req)
	case "validate":
		return s.validate(branch, req), nil
	case "problems":
		return s.problems(branch), nil
	case "save_many":
		return s.save(draft, branch, req, caller)
	case "page_path":
		return s.pagePath(branch, req), nil
	case "inbound":
		return map[string]any{"links": s.inbound(branch, strs(req, "paths"))}, nil
	case "history":
		if _, ok := branch[p]; !ok {
			return refusal{"NOT_FOUND", "wiki: page not found: " + p}, nil
		}
		return map[string]any{"history": s.History, "archived": s.Archived}, nil
	case "history.restore":
		return s.restore(draft, p, str(req, "version"))
	case "signatures.state":
		return s.Signs, nil
	case "signatures.request":
		return map[string]any{"draft": draft, "requested": true, "emails": []any{}}, nil
	case "sign.withdraw":
		return map[string]any{"status": "withdrawn"}, nil
	case "sign":
		return map[string]any{"status": "signed", "pages": req["pages"]}, nil
	case "views.describe":
		return map[string]any{"views": s.Views}, nil
	case "data.read":
		if !s.NoData {
			return s.readData(draft, branch, req), nil
		}
	case "image.read":
		file := imagePath(str(req, "slug"), str(req, "ref"))
		if s.Images[file] == nil {
			return map[string]any{"path": file, "missing": true}, nil
		}
		out := map[string]any{"path": file, "file_id": file}
		if !s.OldImages {
			out["url"], out["expires_at"] = s.link("get", file), s.linkEnd()
		}
		return out, nil
	case "image.upload":
		return s.uploadLink(req, caller), nil
	case "image.save":
		return s.saveImage(draft, req, caller)
	case "image.import":
		return s.importImage(draft, req, caller)
	case "pdf":
		if guide := str(req, "guide"); guide != "" && branch[guide] == "" {
			return refusal{"NOT_FOUND", "wiki: page not found: " + guide}, nil
		}
		if name := str(req, "archived"); name != "" && s.PDFBytes != nil {
			return map[string]any{"file_id": pdfID, "url": s.link("get", pdfID), "expires_at": s.linkEnd(), "name": name}, nil
		}
		if s.PDFBytes != nil {
			return map[string]any{"file_id": pdfID, "url": s.link("get", pdfID), "expires_at": s.linkEnd(), "name": "Page.pdf"}, nil
		}
	}
	return nil, nil
}

// Keep stores a text some page once had, for wiki.page and wiki.history.restore, and
// returns its version. Call it inside With, or before the first request.
func (s *Server) Keep(src string) string {
	s.blobs[Version(src)] = src
	return Version(src)
}

// restore puts a version of a page into a draft, or into a new one, with the errors it has.
func (s *Server) restore(draft, p, version string) (any, func()) {
	src, ok := s.blob(version)
	if !ok {
		return refusal{"NOT_FOUND", "wiki: no version " + version}, nil
	}
	if s.Pages[draft][p] == src {
		return map[string]any{"status": "unchanged", "draft": draft}, nil
	}
	created := draft == ""
	if created {
		draft = "restored"
		s.Pages[draft] = maps.Clone(s.Pages[""])
		s.Drafts[draft] = &Draft{Name: "Restore the page", Creator: "me@example.com"}
	}
	s.Pages[draft][p] = src
	n := len(s.findings(s.Pages[draft], p))
	return map[string]any{"status": "saved", "draft": draft, "created": created, "versions": map[string]string{p: version},
		"counts": map[string]int{"errors": n, "new_errors": n}}, func() { s.announce(draft) }
}

func (s *Server) blob(version string) (string, bool) {
	for _, b := range s.Pages {
		for _, src := range b {
			s.blobs[Version(src)] = src
		}
	}
	src, ok := s.blobs[version]
	return src, ok
}

func (s *Server) row(id string) map[string]any {
	d := s.Drafts[id]
	pages := []string{}
	for p, src := range s.Pages[id] {
		if s.Pages[""][p] != src {
			pages = append(pages, p)
		}
	}
	slices.Sort(pages)
	row := map[string]any{"id": id, "name": d.Name, "creator": d.Creator, "creator_name": cmp.Or(d.CreatorName, d.Creator), "assignee": d.Assignee, "assignee_name": s.called(d.Assignee), "created": "2026-12-20T09:30:00Z",
		"updated": "2026-12-21T14:05:00Z", "head": "h", "pages": pages, "errors": d.Errors, "pushed": true, "signatures": nil, "review": nil}
	if d.Signatures != nil {
		row["signatures"] = d.Signatures
	}
	if d.Schedule != nil {
		row["schedule"] = d.Schedule
	}
	if _, comments, suggestions := s.pending(id); d.Review != nil {
		row["review"] = d.Review
	} else if comments+suggestions > 0 {
		row["review"] = map[string]any{"comments_open": comments, "suggestions": suggestions}
	}
	return row
}

func imagePath(slug, ref string) string {
	if strings.HasPrefix(ref, "/") {
		return "static" + ref
	}
	return path.Join(path.Dir(slug), ref)
}

func (s *Server) pagePath(branch map[string]string, req map[string]any) map[string]any {
	base := path.Join(str(req, "folder"), slug(str(req, "title")))
	taken := func(at string) bool {
		_, page := branch[at+".md"]
		if _, deck := branch[at+".ss"]; page || deck {
			return true
		}
		for p := range branch {
			if strings.HasPrefix(p, at+"/") {
				return true
			}
		}
		return false
	}
	at := base
	for n := 2; taken(at); n++ {
		at = base + "-" + strconv.Itoa(n)
	}
	if on, _ := req["folder_page"].(bool); on {
		at += "/_index"
	}
	if on, _ := req["deck"].(bool); on {
		at += ".ss"
	}
	return map[string]any{"path": fileOf(at), "slug": at}
}

var notSlug = regexp.MustCompile(`[^\pL\pN-]+`)

func slug(title string) string {
	s := strings.Join(strings.Fields(strings.ToLower(title)), "-")
	if s = notSlug.ReplaceAllString(s, ""); s == "" {
		return "untitled"
	}
	return s
}

// front reads a page's title and hidden keys.
func front(src string) (title string, hidden bool) {
	for line := range strings.Lines(src) {
		line = strings.TrimSpace(line)
		if t, ok := strings.CutPrefix(line, "title:"); ok && title == "" {
			title = strings.Trim(strings.TrimSpace(t), `"`)
		}
		hidden = hidden || line == "hidden: true"
	}
	return title, hidden
}

func folderPage(branch map[string]string, dir string) string {
	for _, name := range []string{"_index.md", "index.md", "_index.ss"} {
		if _, ok := branch[dir+name]; ok {
			return dir + name
		}
	}
	return ""
}

func nodes(branch map[string]string, dir string) []map[string]any {
	out := []map[string]any{}
	dirs := map[string]bool{}
	for p, src := range branch {
		rest, ok := strings.CutPrefix(p, dir)
		if !ok || isGuide(p) {
			continue
		}
		if isData(p) {
			continue
		}
		if name, _, nested := strings.Cut(rest, "/"); nested {
			dirs[name] = true
			continue
		}
		if base := strings.TrimSuffix(slugOf(rest), ".ss"); base != "_index" && base != "index" {
			title, hidden := front(src)
			out = append(out, map[string]any{"slug": slugOf(p), "title": title, "hidden": hidden})
		}
	}
	for name := range dirs {
		n := map[string]any{"slug": "", "title": name, "folder": dir + name, "collapsed": true, "children": nodes(branch, dir+name+"/")}
		if page := folderPage(branch, dir+name+"/"); page != "" {
			title, hidden := front(branch[page])
			n["slug"], n["title"], n["hidden"], n["page"] = slugOf(page), title, hidden, page
		}
		out = append(out, n)
	}
	slices.SortFunc(out, byTitle)
	return out
}

func byTitle(a, b map[string]any) int {
	return strings.Compare(a["title"].(string), b["title"].(string))
}

// link is one [text](target) of a page.
type link struct {
	text, target     string
	line, occurrence int
}

var linkRe = regexp.MustCompile(`(!?)\[([^\]]*)\]\(([^)\s]+)\)`)

func links(src string) []link {
	var out []link
	seen := map[string]int{}
	for i, line := range strings.Split(src, "\n") {
		for _, m := range linkRe.FindAllStringSubmatch(line, -1) {
			if m[1] != "" || strings.Contains(m[3], ":") {
				continue
			}
			out = append(out, link{m[2], m[3], i + 1, seen[m[3]]})
			seen[m[3]]++
		}
	}
	return out
}

func (s *Server) inbound(branch map[string]string, paths []string) []map[string]any {
	out := []map[string]any{}
	for _, from := range slices.Sorted(maps.Keys(branch)) {
		if slices.Contains(paths, from) {
			continue
		}
		for _, l := range links(branch[from]) {
			if to := s.target(branch, from, l.target); slices.Contains(paths, to) {
				out = append(out, map[string]any{"from": from, "to": to, "target": l.target, "occurrence": l.occurrence, "line": l.line, "text": l.text})
			}
		}
	}
	return out
}

// findings checks one page as it would be in branch.
func (s *Server) findings(branch map[string]string, p string) []map[string]any {
	if isGuide(p) {
		return s.guideFindings(branch, p)
	}
	src := branch[p]
	out := []map[string]any{}
	if isData(p) {
		return append(out, jsonFindings(p, src)...)
	}
	if isDeck(p) {
		out = append(out, notADeck(src)...)
	} else if t, _ := front(src); t == "" {
		out = append(out, map[string]any{"severity": "error", "message": "The page needs a title.", "code": "frontmatter_required",
			"anchor": map[string]any{"kind": "key", "key": "title"}, "fixes": nil, "new": true})
	}
	for _, l := range links(src) {
		if s.target(branch, p, l.target) != "" {
			continue
		}
		f := map[string]any{"severity": "error", "message": "This links to " + l.target + ", which doesn't exist.", "code": "broken_link", "line": l.line,
			"anchor": map[string]any{"kind": "link", "target": l.target, "occurrence": l.occurrence}, "fixes": []any{}, "new": true}
		if near := nearest(branch, l.target); near != "" {
			f["fixes"] = []any{map[string]any{"label": "Change to " + near, "replace": near}}
		}
		out = append(out, f)
	}
	return out
}

// nearest is a page whose URL starts as target does, for a fix.
func nearest(branch map[string]string, to string) string {
	for _, p := range slices.Sorted(maps.Keys(branch)) {
		u := "/" + strings.TrimSuffix(slugOf(p), ".ss") + "/"
		if n := len(to) - 4; n > 2 && strings.HasPrefix(u, to[:n]) {
			return u
		}
	}
	return ""
}

func (s *Server) validate(branch map[string]string, req map[string]any) map[string]any {
	after := maps.Clone(branch)
	files := []any{}
	for _, f := range list(req, "files") {
		after[str(f, "path")] = str(f, "source")
	}
	for _, f := range list(req, "files") {
		files = append(files, map[string]any{"path": str(f, "path"), "findings": s.findings(after, str(f, "path"))})
	}
	return map[string]any{"head": "h", "trunk": "t", "files": files, "counts": map[string]int{}}
}

// problems are the findings of every page.
func (s *Server) problems(branch map[string]string) map[string]any {
	files, errs := []any{}, 0
	for _, p := range slices.Sorted(maps.Keys(branch)) {
		if fs := s.findings(branch, p); len(fs) > 0 {
			files, errs = append(files, map[string]any{"path": p, "findings": fs}), errs+len(fs)
		}
	}
	return map[string]any{"head": "h", "files": files, "counts": map[string]int{"errors": errs}}
}

func (s *Server) save(draft string, branch map[string]string, req map[string]any, caller string) (any, func()) {
	if draft == "" || str(req, "message") == "" {
		return refusal{"", "wiki: save_many: bad request"}, nil
	}
	writes, deletes := list(req, "files"), list(req, "deletes")
	stale := []any{}
	gone := []string{}
	for _, e := range append(slices.Clone(writes), deletes...) {
		cur := ""
		if src, ok := branch[str(e, "path")]; ok {
			cur = Version(src)
		}
		if e["base_version"] != cur {
			stale = append(stale, map[string]any{"path": str(e, "path"), "base_version": e["base_version"], "current_version": cur})
		}
	}
	if len(stale) > 0 {
		return map[string]any{"status": "stale", "draft": draft, "stale": stale}, nil
	}
	after := maps.Clone(branch)
	versions := map[string]string{}
	paths := []string{}
	reviews := []reviewWrite{}
	for _, e := range deletes {
		gone = append(gone, str(e, "path"))
		delete(after, str(e, "path"))
		versions[str(e, "path")] = ""
		paths = append(paths, str(e, "path"))
	}
	for _, e := range writes {
		if from := str(e, "moved_from"); from != "" && !slices.Contains(gone, from) {
			return refusal{"", "wiki: moved_from must be among deletes"}, nil
		}
		if p := str(e, "path"); str(e, "source") == "" && !isGuide(p) && !isData(p) {
			return refusal{"", "wiki: the page is empty"}, nil
		}
		if e["review"] != nil || str(e, "moved_from") != "" && !isData(str(e, "path")) {
			w, no := s.reviewOf(str(e, "path"), e)
			if no != nil {
				return no, nil
			}
			reviews = append(reviews, w)
		}
		after[str(e, "path")] = str(e, "source")
		versions[str(e, "path")] = Version(str(e, "source"))
		paths = append(paths, str(e, "path"))
	}
	fresh := []any{}
	for _, p := range slices.Sorted(maps.Keys(after)) {
		had := map[string]bool{}
		if _, ok := branch[p]; ok {
			for _, f := range s.findings(branch, p) {
				had[f["message"].(string)] = true
			}
		}
		for _, f := range s.findings(after, p) {
			if !had[f["message"].(string)] {
				f["path"] = p
				fresh = append(fresh, f)
			}
		}
	}
	if len(fresh) > 0 {
		return map[string]any{"status": "invalid", "head": "h", "draft": draft, "new_errors": fresh, "counts": map[string]int{"errors": len(fresh), "new_errors": len(fresh)}}, nil
	}
	for _, src := range branch {
		s.blobs[Version(src)] = src
	}
	out := map[string]any{"status": "saved", "draft": draft, "commit": "c1", "pushed": true, "versions": versions, "counts": map[string]int{}}
	was := maps.Clone(s.Reviews[draft])
	if s.ReviewDown != "" && len(reviews) > 0 {
		out["review_error"] = s.ReviewDown
	} else {
		if _, no := s.applyReviews(draft, reviews, caller, true); no != nil {
			return no, nil // checked before the pages are written
		}
		states := map[string]any{}
		for _, w := range reviews {
			states[w.page] = s.reviewAnswer(draft, w.page)
		}
		out["reviews"] = states
		for _, p := range gone {
			if was[p] != "" {
				delete(s.Reviews[draft], p) // a move has taken it, or it goes with the page
			}
		}
	}
	s.Pages[draft] = after
	return out, func() { s.announce(draft, paths...) }
}

// DefaultSchema is a wiki.meta_schema answer with a field of each sort the page
// treats differently.
const DefaultSchema = `{"fields":[
 {"key":"title","label":"Title","type":"text","required":true,"wide":true,"summary":true,"standard":"title"},
 {"key":"description","label":"Description","type":"longtext","wide":true},
 {"key":"weight","aliases":["order"],"label":"Position","type":"number"},
 {"key":"hidden","aliases":["bookHidden"],"label":"Hidden","type":"switch"},
 {"key":"bookCollapseSection","label":"Collapsed","type":"switch","default_on":true,"applies_to":["folder"]},
 {"key":"owner","label":"Owner","type":"text"},
 {"key":"version","label":"Version","type":"text","group":"document-control"}],
 "groups_in_use":[]}`
