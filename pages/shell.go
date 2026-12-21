package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/nav"
)

// garnish's shells are glimmer's AppShell: the project root is
// inputs.NewAppShell("main-shell") with a picked variant applied
// (catalog.ApplyVariant(shell, "AppShell", <name>)), and it is a
// nav.PageHost as is — pages are addressed by page index with the
// Active/Select/SubscribePageChanged shape, so the router drives it with
// no adapter. This assertion pins that: a chrome that stops satisfying
// PageHost breaks bookmarks.
var _ nav.PageHost = (*inputs.AppShell)(nil)

// ShellPageIndex returns the first page index whose content satisfies pred,
// or -1. Match by type, not position, so a shell reorder stays correct.
func ShellPageIndex(s nav.PageHost, pred func(core.Widget) bool) int {
	if s == nil {
		return -1
	}
	if sh, ok := s.(*inputs.AppShell); ok && sh == nil {
		return -1
	}
	for i := 0; i < s.PageCount(); i++ {
		if p := s.PageAt(i); p != nil && pred(p) {
			return i
		}
	}
	return -1
}

// shellPageOf returns the shell's first page of type T, the zero T when the
// shell is nil or holds none.
func shellPageOf[T core.Widget](s nav.PageHost) T {
	var zero T
	if s == nil {
		return zero
	}
	if sh, ok := s.(*inputs.AppShell); ok && sh == nil {
		return zero
	}
	for i := 0; i < s.PageCount(); i++ {
		if p, ok := s.PageAt(i).(T); ok {
			return p
		}
	}
	return zero
}

// ShellSelectWhere selects the first page satisfying pred. Reports whether
// one was found.
func ShellSelectWhere(s nav.PageHost, pred func(core.Widget) bool) bool {
	if s == nil {
		return false
	}
	if sh, ok := s.(*inputs.AppShell); ok && sh == nil {
		return false
	}
	if i := ShellPageIndex(s, pred); i >= 0 {
		s.Select(i)
		return true
	}
	return false
}
