// Package fixgraft turns proposed fixes into grafts onto the developer's OWN
// checkout, so a review build compiles their tree — uncommitted work included —
// with the fixes swapped in at compile time and nothing is written to it.
//
// A graft reaches the compiler through `go build -overlay`, which takes a JSON
// map of "the file at this path" → "actually read it from here" (the word
// "overlay" below means only that Go flag; the feature is the graft). A fix
// needs no worktree, no branch and no commit to reach a binary. That removes
// an entire class of problem: worktrees competing over one administrative
// entry, a checkout pinned to HEAD while the designer previews the file on
// disk, and a patch that must survive being applied twice (once to build it,
// once to land it).
//
// It also decouples the producer from the developer's machine. The old
// commit-and-cherry-pick transport worked by sharing an object database, which
// requires the fixer and the reviewer to be the same filesystem. Content in
// the ticket is just data, so the fixer can be anywhere. Fixes that still
// arrive as commits only are materialized into content from local git objects
// (see Materialize) and then follow this same path — there is one transport,
// not two.
//
// # What a producer writes
//
// The fix goes in the bug's data side-channel under "files", one entry per file
// it touches:
//
//	"files": [{
//	  "path":     "inputs/alert.go",   // repo-relative, slash-separated
//	  "baseHash": "sha256:9f2c…",              // Hash of the PRE-fix content
//	  "content":  "package inputs ..."       // the whole file, POST-fix
//	}]
//
// baseHash is the file as the producer found it, and it is the entire safety
// mechanism: the fix is only compiled in while the developer's copy still hashes
// to it. Empty baseHash means the fix CREATES the file, and the check inverts —
// the path must not exist yet.
//
// A whole file rather than a diff, because a diff has to be re-matched by
// context every time it is applied: once to build it and again to land it, with
// no guarantee the two agree. Content plus a base hash is unambiguous, and it is
// what makes "what you approved is what lands" a fact rather than a hope.
//
// Deliberately no 3-way merge: Git's cherry-pick would attempt one when the
// developer's copy has moved on, and this does not. In a loop whose whole
// point is a human saying "yes, that is right", the thing they approved has
// to be the thing that lands — and a merged fix is not the fix they read.
// A fix whose base no longer matches is skipped with the file named, and the
// producer redrafts against the new base, which is a step it already knows
// how to take.
//
// **invariant:** a staged fix is applied WHOLE or not at all — every one of its
// files matched the base it was drafted against, or none of them are in the
// graft. A half-applied fix would compile something nobody proposed.
// **invariant:** Stage never writes to a source checkout. Replacement content
// goes to its own directory; the checkout is only read, and only to hash it.
package fixgraft

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"example.com/garnish/app/fixset"
)

// HashPrefix labels the digest so a stored hash says what it is, and so a future
// change of algorithm is a readable mismatch rather than a silent one.
const HashPrefix = "sha256:"

// Hash is the content digest a fix records for each file it touches, and the
// one Stage recomputes to decide whether the fix still fits. Producer and
// consumer must agree on it, which is why it lives here rather than in either.
func Hash(content []byte) string {
	sum := sha256.Sum256(content)
	return HashPrefix + hex.EncodeToString(sum[:])
}

// Result is one staging pass: the graft to build with, which fixes made it in,
// and why the others did not.
type Result struct {
	// Path is the graft (`go build -overlay`) JSON file, or "" when nothing was staged. An empty
	// Path means "build the checkout as it is", which is a valid outcome and not
	// an error — every fix may legitimately have been skipped.
	Path    string
	Applied []fixset.Fix
	Skips   []fixset.Skip
}

// Stage writes the replacement content for every fix that still fits its base
// into dir, and emits the graft JSON that maps the checkout's files to it.
//
// A fix is skipped, never forced, when the developer's copy of a file it touches
// has moved on since it was drafted. Git's cherry-pick would attempt a 3-way
// merge here; this deliberately does not. In a loop whose whole point is a human
// saying "yes, that is right", the thing they approved has to be the thing that
// lands — and a merged fix is not the fix they read. The producer redrafts
// against the new base, which is a step it already knows how to take.
func Stage(dir string, roots map[string]string, fixes []fixset.Fix) (Result, error) {
	var res Result
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return res, fmt.Errorf("preparing the graft directory: %w", err)
	}

	replace := map[string]string{}
	for _, fix := range fixes {
		root := roots[fix.Repo]
		if root == "" {
			res.Skips = append(res.Skips, skip(fix, "no checkout configured for repo "+fix.Repo))
			continue
		}
		if len(fix.Files) == 0 {
			res.Skips = append(res.Skips, skip(fix, "carries no file contents, so it cannot be grafted"))
			continue
		}

		// Verified in full before anything is staged, so a fix whose second file
		// has drifted cannot leave its first one in the graft.
		staged, reason := stageFix(dir, root, fix)
		if reason != "" {
			res.Skips = append(res.Skips, skip(fix, reason))
			continue
		}
		for disk, backing := range staged {
			replace[disk] = backing
		}
		res.Applied = append(res.Applied, fix)
	}

	if len(replace) == 0 {
		return res, nil
	}
	path := filepath.Join(dir, "graft.json")
	data, err := json.MarshalIndent(struct {
		Replace map[string]string
	}{replace}, "", "  ")
	if err != nil {
		return res, fmt.Errorf("encoding the graft: %w", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return res, fmt.Errorf("writing the graft: %w", err)
	}
	res.Path = path
	return res, nil
}

