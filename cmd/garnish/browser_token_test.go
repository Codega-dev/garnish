package main

import "testing"

func TestTokenFromURLNeedsAttempt(t *testing.T) {
	cases := []struct {
		name     string
		fragment string
		query    string
		attempt  bool
		want     string
	}{
		{"fragment with flag", "#token=secret", "", true, "secret"},
		{"fragment without flag", "#token=secret", "", false, ""},
		{"query with flag", "", "?token=secret", true, ""},
		{"query without flag", "", "?token=secret", false, ""},
		{"route fragment", "#/tickets/1", "", false, ""},
		{"route fragment with flag", "#/tickets/1", "", true, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := TokenFromURL(c.fragment, c.query, c.attempt); got != c.want {
				t.Fatalf("TokenFromURL(%q, %q, %v) = %q, want %q", c.fragment, c.query, c.attempt, got, c.want)
			}
			if got := tokenFromURL(c.fragment, c.query, c.attempt); got != c.want {
				t.Fatalf("tokenFromURL(...) = %q, want %q", got, c.want)
			}
		})
	}
}
