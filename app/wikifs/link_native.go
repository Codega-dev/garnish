//go:build !js

package wikifs

import "net/http"

// withoutCredentials does nothing: the client has no cookies, and a request for a
// link is given no credential.
func withoutCredentials(*http.Request) {}
