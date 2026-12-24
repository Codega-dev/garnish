package templateseeds

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// DirName is the folder under the project root holding template seeds.
const DirName = "template-seeds"

// SeedFileName is the file in each template subdirectory holding the seed.
const SeedFileName = "seed.json"

// SeedTicket is one ticket in a template seed: the epic (Parent == "") or
// a task at any depth. Key is the template-local identity remapped to new
// ticket IDs on clone; Parent names the direct parent's Key. Question is
// the read-only prompt rendered above the answer inputs, Owner the template
// owner who may approve or edit it, KB the knowledge-base slug rendered as
// a wiki link.
type SeedTicket struct {
	Key      string `json:"key"`
	Parent   string `json:"parent"`
	Title    string `json:"title"`
	Question string `json:"question,omitempty"`
	Owner    string `json:"owner,omitempty"`
	KB       string `json:"kb,omitempty"`
}

// Seed is one process template: the whole epic hierarchy as a flat array
// in display order. Flat (not nested) so a Tree binds it with
// hierarchy: parentId directly, save-back is an index write, and clone
// order is the array order constrained parents-first.
type Seed []SeedTicket

// Validate reports whether s is a single rooted hierarchy with unique,
// well-formed keys and resolvable parents. The seed cycle check stays —
// the server now also rejects cycles on reparent, but seeds must fail
// before any row is written.
func (s Seed) Validate() error {
	if len(s) == 0 {
		return fmt.Errorf("templateseeds: seed has no tickets")
	}
	byKey := make(map[string]int, len(s))
	roots := 0
	for i, t := range s {
		if !validKey(t.Key) {
			return fmt.Errorf("templateseeds: ticket %d has invalid key %q", i, t.Key)
		}
		if _, dup := byKey[t.Key]; dup {
			return fmt.Errorf("templateseeds: duplicate key %q", t.Key)
		}
		byKey[t.Key] = i
		if t.Title == "" {
			return fmt.Errorf("templateseeds: ticket %q has no title", t.Key)
		}
		if t.Parent == "" {
			roots++
		}
	}
	if roots != 1 {
		return fmt.Errorf("templateseeds: seed has %d roots, want exactly 1 epic", roots)
	}
	for _, t := range s {
		if t.Parent == "" {
			continue
		}
		if t.Parent == t.Key {
			return fmt.Errorf("templateseeds: ticket %q is its own parent", t.Key)
		}
		if _, ok := byKey[t.Parent]; !ok {
			return fmt.Errorf("templateseeds: ticket %q names unknown parent %q", t.Key, t.Parent)
		}
	}
	// Each node has at most one parent, so a cycle is a parent chain that
	// revisits a key.
	for _, t := range s {
		seen := map[string]bool{t.Key: true}
		for p := t.Parent; p != ""; {
			if seen[p] {
				return fmt.Errorf("templateseeds: cycle through %q", p)
			}
			seen[p] = true
			p = s[byKey[p]].Parent
		}
	}
	return nil
}

// CreateOrder returns a copy of s with parents before children, stable in
// array order within the same depth. Cloning in this order lets the ltree
// path auto-compute at create time without ever reparenting.
func (s Seed) CreateOrder() ([]SeedTicket, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	done := map[string]bool{}
	out := make([]SeedTicket, 0, len(s))
	rest := append([]SeedTicket(nil), s...)
	for len(rest) > 0 {
		progress := false
		kept := rest[:0]
		for _, t := range rest {
			if t.Parent == "" || done[t.Parent] {
				out = append(out, t)
				done[t.Key] = true
				progress = true
			} else {
				kept = append(kept, t)
			}
		}
		rest = kept
		if !progress {
			return nil, fmt.Errorf("templateseeds: cannot order seed (cycle)")
		}
	}
	return out, nil
}

// SeedPath returns the seed.json path for slug under projectDir.
func SeedPath(projectDir, slug string) string {
	return filepath.Join(projectDir, DirName, slug, SeedFileName)
}

// Load reads and validates the seed for slug.
func Load(projectDir, slug string) (Seed, error) {
	if !validSlug(slug) {
		return nil, fmt.Errorf("templateseeds: invalid slug %q", slug)
	}
	raw, err := os.ReadFile(SeedPath(projectDir, slug))
	if err != nil {
		return nil, fmt.Errorf("templateseeds: load %q: %w", slug, err)
	}
	var s Seed
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("templateseeds: parse %q: %w", slug, err)
	}
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return s, nil
}

// Save validates s and writes it atomically (temp file plus rename, so a
// failed write never leaves a half-written seed behind).
func Save(projectDir, slug string, s Seed) error {
	if !validSlug(slug) {
		return fmt.Errorf("templateseeds: invalid slug %q", slug)
	}
	if err := s.Validate(); err != nil {
		return err
	}
	dir := filepath.Join(projectDir, DirName, slug)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("templateseeds: mkdir %q: %w", slug, err)
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("templateseeds: encode %q: %w", slug, err)
	}
	raw = append(raw, '\n')
	tmp, err := os.CreateTemp(dir, "seed-*.json")
	if err != nil {
		return fmt.Errorf("templateseeds: temp %q: %w", slug, err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return fmt.Errorf("templateseeds: write %q: %w", slug, err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("templateseeds: close %q: %w", slug, err)
	}
	if err := os.Rename(tmpName, SeedPath(projectDir, slug)); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("templateseeds: replace %q: %w", slug, err)
	}
	return nil
}

// List returns the sorted slugs under the project's template-seeds folder.
// Subdirectories without a readable, valid seed.json are omitted from the
// slugs and reported in rejected, so one bad template never hides the rest.
// A missing folder, or a platform without a file system (the browser build),
// means no templates and nothing rejected.
func List(projectDir string) (slugs []string, rejected map[string]string) {
	return list(projectDir, os.Stat)
}

// list is List with the folder lookup passed in, so a test can fail it the
// way the browser does. The lookup comes before the read because only it
// identifies the browser: Stat fails there with ENOSYS, which matches
// errors.ErrUnsupported, but ReadDir fails with a plain text error about
// O_DIRECTORY, which matches nothing.
func list(projectDir string, stat func(string) (os.FileInfo, error)) (slugs []string, rejected map[string]string) {
	rejected = map[string]string{}
	dir := filepath.Join(projectDir, DirName)
	if _, err := stat(dir); os.IsNotExist(err) || errors.Is(err, errors.ErrUnsupported) {
		return nil, rejected
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		rejected[""] = "unreadable dir: " + err.Error()
		return nil, rejected
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		slug := e.Name()
		if !validSlug(slug) {
			rejected[slug] = "invalid slug"
			continue
		}
		if _, err := Load(projectDir, slug); err != nil {
			rejected[slug] = err.Error()
			continue
		}
		slugs = append(slugs, slug)
	}
	sort.Strings(slugs)
	return slugs, rejected
}

// validSlug accepts path-safe directory names: no separators, no dot-dot.
func validSlug(s string) bool {
	if s == "" || s == "." || s == ".." {
		return false
	}
	if strings.ContainsAny(s, `/\`) {
		return false
	}
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

// validKey accepts template-local ticket keys; they double as future
// sidecar file stems, so they stay filename-safe.
func validKey(s string) bool {
	return validSlug(s)
}
