//go:build js

package wikifs

import "net/http"

// withoutCredentials has the browser send no cookie with a link, also when the
// storage is on the application's own address. It reads this header as an option
// of the request and does not send it.
func withoutCredentials(r *http.Request) { r.Header.Set("js.fetch:credentials", "omit") }
