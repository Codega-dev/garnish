package mutantoverlay

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"example.com/garnish/app/bugfeed"
)

// marker is the provenance line every staged mutant file carries (emitted
// by the generator). Revert removes only files carrying it — a hand-written
// file that happens to share the path is never deleted.
const marker = "is a REVIEW MUTANT"

// Stage writes the ticket's mutant source next to its base file, after
// verifying the base still holds what the ticket was derived from. A
// moved base or a missing payload is a refusal with a reason, matching the
// fixgraft discipline of never forcing content onto drifted files.
func Stage(root string, m bugfeed.Mutant) error {
	if m.MutantSrc == "" || m.MutantFile == "" {
		return fmt.Errorf("ticket %q carries no mutant payload yet (mci backfill pending)", m.Title)
	}
	if err := checkInside(root, m.MutantFile); err != nil {
		return err
	}
	if !strings.HasSuffix(m.MutantFile, ".go") || !isMutantName(filepath.Base(filepath.Clean(m.MutantFile))) {
		return fmt.Errorf("refusing to stage %s: not a mutant-named .go file", m.MutantFile)
	}
	baseRel := mutantBaseFile(m)
	if err := checkInside(root, baseRel); err != nil {
		return err
	}
	base, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(baseRel)))
	if err != nil {
		return fmt.Errorf("reading base file %s: %w", baseRel, err)
	}
	if m.BaseHash != "" && hashContent(base) != m.BaseHash {
		return fmt.Errorf("base file %s moved since the ticket was filed (want %s) — mci rebase pending", baseRel, shortHash(m.BaseHash))
	}
	dst := filepath.Join(root, filepath.FromSlash(m.MutantFile))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(dst, []byte(m.MutantSrc), 0o644); err != nil {
		return fmt.Errorf("writing mutant file: %w", err)
	}
	return nil
}

// Revert removes a staged mutant file. It refuses when the file on disk is
// not a staged mutant (missing marker) — deleting a hand-written file that
// happens to share the path would be data loss.
func Revert(root string, m bugfeed.Mutant) error {
	if m.MutantFile == "" {
		return fmt.Errorf("ticket %q names no mutant file", m.Title)
	}
	if err := checkInside(root, m.MutantFile); err != nil {
		return err
	}
	if !strings.HasSuffix(m.MutantFile, ".go") || !isMutantName(filepath.Base(filepath.Clean(m.MutantFile))) {
		return fmt.Errorf("refusing to remove %s: not a mutant-named .go file", m.MutantFile)
	}
	dst := filepath.Join(root, filepath.FromSlash(m.MutantFile))
	raw, err := os.ReadFile(dst)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // already gone
		}
		return err
	}
	if !strings.Contains(string(raw), marker) {
		return fmt.Errorf("refusing to remove %s: not a staged mutant file", m.MutantFile)
	}
	return os.Remove(dst)
}

// Present lists the mutant files currently staged in root: *_mut.go files
// carrying the marker. It is what the Review page shows as active previews.
func Present(root string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	var walk func(dir string) error
	walk = func(dir string) error {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, e := range entries {
			p := filepath.Join(dir, e.Name())
			if e.IsDir() {
				if e.Name() == "testdata" || e.Name() == ".git" {
					continue
				}
				if err := walk(p); err != nil {
					return err
				}
				continue
			}
			if !strings.HasSuffix(e.Name(), ".go") || !isMutantName(e.Name()) {
				continue
			}
			raw, err := os.ReadFile(p)
			if err != nil || !strings.Contains(string(raw), marker) {
				continue
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				continue
			}
			rel = filepath.ToSlash(rel)
			if !seen[rel] {
				seen[rel] = true
				out = append(out, rel)
			}
		}
		return nil
	}
	if err := walk(root); err != nil {
		return nil, err
	}
	return out, nil
}

// mutantBaseFile recovers the base file from the mutant path:
// glimmer/inputs/switch_mut_focusmissing.go sits beside switch.go. The
// ticket's Path already names the base file directly and wins when set.
func mutantBaseFile(m bugfeed.Mutant) string {
	if m.Path != "" {
		return m.Path
	}
	dir, base := filepath.Split(m.MutantFile)
	if i := strings.Index(base, "_mut"); i >= 0 {
		return filepath.ToSlash(filepath.Join(dir, base[:i]+".go"))
	}
	return m.MutantFile
}

// isMutantName mirrors the conformance skip: <widget>_mut.go or
// <widget>_mut_<op>.go.
func isMutantName(name string) bool {
	base := strings.TrimSuffix(name, ".go")
	return strings.HasSuffix(base, "_mut") || strings.Contains(base, "_mut_")
}

// checkInside refuses a path that is absolute or leaves root after Clean.
func checkInside(root, p string) error {
	if filepath.IsAbs(p) || filepath.IsAbs(filepath.FromSlash(p)) {
		return fmt.Errorf("refusing path %s: absolute paths are outside the checkout", p)
	}
	clean := filepath.Clean(filepath.FromSlash(p))
	rel, err := filepath.Rel(root, filepath.Join(root, clean))
	if err != nil {
		return fmt.Errorf("refusing path %s: %w", p, err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("refusing path %s: leaves the checkout root", p)
	}
	return nil
}

const hashPrefix = "sha256:"

func hashContent(content []byte) string {
	sum := sha256.Sum256(content)
	return hashPrefix + hex.EncodeToString(sum[:])
}

func shortHash(h string) string {
	if len(h) > 19 {
		return h[:19] + "…"
	}
	return h
}
