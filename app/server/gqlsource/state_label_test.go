package gqlsource

import "testing"

// StateLabel has to serve two populations of state names from one column: the
// identifiers mci seeds for its typed ticket kinds, and the prose names a
// person types in the designer. The first must be humanised; the second must
// survive untouched.
func TestStateLabel(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"fix_proposed", "Fix Proposed"},
		{"detected", "Detected"},
		{"auto_resolved", "Auto Resolved"},
		{"In Code Review", "In Code Review"}, // already prose — unchanged
		{"Done", "Done"},
		{"", ""},
		{"__odd__name", "Odd Name"}, // empty segments don't panic or double-space
		{"éclair_state", "Éclair State"},
	} {
		if got := StateLabel(tc.in); got != tc.want {
			t.Errorf("StateLabel(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
