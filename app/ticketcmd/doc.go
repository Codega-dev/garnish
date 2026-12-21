// Package ticketcmd declares the service-desk verbs onto an action
// registry: assign, prioritize, transition, open, and unassign over the
// ambient ticket selection. Verbs are nullary actions — operands resolve
// from Context at fire time, gating via Enabled — so menus, shortcuts,
// palette picks, and agent turns fire the same actions.
//
// Execution goes through Executor (field updates, transitions, comments),
// which pages bind to their live sources; tests substitute a fake. A
// denied transition surfaces as status text, never a silent no-op: the
// server (guards, approvals) decides legality, the verb only asks.
//
// **invariant:** every verb reports its outcome through Deps.Notify —
// success counts, per-ticket errors, and empty-context notes — so the
// shell toasts always answer "what just happened".
package ticketcmd
