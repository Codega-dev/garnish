// Package gqlpage is the shared paged, state-filtered read behind garnish's
// feeds (bugfeed, labelfeed, runsfeed). Each feed used to download one
// table read of up to 1000 rows in every state with every column, then keep
// client-side the rows in the states it shows. Three things went wrong as
// the tables grew: the 1000 cap was silent, so rows the user was waiting on
// could be missing with no indication; the reply carried the `data` JSON
// column for every row, so a few hundred rows with large `data` could
// exceed the 8 MiB clientMaxBody cap and fail the read outright; and the
// client paid to transfer and decode rows it immediately discarded.
//
// ReadAll asks the server for the rows in the wanted states only (one
// stateId _in filter, so a feed needing counts per state asks for those
// states, not for everything), pages through them in a fixed-size page with
// a stable order until the server has none left, and reports whether it
// stopped complete. No row that matches is dropped, and the safety-net cap
// is never silent: Complete() == false means the read was truncated at
// MaxRows, which the caller must show or log once.
//
// **invariant:** a Read never fails because the table is large — it
// succeeds up to MaxRows and says so when it cannot go further.
package gqlpage
