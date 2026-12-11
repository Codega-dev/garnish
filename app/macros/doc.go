// Package macros stores versioned canned responses and applies them as
// actions. A macro is a named reply body teams reuse ("ask for logs",
// "reset-password steps"); applying posts it as a comment on the ambient
// ticket selection through the same Executor verbs use, so usage lands
// in the audit trail like any other action.
//
// Bodies are versioned, never edited in place: Apply records which
// version went where, and the store keeps every version. Visibility can
// scope a macro to request kinds later; v1 macros apply everywhere.
//
// **invariant:** Store never mutates a saved version — Save mints a new
// version row, and ApplyCommand pins the version current at registration.
// Re-sync applies (Applies.Sync) after edits so the palette never posts a
// stale body.
package macros
