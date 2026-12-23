package main

import (
	"net/url"
	"strings"
)

// tokenFrom pulls the "token" parameter out of a URL query or fragment string
// (with its leading "?" or "#").
func tokenFrom(s string) string {
	s = strings.TrimPrefix(strings.TrimPrefix(s, "?"), "#")
	if s == "" {
		return ""
	}
	params, err := url.ParseQuery(s)
	if err != nil {
		return ""
	}
	return params.Get("token")
}

// TokenFromURL is the pure decision logic for initBrowser: given the page's
// URL fragment, query string and whether the per-tab SSO attempt flag is set,
// it returns the token to store (if any). A fragment token is honored only
// when an attempt is in progress; a query-string token is never honored.
func TokenFromURL(fragment, query string, attempt bool) string {
	if !attempt {
		return ""
	}
	return tokenFrom(fragment)
}

// tokenFromURL is the unexported alias used by callers in this package.
func tokenFromURL(fragment, query string, attempt bool) string {
	return TokenFromURL(fragment, query, attempt)
}