// stageFix checks every file of one fix against its recorded base and writes the
// replacements, returning the disk→backing pairs or the reason it cannot go in.
//
// Content is written under the fix's own id, and the file's name is kept, so a
// compiler error in a staged file names something a reader recognises rather
// than a numbered temporary.
func stageFix(dir, root string, fix fixset.Fix) (map[string]string, string) {
	type pending struct {
		disk, backing string
		content       []byte
	}
	var todo []pending

	for _, f := range fix.Files {
		disk := filepath.Join(root, filepath.FromSlash(f.Path))
		current, err := os.ReadFile(disk)
		switch {
		case err == nil && f.BaseHash == "":
			return nil, fmt.Sprintf("%s expects to create %s, but that file already exists", fix.BugID, f.Path)
		case err != nil && f.BaseHash != "":
			return nil, fmt.Sprintf("%s is missing from your checkout, so this fix has nothing to change", f.Path)
		case err == nil && Hash(current) != f.BaseHash:
			return nil, fmt.Sprintf("%s changed since this fix was drafted, so it no longer applies — it will be redrafted against your copy", f.Path)
		}

		backing := filepath.Join(dir, safeName(fix.BugID), filepath.FromSlash(f.Path))
		todo = append(todo, pending{disk: disk, backing: backing, content: []byte(f.Content)})
	}

	out := make(map[string]string, len(todo))
	for _, p := range todo {
		if err := os.MkdirAll(filepath.Dir(p.backing), 0o755); err != nil {
			return nil, "could not stage this fix: " + err.Error()
		}
		if err := os.WriteFile(p.backing, p.content, 0o644); err != nil {
			return nil, "could not stage this fix: " + err.Error()
		}
		out[p.disk] = p.backing
	}
	return out, ""
}

// Land writes an approved fix into the developer's checkout.
//
// It is a plain file write because the bytes being written are the same bytes
// the compiler read: what lands is exactly what was built and looked at, with no
// second application of a patch that could land differently from how it built.
// That equivalence is the whole reason to carry content rather than a diff.
//
// Verified in full first, for the same reason Stage is: this is the one place in
// the loop that writes to a tree someone works in, and a half-landed fix in it
// is the worst outcome available.
func Land(root string, fix fixset.Fix) error {
	if len(fix.Files) == 0 {
		return fmt.Errorf("this fix carries no file contents, so there is nothing to land")
	}
	for _, f := range fix.Files {
		disk := filepath.Join(root, filepath.FromSlash(f.Path))
		current, err := os.ReadFile(disk)
		if err == nil && f.BaseHash != "" && Hash(current) != f.BaseHash {
			return fmt.Errorf("%s changed since this fix was built, so nothing was written", f.Path)
		}
		if err != nil && f.BaseHash != "" {
			return fmt.Errorf("%s is missing from your checkout, so nothing was written", f.Path)
		}
	}
	for _, f := range fix.Files {
		disk := filepath.Join(root, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(disk), 0o755); err != nil {
			return fmt.Errorf("landing %s: %w", f.Path, err)
		}
		if err := os.WriteFile(disk, []byte(f.Content), 0o644); err != nil {
			return fmt.Errorf("landing %s: %w", f.Path, err)
		}
	}
	return nil
}

// safeName keeps a bug id usable as a directory name without depending on what
// the ticket store's ids look like.
func safeName(id string) string {
	out := make([]rune, 0, len(id))
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			out = append(out, r)
		default:
			out = append(out, '-')
		}
	}
	if len(out) == 0 {
		return "fix"
	}
	return string(out)
}

func skip(fix fixset.Fix, reason string) fixset.Skip {
	return fixset.Skip{BugID: fix.BugID, Reason: reason}
}
