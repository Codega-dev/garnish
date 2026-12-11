package fixgraft

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"

	"example.com/garnish/app/fixset"
)

// Materialize fills in Files for fixes that carry only a commit, reading the
// change from local git objects so every fix — content or commit — follows
// the one graft transport afterwards.
//
// For each file the fix touches, the pre-fix content comes from the commit's
// parent (or nothing, when the commit creates the file) and the post-fix
// content from the commit itself; the pair becomes a fixset.File with the
// base hash Stage verifies. Whole-or-nothing like everything else here: a
// fix that renames, deletes, or otherwise unmodellably changes a file is
// skipped whole rather than staged partial, and the reason says the producer
// should redraft it with file contents.
//
// Fixes that already carry Files pass through untouched. What reaches Stage
// afterwards is uniform: content fixes stage against the base hash, and a
// developer edit that moved the file since drafting skips with the file
// named — whether the fix arrived as content or as a commit.
func Materialize(roots map[string]string, fixes []fixset.Fix) ([]fixset.Fix, []fixset.Skip) {
	out := make([]fixset.Fix, 0, len(fixes))
	var skips []fixset.Skip
	for _, fix := range fixes {
		if len(fix.Files) > 0 || strings.TrimSpace(fix.SHA) == "" {
			out = append(out, fix)
			continue
		}
		root := roots[fix.Repo]
		if root == "" {
			skips = append(skips, skip(fix, "no checkout configured for repo "+fix.Repo))
			continue
		}
		materialized, reason := materializeFix(root, fix)
		if reason != "" {
			skips = append(skips, skip(fix, reason))
			continue
		}
		out = append(out, materialized)
	}
	return out, skips
}

// materializeFix reads one commit-only fix as file contents. It returns the
// fix with Files set, or a skip reason; nothing is staged and nothing in the
// checkout is touched.
func materializeFix(root string, fix fixset.Fix) (fixset.Fix, string) {
	sha := strings.TrimSpace(fix.SHA)
	if out, err := git(root, "cat-file", "-e", sha+"^{commit}"); err != nil {
		return fix, fmt.Sprintf("no commit recorded for this fix, so it cannot be built for comparison%s", gitHint(out))
	}
	changes, err := changedFiles(root, sha)
	if err != nil {
		return fix, fmt.Sprintf("cannot read commit %s: %s", shortSHA(sha), firstLine(err.Error()))
	}
	if len(changes) == 0 {
		return fix, fmt.Sprintf("commit %s is empty, so there is nothing to build", shortSHA(sha))
	}
	// No parent (a root commit): every file it touches is a creation.
	_, err = git(root, "rev-parse", "--verify", sha+"^")
	hasParent := err == nil

	var files []fixset.File
	for _, ch := range changes {
		switch ch.status {
		case 'A', 'M':
			theirs, err := gitBytes(root, "show", sha+":"+ch.path)
			if err != nil {
				return fix, fmt.Sprintf("cannot read %s from commit %s", ch.path, shortSHA(sha))
			}
			entry := fixset.File{Path: ch.path, Content: string(theirs)}
			if !hasParent {
				files = append(files, entry)
				continue
			}
			base, err := gitBytes(root, "show", sha+"^:"+ch.path)
			if err != nil {
				// Absent in the parent: the commit creates it.
				files = append(files, entry)
				continue
			}
			entry.BaseHash = Hash(base)
			files = append(files, entry)
		case 'D':
			return fix, fmt.Sprintf("%s deletes a file, which content grafts don't model — stays queued for a content redraft", ch.path)
		case 'R':
			return fix, fmt.Sprintf("rename %s, which content grafts don't model — stays queued for a content redraft", ch.path)
		default:
			return fix, fmt.Sprintf("%s changes a file in a way content grafts don't model — stays queued for a content redraft", ch.path)
		}
	}
	fix.Files = files
	return fix, ""
}

// change is one path a commit touches: status A(dded), M(odified),
// D(eleted), R(enamed), or anything else git reports.
type change struct {
	status byte
	path   string
}

// changedFiles lists what commit sha touches, renames detected. -m with
// --first-parent keeps merge commits meaningful (the branch's changes
// against its first parent); -z keeps odd paths parseable.
func changedFiles(root, sha string) ([]change, error) {
	raw, err := gitBytes(root, "diff-tree", "--no-commit-id", "--name-status", "-r", "-m", "--first-parent", "--root", "--find-renames", "-z", sha)
	if err != nil {
		return nil, err
	}
	// NUL-separated records alternating status, path: "M", "file",
	// "R100", "old", "new". A path can never hold a NUL, so the split
	// is exact no matter how odd the filename.
	fields := bytes.Split(raw, []byte{0})
	var out []change
	for i := 0; i < len(fields); {
		rec := fields[i]
		i++
		if len(rec) == 0 {
			continue
		}
		status := rec[0]
		if status == 'R' || status == 'C' {
			if i+1 >= len(fields) {
				break
			}
			old, newPath := string(fields[i]), string(fields[i+1])
			i += 2
			if old == "" || newPath == "" {
				continue
			}
			out = append(out, change{status: status, path: old + " -> " + newPath})
			continue
		}
		if i >= len(fields) {
			break
		}
		path := string(fields[i])
		i++
		if path == "" {
			continue
		}
		out = append(out, change{status: status, path: path})
	}
	return out, nil
}

// git runs git in root, returning combined output on failure for messages.
func git(root string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	if err := cmd.Run(); err != nil {
		return buf.String(), err
	}
	return buf.String(), nil
}

// gitBytes is git for output the caller keeps as bytes (file contents,
// NUL-separated lists) rather than text.
func gitBytes(root string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%s", firstLine(buf.String()))
	}
	return buf.Bytes(), nil
}

// gitHint keeps a failing git command's first line when it says something,
// so "no commit recorded" can carry the reason without dumping usage text.
func gitHint(out string) string {
	if line := firstLine(out); line != "" {
		return ": " + line
	}
	return ""
}

// shortSHA is the human prefix of a commit hash for messages.
func shortSHA(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

// firstLine is the first line of command output for messages.
func firstLine(s string) string {
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return strings.TrimSpace(s)
}
