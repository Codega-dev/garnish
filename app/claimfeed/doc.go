// Package claimfeed reads claimlet's review queue: text entailment claims
// (premise/hypothesis) with stored labels, model predictions, and the
// misfit queue, plus the decide/undo round-trip. It is garnish's second
// review corpus beside the visual widget findings — one surface, two
// corpora, each backend the source of truth for its own.
//
// Decisions go straight to claimlet's /api/decide and land in its
// <set>.decisions.json, exactly as if clicked in claimlet's own UI: no
// format conversion, no import step, so the Claude training loop sees
// garnish judgments live.
//
// The claimlet address comes from garnish's settings file (the claimletURL
// key, default http://127.0.0.1:8420), never from the environment.
//
// **invariant:** this package never invents claim state — queue rows,
// verdicts, and stats come from claimlet's API; decisions go back through
// it. A silent server reads as an error, never an empty queue.
package claimfeed
