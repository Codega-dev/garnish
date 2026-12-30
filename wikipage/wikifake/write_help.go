package wikifake

import (
	"encoding/json"
	"net/http"
	"path"
	"strings"
)

// chat answers for the chat plugin: what it has, and what it hears.
func (s *Server) chat(w http.ResponseWriter, route string, body []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	answer := s.Models
	if answer != nil && path.Base(route) == "transcribe" {
		answer = map[string]any{"text": s.Heard(body)}
	}
	if answer == nil {
		http.Error(w, `{"code":"","message":"plugin router: no handler registered"}`, http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(answer)
}

// autolink links the first mention of each page's title, as it is written there.
func (s *Server) autolink(req map[string]any) map[string]any {
	text, links := str(req, "text"), 0
	for file, src := range s.Pages[str(req, "draft")] {
		_, rest, _ := strings.Cut(src, "title: ")
		title, _, _ := strings.Cut(rest, "\n")
		if file == str(req, "path") || title == "" || !strings.Contains(text, title) {
			continue
		}
		links++
		text = strings.Replace(text, title, "["+title+"](/"+strings.TrimSuffix(strings.TrimSuffix(file, ".md"), "_index")+"/)", 1)
	}
	return map[string]any{"text": text, "links": links}
}
