package wikifake

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

// linkPath is where the links lead. They carry a signature the fake does not look
// at beyond its being there.
const linkPath = "/_local/files/"

// pdfID is the Files id of what wiki.pdf makes.
const pdfID = "the.pdf"

// linkLife is how long a link works.
const linkLife = 5 * time.Minute

// ticket is an upload somebody asked a link for: who, what they said it would be,
// and the bytes once they are there.
type ticket struct {
	user, mediaType string
	size            int
	data            []byte
}

// imageTypes are the types that can be uploaded, by extension.
var imageTypes = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp", ".bmp": "image/bmp"}

func (s *Server) link(op, id string) string {
	return s.URL + linkPath + url.PathEscape(id) + "?op=" + op + "&sig=secret"
}

func (s *Server) linkEnd() string { return time.Now().Add(linkLife).UTC().Format(time.RFC3339) }

// ForgetUploads forgets the uploads nobody has saved, as a restart of the plugin
// does.
func (s *Server) ForgetUploads() { s.With(func() { clear(s.tickets) }) }

// useLink answers a link: whoever has it may use it, and needs to say no more.
func (s *Server) useLink(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	defer s.mu.Unlock()
	id := strings.TrimPrefix(r.URL.Path, linkPath)
	op := map[string]string{http.MethodGet: "get", http.MethodPut: "put"}[r.Method]
	s.log = append(s.log, Request{Op: "link." + op, Body: map[string]any{"id": id}, Header: r.Header.Clone()})
	if s.DeadLinks > 0 {
		s.DeadLinks--
		http.Error(w, "presigned URL expired", http.StatusUnauthorized)
		return
	}
	if r.URL.Query().Get("sig") == "" || r.URL.Query().Get("op") != op || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
		http.Error(w, "bad signature", http.StatusUnauthorized)
		return
	}
	if op == "get" {
		b := s.Images[id]
		if id == pdfID {
			b = s.PDFBytes
		} else if draft, p, ok := strings.Cut(id, dataID); ok {
			b = []byte(s.Pages[draft][p])
		}
		_, _ = w.Write(b)
		return
	}
	t, ok := s.tickets[id]
	if !ok || r.Header.Get("Content-Type") != t.mediaType || len(raw) != t.size {
		http.Error(w, "not what was asked for", http.StatusBadRequest)
		return
	}
	t.data = raw
	s.tickets[id] = t
}

// uploadLink is wiki.image.upload.
func (s *Server) uploadLink(req map[string]any, caller string) any {
	name, mediaType := str(req, "name"), str(req, "type")
	size, _ := req["size"].(float64)
	switch want := imageTypes[strings.ToLower(path.Ext(name))]; {
	case want == "" || want != mediaType:
		return refusal{"NOT_ALLOWED", "wiki: image " + strconv.Quote(name) + ": images: only PNG, JPEG, GIF, WebP and BMP images can be uploaded, each under its own type"}
	case size <= 0 || size > 25<<20:
		return refusal{"NOT_ALLOWED", "wiki: image " + strconv.Quote(name) + ": images: image exceeds the size limit"}
	}
	s.next++
	id := "ticket" + strconv.Itoa(s.next)
	s.tickets[id] = ticket{user: caller, mediaType: mediaType, size: int(size)}
	return map[string]any{"upload": id, "url": s.link("put", id), "method": http.MethodPut,
		"headers": []any{map[string]any{"name": "Content-Type", "value": mediaType}}, "expires_at": s.linkEnd()}
}

// saveImage is wiki.image.save.
func (s *Server) saveImage(draft string, req map[string]any, caller string) (any, func()) {
	upload, fileID, page := str(req, "upload"), str(req, "file_id"), fileOf(str(req, "slug"))
	if (upload == "") == (fileID == "") {
		return refusal{"HANDLER_ERROR", "wiki: send exactly one of upload and file_id"}, nil
	}
	in := s.Pages[draft]
	if s.OldImages {
		in = s.Pages[""]
	}
	if _, ok := in[page]; !ok {
		return refusal{"NOT_FOUND", "wiki: page not found: " + str(req, "slug")}, nil
	}
	data := s.uploads[fileID]
	if upload != "" {
		t, ok := s.tickets[upload]
		if !ok || t.user != caller {
			return refusal{"NOT_ALLOWED", "wiki: that upload is not yours, or too old to save; upload the image again"}, nil
		}
		if t.data == nil {
			return refusal{"NOT_ALLOWED", "the upload has not arrived, or is not the size it was said to be"}, nil
		}
		data = t.data
	}
	ref := str(req, "ref")
	ext := path.Ext(ref)
	at := func(ref string) []byte { return s.Images[imagePath(str(req, "slug"), ref)] }
	for n := 1; at(ref) != nil && !bytes.Equal(at(ref), data); n++ {
		ref = strings.TrimSuffix(str(req, "ref"), ext) + "_" + strconv.Itoa(n) + ext
	}
	file := imagePath(str(req, "slug"), ref)
	answer := map[string]any{"draft": draft, "path": file, "ref": ref, "written": at(ref) == nil}
	if at(ref) != nil {
		return answer, nil
	}
	s.Images[file] = slices.Clone(data)
	return answer, func() { s.announce(draft, file) }
}

// importImage is wiki.image.import, for the pictures of Sites.
func (s *Server) importImage(draft string, req map[string]any, caller string) (any, func()) {
	data := s.Sites[str(req, "url")]
	if data == nil {
		return refusal{"NOT_ALLOWED", "wiki: images: the picture could not be fetched: the site answered 403"}, nil
	}
	const id = "imported"
	s.uploads[id] = data
	return s.saveImage(draft, map[string]any{"slug": req["slug"], "ref": str(req, "ref") + ".png", "file_id": id}, caller)
}
