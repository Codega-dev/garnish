package servedpage

// Every list, and every wire with an Answer, has two columns that say how the asking goes:
// "asking" while the handler is asked, and "answered" once it did. A page shows with them
// that something is on its way, and puts away what was the answer to something else.

// waiting shows that the handler is being asked.
func (s *scope) waiting(id string) {
	s.showOnly(id, map[string]any{"asking": true, "answered": false})
}

// answeredBy is what a handler answered, with the columns about the asking.
func answeredBy(columns map[string]any, err error) map[string]any {
	if columns == nil {
		columns = map[string]any{}
	}
	columns["asking"], columns["answered"] = false, err == nil
	return columns
}

// showOnly shows these columns of the last answer called id, and leaves all others.
func (s *scope) showOnly(id string, columns map[string]any) {
	for _, r := range s.bindings.Records {
		if r.List != id || r.Selected || r.Table != "" {
			continue
		}
		for _, f := range r.Fields {
			value, has := columns[f.Column]
			if w := s.find(f.Target); has && w != nil && s.page.cards[f.Target] == s.card {
				s.setColumn(w, f, value)
			}
		}
	}
}

// lacks reports whether one of the arguments that needs names is not there, is empty, or
// is false.
func lacks(args Args, needs []string) bool {
	for _, name := range needs {
		if !holds(args[name]) {
			return true
		}
	}
	return false
}
