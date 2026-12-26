//go:build !js

package wikipage

import "testing"

func TestPreferredLanguagesFromTheSystemLocale(t *testing.T) {
	t.Setenv("LC_ALL", "de_AT.UTF-8")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "")
	if got := preferredLanguages(); got != "de_AT" {
		t.Errorf("preferredLanguages() = %q, want %q", got, "de_AT")
	}

	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "fr_FR.UTF-8")
	if got := preferredLanguages(); got != "fr_FR" {
		t.Errorf("preferredLanguages() with only LANG set = %q, want %q", got, "fr_FR")
	}

	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "")
	if got := preferredLanguages(); got != "" {
		t.Errorf("preferredLanguages() with no locale = %q, want %q", got, "")
	}
}
