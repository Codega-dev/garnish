package servedpage

import "cmp"

// A list can show its first rows only, and more of them each time the person asks
// (List.First). What is there stays as it is; the list's column "left" says how many rows
// are not shown.

// sized is how many rows of a growing list to ask for: the first ones again when it is
// asked for something else than last time.
func (it *list) sized(args Args) int {
	if it.size == 0 || !same(args, it.last) {
		it.size = it.First
	}
	it.last = args
	return it.size
}

// grown is a as the list shows it: all there is, with the number of rows that are left.
func grown(a Answer, columns map[string]any) Answer {
	left := 0
	if a.Total != nil {
		left = max(0, *a.Total-len(a.Rows))
	}
	if columns != nil {
		columns["left"] = left
	}
	a.Total = nil
	return a
}

// more shows more rows of the lists whose ids are in args.
func (s *scope) more(args Args) {
	for _, id := range args {
		if it := s.list(text(id)); it != nil && it.First > 0 && it.bound {
			it.size += cmp.Or(it.More, it.First)
			it.quiet = true
			it.again()
			it.quiet = false
		}
	}
}

// list is the list that fills the widget id, here or around.
func (s *scope) list(id string) *list {
	for at := s; at != nil; at = at.outer {
		for _, it := range at.lists {
			if it.Target == id {
				return it
			}
		}
	}
	return nil
}
