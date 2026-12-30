//go:build !js

package servedpage

import (
	"os"
	"path/filepath"
	"testing"
)

func TestZone(t *testing.T) {
	was := localtime
	t.Cleanup(func() { localtime = was })
	link := filepath.Join(t.TempDir(), "localtime")
	localtime = link
	t.Setenv("TZ", "") // puts back what it was
	for tz, want := range map[string]string{
		"": "UTC", "America/New_York": "America/New_York", ":Europe/Paris": "Europe/Paris", "/usr/share/zoneinfo/Asia/Tokyo": "Asia/Tokyo", "/etc/mine": "",
	} {
		os.Setenv("TZ", tz)
		if got := zone(); got != want {
			t.Errorf("TZ=%q: %q, want %q", tz, got, want)
		}
	}
	os.Unsetenv("TZ")
	if got := zone(); got != "" {
		t.Errorf("without a link: %q", got)
	}
	for file, want := range map[string]string{"/var/db/timezone/zoneinfo/Europe/Paris": "Europe/Paris", "../usr/share/zoneinfo/America/Argentina/Ushuaia": "America/Argentina/Ushuaia", "/somewhere/else": ""} {
		os.Remove(link)
		if err := os.Symlink(file, link); err != nil {
			t.Skip(err)
		}
		if got := zone(); got != want {
			t.Errorf("a link to %s: %q, want %q", file, got, want)
		}
	}
}
