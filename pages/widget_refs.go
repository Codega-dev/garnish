package pages

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/files"
)

// projectReferenceWarnings scans the project rooted at root for places that
// still reference any .glimmer.go widget in sel, and returns one human-readable
// warning line per referencing file (sorted). Empty when nothing references the
// selection — or when root is empty.
//
// A widget is "referenced" by another file when that file mentions the widget's
// constructor (NewFoo(), how a parent page embeds it), its pointer type (*Foo,
// e.g. a type switch), or any of the node-id string literals the widget's own
// source defines (the designer's cross-file wiring addresses widgets by id).
// The match is deliberately broad: it drives a warning, not a refusal, so a
// false positive only over-warns. Files being deleted in the same batch (and
// their companions) are skipped so a widget never flags itself.
func projectReferenceWarnings(root string, sel []files.FileEntry) []string {
	if root == "" {
		return nil
	}
	targets, deleting := deletionTargets(sel)
	if len(targets) == 0 {
		return nil
	}

	refFiles := map[string]bool{}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "vendor", "node_modules":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || deleting[filepath.Clean(p)] {
			return nil
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		content := string(src)
		for _, t := range targets {
			if t.referencedBy(content) {
				if rel, err := filepath.Rel(root, p); err == nil {
					refFiles[filepath.ToSlash(rel)] = true
				}
				break
			}
		}
		return nil
	})
	if len(refFiles) == 0 {
		return nil
	}
	out := make([]string, 0, len(refFiles))
	for f := range refFiles {
		out = append(out, f)
	}
	sort.Strings(out)
	for i, f := range out {
		out[i] = "Still referenced by " + f
	}
	return out
}

// deleteTarget is one widget about to be removed, with the tokens that signal
// a reference to it elsewhere.
type deleteTarget struct {
	ctor    string         // "NewFoo("
	ptrType *regexp.Regexp // \*Foo\b
	idLits  []string       // `"foo-bar"` quoted node ids
}

func (t deleteTarget) referencedBy(content string) bool {
	if strings.Contains(content, t.ctor) {
		return true
	}
	if t.ptrType.MatchString(content) {
		return true
	}
	for _, lit := range t.idLits {
		if strings.Contains(content, lit) {
			return true
		}
	}
	return false
}

// deletionTargets builds a deleteTarget per .glimmer.go in sel and the set of
// absolute paths being removed (each file plus its companion .go), so the
// reference scan can skip them.
func deletionTargets(sel []files.FileEntry) ([]deleteTarget, map[string]bool) {
	deleting := map[string]bool{}
	var targets []deleteTarget
	for _, e := range sel {
		if e.IsDir || !strings.HasSuffix(e.Path, docExt) {
			continue
		}
		deleting[filepath.Clean(e.Path)] = true
		if c, ok := existingCompanion(e.Path); ok {
			deleting[filepath.Clean(c)] = true
		}
		typeName := models.DeriveReceiverTypeName(e.Path)
		if typeName == "" || typeName == "Root" {
			continue
		}
		ids := extractWidgetIDs(e.Path)
		lits := make([]string, len(ids))
		for i, id := range ids {
			lits[i] = `"` + id + `"`
		}
		targets = append(targets, deleteTarget{
			ctor:    "New" + typeName + "(",
			ptrType: regexp.MustCompile(`\*` + regexp.QuoteMeta(typeName) + `\b`),
			idLits:  lits,
		})
	}
	return targets, deleting
}

// ctorIDRe captures the first string-literal argument of a New…() constructor
// call — the convention every glimmer widget follows for its node id.
var ctorIDRe = regexp.MustCompile(`New\w*\(\s*"([a-zA-Z_][\w-]*)"`)

// extractWidgetIDs returns the node ids a .glimmer.go widget defines, read from
// both the .glimmer.go (Build()'s children) and its companion .go (the root id
// set in the constructor). Deduplicated; order is not significant.
func extractWidgetIDs(glimmerPath string) []string {
	seen := map[string]bool{}
	var ids []string
	collect := func(path string) {
		src, err := os.ReadFile(path)
		if err != nil {
			return
		}
		for _, m := range ctorIDRe.FindAllStringSubmatch(string(src), -1) {
			if id := m[1]; !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	collect(glimmerPath)
	if c, ok := existingCompanion(glimmerPath); ok {
		collect(c)
	}
	return ids
}
