//go:build !js

package wikipage

import "testing"

func TestPreferredLanguagesNative(t *testing.T) {
	t.Run("LC_ALL cuts at the dot", func(t *testing.T) {
		t.Setenv("LC_ALL", "de_AT.UTF-8")
		t.Setenv("LC_MESSAGES", "fr_FR.UTF-8")
		t.Setenv("LANG", "en_US.UTF-8")
		if got := preferredLanguages(); got != "de_AT" {
			t.Fatalf("preferredLanguages() = %q, want %q", got, "de_AT")
		}
	})

	t.Run("LC_MESSAGES beats LANG", func(t *testing.T) {
		t.Setenv("LC_ALL", "")
		t.Setenv("LC_MESSAGES", "fr_FR.UTF-8")
		t.Setenv("LANG", "en_US.UTF-8")
		if got := preferredLanguages(); got != "fr_FR" {
			t.Fatalf("preferredLanguages() = %q, want %q", got, "fr_FR")
		}
	})

	t.Run("LANG when the others are empty", func(t *testing.T) {
		t.Setenv("LC_ALL", "")
		t.Setenv("LC_MESSAGES", "")
		t.Setenv("LANG", "en_US.UTF-8")
		if got := preferredLanguages(); got != "en_US" {
			t.Fatalf("preferredLanguages() = %q, want %q", got, "en_US")
		}
	})

	t.Run("all empty", func(t *testing.T) {
		t.Setenv("LC_ALL", "")
		t.Setenv("LC_MESSAGES", "")
		t.Setenv("LANG", "")
		if got := preferredLanguages(); got != "" {
			t.Fatalf("preferredLanguages() = %q, want %q", got, "")
		}
	})
}
