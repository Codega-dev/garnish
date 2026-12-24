//go:build !js

package openurl

import (
	"errors"
	"strings"
	"testing"
)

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

// Open hands the OS handler only web links: a file, UNC path or application
// protocol must never start a process.
func TestOpenRefusesNonWebURLs(t *testing.T) {
	var started [][]string
	old := start
	start = func(name string, args ...string) error {
		started = append(started, append([]string{name}, args...))
		return nil
	}
	t.Cleanup(func() { start = old })

	for _, in := range []string{
		"file:///etc/passwd",
		`C:\Windows\notepad.exe`,
		`\\host\share\x`,
		"javascript:alert(1)",
		"ms-settings:",
		"",
		"https://",
		" https://example.com/a",
		"https://example.com/a\n",
		"https://example.com/\x00",
	} {
		err := Open(in)
		if !errors.Is(err, ErrNotWebURL) {
			t.Errorf("Open(%q) = %v, want ErrNotWebURL", in, err)
		} else if in != "" && strings.Contains(err.Error(), in) {
			t.Errorf("Open(%q) error repeats the URL: %v", in, err)
		}
	}
	if len(started) != 0 {
		t.Fatalf("refused inputs started processes: %q", started)
	}

	for _, in := range []string{"https://example.com/a?b=c", "mailto:a@example.com", "HTTP://example.com"} {
		started = nil
		if err := Open(in); err != nil {
			t.Errorf("Open(%q) = %v, want nil", in, err)
			continue
		}
		if len(started) != 1 {
			t.Errorf("Open(%q) started %d processes, want 1", in, len(started))
			continue
		}
		argv := started[0]
		if argv[len(argv)-1] != in {
			t.Errorf("Open(%q): link passed as %q, want it as the last single argument", in, argv)
		}
		n := 0
		for _, a := range argv[1:] {
			if strings.Contains(a, in) {
				n++
			}
		}
		if n != 1 {
			t.Errorf("Open(%q): link appears in %d arguments of %q, want 1", in, n, argv)
		}
	}
}
