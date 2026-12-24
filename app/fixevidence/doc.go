// Package fixevidence decodes the fix evidence a bug carries on its data
// column into the typed record the bug detail view renders.
//
// **invariant:** Decode reads only data["evidence"] and returns a zero
// Record with false when that key is absent, is not an object, or names a
// version other than 1. Every other missing or mistyped key degrades to the
// field's zero value — the view hides what is empty rather than refusing
// the record.
package fixevidence
