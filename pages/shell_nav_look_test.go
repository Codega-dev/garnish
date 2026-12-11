package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// TestShellNavUsesNavigationLook pins the navigation-list contract for the
// three stack shells: the -nav group wears the Navigation look (transparent
// items, the current page under a soft Primary pill), page 0 is active, and
// routing through the shell mirrors into the group. No nav member keeps the
// retired Filled grey-hole slab.
func TestShellNavUsesNavigationLook(t *testing.T) {
	titles := []string{"Home", "People", "Data"}
	icons := []string{"home", "person", "database"}

	newShell := func(kind ShellKind, id string) AppShell {
		return fillShellNav(NewAppShell(kind, id), titles, icons)
	}

	cases := []struct {
		kind     ShellKind
		vertical bool
	}{
		{ShellSidebar, true},
		{ShellDrawer, true},
		{ShellTopBar, false},
	}

	for _, tc := range cases {
		s := newShell(tc.kind, "navlook-"+string(tc.kind))
		var nav *inputs.ButtonGroup
		var btns []*inputs.Button
		switch sh := s.(type) {
		case *sidebarShell:
			nav = sh.nav
			btns = sh.navBtns
			if sh.nav.Vertical != tc.vertical {
				t.Errorf("%s nav Vertical = %v, want %v", tc.kind, sh.nav.Vertical, tc.vertical)
			}
		case *drawerShell:
			nav = sh.nav
			btns = sh.navBtns
			if sh.nav.Vertical != tc.vertical {
				t.Errorf("%s nav Vertical = %v, want %v", tc.kind, sh.nav.Vertical, tc.vertical)
			}
		case *topbarShell:
			nav = sh.nav
			btns = sh.navBtns
			if sh.nav.Vertical {
				t.Errorf("%s nav Vertical = true, want horizontal", tc.kind)
			}
		default:
			t.Fatalf("%s shell has unexpected type %T", tc.kind, s)
		}
		if nav == nil {
			t.Fatalf("%s nav is nil", tc.kind)
		}
		if nav.Look != inputs.ButtonGroupNavigation {
			t.Errorf("%s nav Look = %v, want ButtonGroupNavigation", tc.kind, nav.Look)
		}
		if got := nav.Active(); got != 0 {
			t.Errorf("%s nav Active = %d, want 0 (page 0)", tc.kind, got)
		}
		if got := s.Active(); got != 0 {
			t.Errorf("%s shell Active = %d, want 0", tc.kind, got)
		}
		for i, b := range btns {
			if b == nil {
				t.Fatalf("%s nav button %d is nil", tc.kind, i)
			}
			if b.Variant == theme.ButtonFilled {
				t.Errorf("%s nav button %d uses Filled variant", tc.kind, i)
			}
		}
		if nav.Variant == theme.ButtonFilled {
			t.Errorf("%s nav group Variant is Filled, want Text base", tc.kind)
		}
		s.Select(2)
		if got := s.Active(); got != 2 {
			t.Errorf("%s shell Active after Select(2) = %d, want 2", tc.kind, got)
		}
		if got := nav.Active(); got != 2 {
			t.Errorf("%s nav Active after Select(2) = %d, want 2", tc.kind, got)
		}
	}
}

// fillShellNav adds pages with icons and returns s.
func fillShellNav(s AppShell, titles, icons []string) AppShell {
	for i, title := range titles {
		icon := ""
		if i < len(icons) {
			icon = icons[i]
		}
		s.AddPage(title, icon, inputs.NewLabel("navlook-page-"+title, title))
	}
	return s
}
