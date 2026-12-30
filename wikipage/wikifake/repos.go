package wikifake

// AddRepo makes the fake a wiki of several repositories, as the plugin's
// WIKI_REPOSITORIES does: s stays the first, in the group "g-first", and the answer is
// another, with its own pages, drafts and rights, that requests name with "repo". Call it
// before use, and change the answer's fields as a Server's; its requests are in the log
// of s.
func (s *Server) AddRepo(name, title, group string, pages map[string]string) *Server {
	o := New(pages)
	o.srv.Close() // it answers through s
	o.repo, o.title, o.group, o.first = name, title, group, s
	s.group = "g-first"
	s.beside = append(s.beside, o)
	return o
}

// inRepo is handle for the repository the request names. The caller holds the lock of s.
func (s *Server) inRepo(op string, req map[string]any, caller string) (any, func()) {
	name := str(req, "repo")
	if op == "repos" {
		return map[string]any{"repos": s.repos()}, nil
	}
	if name == "" && s.readable() {
		return s.handle(op, req, caller)
	}
	for _, o := range s.beside {
		if o.repo == name && o.readable() {
			o.mu.Lock()
			defer o.mu.Unlock()
			return o.handle(op, req, caller)
		}
	}
	return refusal{"NOT_FOUND", "wiki: there is no repository \"" + name + "\""}, nil
}

// readable reports whether the person may read the repository: in a wiki of one the
// answer to that is each handler's.
func (s *Server) readable() bool { return s.group == "" || s.Access["read"] == true }

func (s *Server) repos() []any {
	out := []any{}
	for _, o := range append([]*Server{s}, s.beside...) {
		if !o.readable() {
			continue
		}
		title := o.title
		if title == "" {
			title = "Wiki"
		}
		row := map[string]any{"repo": o.repo, "title": title, "access": o.Access}
		if o.group != "" {
			row["group_id"] = o.group
		}
		out = append(out, row)
	}
	return out
}

func (s *Server) announceInGroup(draft string, paths []string) {
	at := s
	if s.first != nil {
		at = s.first
	}
	at.Subs.Event("wiki.repo.changed", map[string]any{"repo": s.repo, "draft": draft, "paths": paths})
}
