package gqlsource

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// InvalidNameError reports a caller-supplied string that is not a GraphQL
// Name. Param names the document argument or filter key the string came from
// (for example "table", "field", "filter key", or "orderBy direction"), and
// Name is the offending string.
type InvalidNameError struct {
	Param string
	Name  string
}

func (e InvalidNameError) Error() string {
	if e.Param != "" {
		return fmt.Sprintf("gqlsource: %s %q is not a valid GraphQL name", e.Param, e.Name)
	}
	return fmt.Sprintf("gqlsource: %q is not a valid GraphQL name", e.Name)
}

// ValidateGraphQLName checks that name matches the GraphQL Name grammar,
// [_A-Za-z][_0-9A-Za-z]*, and returns an InvalidNameError naming both the
// offending string and the parameter it came from. It is the one check every
// caller-supplied name must pass before it is written into a query document;
// it never sanitises or strips characters.
func ValidateGraphQLName(param, name string) error {
	if isGraphQLName(name) {
		return nil
	}
	return InvalidNameError{Param: param, Name: name}
}

func isGraphQLName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		switch {
		case r == '_':
		case r >= 'A' && r <= 'Z':
		case r >= 'a' && r <= 'z':
		case i > 0 && r >= '0' && r <= '9':
		default:
			return false
		}
	}
	return true
}

// validateGraphQLPath checks every dot-separated segment of a field path as a
// GraphQL Name. Empty segments (a leading, trailing, or doubled dot) are
// rejected too, because they would otherwise write an empty selection or
// relationship name into the document.
func validateGraphQLPath(param, path string) error {
	for _, seg := range strings.Split(path, ".") {
		if err := ValidateGraphQLName(param, seg); err != nil {
			return err
		}
	}
	return nil
}

// A builder whose signature predates error returns (kept for existing callers
// and tests) writes this marker instead of a query when a name fails
// validation. doGraphQL, fetchPage, and Page recognise the marker and return
// the encoded error before any request is sent. The raw NUL byte cannot occur
// in a valid query document — JSON-quoted strings escape it — and the payload
// is base64 so the offending text is never spliced into the document.
const (
	invalidQueryMarker    = "\x00gqlsource-invalid-name:"
	invalidQueryMarkerEnd = "\x00"
)

func encodeInvalidQuery(err error) string {
	if err == nil {
		return ""
	}
	var invalid InvalidNameError
	param, name := "", err.Error()
	if errors.As(err, &invalid) {
		param, name = invalid.Param, invalid.Name
	}
	payload := base64.RawStdEncoding.EncodeToString([]byte(param + "\x00" + name))
	return invalidQueryMarker + payload + invalidQueryMarkerEnd
}

// decodeInvalidQuery returns the InvalidNameError encoded in query by
// encodeInvalidQuery, or nil when query carries no marker.
func decodeInvalidQuery(query string) error {
	idx := strings.Index(query, invalidQueryMarker)
	if idx < 0 {
		return nil
	}
	rest := query[idx+len(invalidQueryMarker):]
	end := strings.IndexByte(rest, invalidQueryMarkerEnd[0])
	if end < 0 {
		return InvalidNameError{Param: "query", Name: "malformed invalid-name marker"}
	}
	raw, err := base64.RawStdEncoding.DecodeString(rest[:end])
	if err != nil {
		return InvalidNameError{Param: "query", Name: "malformed invalid-name marker"}
	}
	parts := strings.SplitN(string(raw), "\x00", 2)
	if len(parts) != 2 {
		return InvalidNameError{Param: "query", Name: string(raw)}
	}
	return InvalidNameError{Param: parts[0], Name: parts[1]}
}
