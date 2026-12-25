// Package mutantoverlay stages review-mutant files into a checkout for
// preview rebuilds: it writes the ticket's mutant source beside the base
// file it was derived from, and removes it on revert. Staged mutants are
// ordinary uncommitted files (gitignored).
//
// It stages; it never lands. Landing a deliberate defect as an edit would
// make it committable, which is exactly what the temp-file convention
// exists to prevent.
//
// **invariant:** Stage verifies before writing and Revert verifies before
// removing — a hash mismatch on either side is a refusal with a reason,
// never a force.
// **invariant:** every file Stage writes or Revert removes is a mutant-named
// .go file inside the checkout root.
package mutantoverlay
