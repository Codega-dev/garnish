package openurl

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode"
)

// ErrNotWebURL is returned by Open for a string that is not a web link: the
// operating system's handlers open local files, UNC paths and every
// registered application protocol, so only http, https and mailto pass.
var ErrNotWebURL = errors.New("not a web URL")

// checkWebURL reports nil when raw is an http, https or mailto link with no
// surrounding whitespace and no control characters (and, for http and https,
// a host). The error names the scheme only: the URL can carry a token.
func checkWebURL(raw string) error {
	if raw != strings.TrimSpace(raw) || strings.ContainsFunc(raw, unicode.IsControl) {
		return fmt.Errorf("%w: whitespace or control characters", ErrNotWebURL)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%w: unparsable", ErrNotWebURL)
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "http", "https":
		if u.Hostname() == "" {
			return fmt.Errorf("%w: %s link with no host", ErrNotWebURL, scheme)
		}
	case "mailto":
	default:
		return fmt.Errorf("%w: scheme %q", ErrNotWebURL, scheme)
	}
	return nil
}
