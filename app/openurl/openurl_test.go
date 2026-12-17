//go:build !js

package openurl

import "testing"

// Sign-in failed in WSL with "xdg-open: executable file not found" on
// 2026-12-17: the link must go to Windows there, and only there.
func TestCommand_PicksTheHostsHandler(t *testing.T) {
	const link = "https://example.com/login?a=1&b=2"
	for _, c := range []struct {
		goos string
		wsl  bool
		want string
	}{
		{"windows", false, "rundll32"},
		{"darwin", false, "open"},
		{"linux", false, "xdg-open"},
		{"linux", true, windowsHandler},
	} {
		name, args := command(c.goos, c.wsl, link)
		if name != c.want {
			t.Errorf("%s wsl=%v opens with %s, want %s", c.goos, c.wsl, name, c.want)
		}
		if args[len(args)-1] != link {
			t.Errorf("%s wsl=%v: link passed as %q", c.goos, c.wsl, args)
		}
	}
}
