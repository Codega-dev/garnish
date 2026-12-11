package pages

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/fixset"
	"example.com/garnish/app/glimmervariantsrc"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/review"
	"example.com/garnish/app/sourcetrip"
)

// Pair source resolution: a component path names a widget; the before side
// renders its declarative source off disk (always pre-fix — grafts live
// outside the tree), and the after side renders that source with the
// ticket's fix files overlaid. Anything without a declarative source
// falls back to the catalog-default constructor, which is exact in
// checkout builds and post-fix in graft builds.

var (
	garnishRootOnce sync.Once
	garnishRootDir  string
	garnishRootErr  error
)

// garnishRoot returns the on-disk directory of the garnish module, the
// same way glimmervariantsrc locates the glimmer module. It fails where
// no source checkout is reachable (an installed binary with no tree),
// and every caller treats that as "no declarative source", never an
// error.
func garnishRoot() (string, error) {
	garnishRootOnce.Do(func() {
		out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "example.com/garnish").Output()
		if err != nil {
			garnishRootErr = fmt.Errorf("locate example.com/garnish: %w", err)
			return
		}
		dir := strings.TrimSpace(string(out))
		if dir == "" {
			garnishRootErr = fmt.Errorf("example.com/garnish resolved to an empty dir")
			return
		}
		garnishRootDir = dir
	})
	return garnishRootDir, garnishRootErr
}

// resolveComponentFile maps a component path ("garnish/widgets/font_card",
// "glimmer/inputs/spacer") to its declarative .glimmer.go source on disk,
// discovering both module checkouts. A missing file is an ordinary miss,
// not an error.
func resolveComponentFile(component string) (string, bool) {
	garnish, _ := garnishRoot()
	glimmer, _ := glimmervariantsrc.GlimmerRoot()
	return resolveComponentFileIn(garnish, glimmer, component)
}

// resolveComponentFileIn is resolveComponentFile with explicit roots, so
// tests substitute fixture trees for module checkouts.
func resolveComponentFileIn(garnishRoot, glimmerRoot, component string) (string, bool) {
	name, ok := review.ComponentWidget(component)
	if !ok {
		return "", false
	}
	if rel, hit := projectwidgets.BuilderSourcePaths[name]; hit && strings.HasSuffix(rel, ".glimmer.go") {
		if garnishRoot != "" {
			if abs := filepath.Join(garnishRoot, filepath.FromSlash(rel)); isFile(abs) {
				return abs, true
			}
		}
	}
	if glimmerRoot != "" {
		trimmed := strings.ReplaceAll(component, "\\", "/")
		for _, candidate := range []string{
			strings.TrimPrefix(trimmed, "glimmer/") + ".glimmer.go",
			trimmed + ".glimmer.go",
		} {
			if abs := filepath.Join(glimmerRoot, filepath.FromSlash(candidate)); isFile(abs) {
				return abs, true
			}
		}
	}
	return "", false
}

func isFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

// overlayFix applies the ticket's fix files onto one declarative source:
// the fix file whose path names the same file wins, and its content
// replaces the disk content. Anything else — no fix, no matching file,
// empty content — is an ordinary miss.
func overlayFix(baseAbs string, fix fixset.Fix) ([]byte, bool) {
	base := filepath.ToSlash(baseAbs)
	for _, f := range fix.Files {
		fp := strings.TrimPrefix(filepath.ToSlash(f.Path), "/")
		if fp == "" || f.Content == "" {
			continue
		}
		if strings.HasSuffix(base, "/"+fp) {
			return []byte(f.Content), true
		}
		// Worktrees check out the repo under a different directory name
		// (garnish-plan-plan31 vs garnish), so the fix path's leading repo
		// segment never matches the on-disk prefix. Fall back to the path
		// past the repo name — the in-repo tail is what identifies the file.
		if i := strings.Index(fp, "/"); i >= 0 {
			if tail := fp[i+1:]; tail != "" && strings.HasSuffix(base, "/"+tail) {
				return []byte(f.Content), true
			}
		}
	}
	return nil, false
}

// parseStaged parses declarative source the way the roundtrip gate does,
// reporting what it skipped. A non-empty drops list with a nil error is
// exactly the case that must never stage silently: the file compiles and
// renders, and the renderer would show something the fix did not mean.
func parseStaged(reg *catalog.Registry, filename string, src []byte) (*models.Document, []sourcetrip.Drop, error) {
	return goread.ParseSourceWithDrops(filename, src, reg)
}

// dropReport renders skipped statements for a note or a log line: shape,
// reason, and source position each.
func dropReport(drops []sourcetrip.Drop) string {
	parts := make([]string, 0, len(drops))
	for _, d := range drops {
		parts = append(parts, fmt.Sprintf("%s [%s] at %s", d.Stmt, d.Reason, d.Pos))
	}
	return strings.Join(parts, "; ")
}
