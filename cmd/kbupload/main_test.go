package main

import "testing"

// TestNormalizeDestPrefix pins the shell-agnostic behaviour: PowerShell/cmd pass
// "/" through untouched, while Git Bash mangles a leading "/" into the Git
// install root (EXEPATH's dir). Both must yield the same logical wiki path.
func TestNormalizeDestPrefix(t *testing.T) {
	// Mirrors the real Git Bash EXEPATH observed on Windows, passed in as
	// exePath: it points at the Git program dir, and "/" maps to its parent
	// ("…/Git").
	const exePath = `C:\Program Files\Git\bin`

	cases := []struct {
		name string
		arg  string
		want string
	}{
		// PowerShell / cmd: no mangling.
		{"pwsh root", "/", "/"},
		{"pwsh section", "/designer", "/designer"},
		{"pwsh nested", "/designer/drag-and-drop", "/designer/drag-and-drop"},
		// Git Bash MSYS mangling of a leading slash.
		{"gitbash root", "C:/Program Files/Git", "/"},
		{"gitbash section", "C:/Program Files/Git/designer", "/designer"},
		{"gitbash nested", "C:/Program Files/Git/designer/drag-and-drop", "/designer/drag-and-drop"},
		{"gitbash backslashes", `C:\Program Files\Git\designer`, "/designer"},
		// Leading-slash-free form nobody mangles.
		{"no slash", "designer", "/designer"},
		{"no slash trailing", "designer/", "/designer"},
		// Idempotence / tidy-up.
		{"empty", "", "/"},
		{"spaces", "  /designer  ", "/designer"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := normalizeDestPrefix(c.arg, exePath); got != c.want {
				t.Fatalf("normalizeDestPrefix(%q) = %q, want %q", c.arg, got, c.want)
			}
		})
	}
}

// TestNormalizeDestPrefix_UnknownRoot: with no exePath ("") to identify the install
// root, a mangled drive-letter prefix falls back to the wiki root rather than
// creating a "C:/…" folder tree.
func TestNormalizeDestPrefix_UnknownRoot(t *testing.T) {
	if got := normalizeDestPrefix("D:/some/other/root/designer", ""); got != "/" {
		t.Fatalf("unknown-root mangled prefix = %q, want %q", got, "/")
	}
	// A clean logical path is still untouched even with an empty exePath.
	if got := normalizeDestPrefix("/omni", ""); got != "/omni" {
		t.Fatalf("clean prefix = %q, want %q", got, "/omni")
	}
}
