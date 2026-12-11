package bugfeed

import (
	"context"

	"example.com/garnish/app/fixset"
)

// Fixes fetches the proposed fixes awaiting a human's verdict, in the shape
// Sync applies them.
//
// This is what the local queue used to hold. Fetching it every cycle instead of
// mirroring it means the ticket store is the only place a fix exists: nothing
// can be pending here that the server has closed, and no decision can be
// recorded here that the server never hears about. The cost is that a run with
// no reachable server has no fixes to compare — which is true, and better said
// than papered over with a stale copy.
func Fixes(ctx context.Context, f Feed) ([]fixset.Fix, error) {
	bugs, err := f.Open(ctx)
	if err != nil {
		return nil, err
	}
	return ProposedFixes(bugs), nil
}

// ProposedFixes maps the fix_proposed bugs onto what Sync needs, dropping any
// whose patch is missing.
//
// A patchless fix_proposed bug is not an error worth failing on — the worker
// may be mid-write — but it must not reach Sync, which would report it as a
// stale patch and blame the developer's tree for an empty diff.
func ProposedFixes(bugs []Bug) []fixset.Fix {
	var out []fixset.Fix
	for _, b := range bugs {
		// A fix must carry something buildable. Content is what a build compiles;
		// a patch is what a producer still on the commit transport posts. Neither
		// means the worker is mid-write, and an empty fix reaching the queue is
		// reported as a stale patch, which blames the developer's tree for nothing.
		if b.State != StateFixProposed || (b.Patch == "" && len(b.Files) == 0) {
			continue
		}
		out = append(out, fixset.Fix{
			BugID:     b.ID,
			Repo:      b.Repo,
			Path:      b.Path,
			Component: b.Component,
			Rule:      b.Rule,
			Summary:   b.Title,
			Patch:     b.Patch,
			SHA:       b.SHA,
			Scene:     b.Scene,
			Files:     b.Files,
		})
	}
	return out
}

// FixFor returns the proposed fix for one bug, or false when that bug is not
// currently proposing one.
//
// It re-reads the store rather than trusting what the page is displaying: a
// decision acts on a commit and a path, and acting on a stale copy of either is
// how a reviewer lands something other than what they looked at.
func FixFor(ctx context.Context, f Feed, bugID string) (fixset.Fix, bool, error) {
	fixes, err := Fixes(ctx, f)
	if err != nil {
		return fixset.Fix{}, false, err
	}
	for _, fix := range fixes {
		if fix.BugID == bugID {
			return fix, true, nil
		}
	}
	return fixset.Fix{}, false, nil
}
