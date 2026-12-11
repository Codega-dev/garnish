package ticketchat

import "testing"

func TestNormalizeEndpoint(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"", ""},
		{"   ", ""},
		{"http://localhost:8080/query", "http://localhost:8080/query"},
		{"localhost:8080", "http://localhost:8080/query"},
		{"localhost:8080/", "http://localhost:8080/query"},
		{"  example.com  ", "http://example.com/query"},
		{"https://codega.io/query", "https://codega.io/query"},
		{"https://host/custom/path", "https://host/custom/path"},
		{"ws://host/subscriptions", "ws://host/subscriptions"},
	} {
		if got := NormalizeEndpoint(tc.in); got != tc.want {
			t.Errorf("NormalizeEndpoint(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestIsLoopback(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want bool
	}{
		{"http://localhost:8080/query", true},
		{"localhost:8080", true},
		{"http://127.0.0.1:8080/query", true},
		{"http://[::1]/query", true},
		{"https://codega.io/query", false},
		{"example.com", false},
		{"", false},
	} {
		if got := IsLoopback(tc.in); got != tc.want {
			t.Errorf("IsLoopback(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}
