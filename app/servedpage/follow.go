package servedpage

// A List with Follow is asked again when one of its arguments is another: what was picked
// beside it, a column of another list, or a parameter that the host changed in the map it
// gave (Options.Params).

// follow asks the lists of the scope again that have to follow.
func (s *scope) follow() {
	for _, it := range s.lists {
		if it.Follow && it.bound && !it.stale && !same(s.args(it.Args, nil), it.about) {
			s.askAgain(it)
		}
	}
}
