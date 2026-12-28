package pages

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ricochet2200/glimmer/files"
)

// wireExplorerMutations attaches OnNewFile, OnNewFolder, OnRename, and
// OnDelete handlers to a FileExplorer. newFileBase is the base name used
// when creating new files (e.g. "untitled.glimmer.go" for the canvas
// explorer, "untitled" for the general files-page explorer). may refuses a
// path that nothing is to be written to.
func wireExplorerMutations(fe *files.FileExplorer, newFileBase string, may func(path string) error) {
	fe.NewFileBase = newFileBase
	fe.OnNewFile = func(parentDir, name string) error {
		if err := may(filepath.Join(parentDir, name)); err != nil {
			return err
		}
		f, err := os.Create(filepath.Join(parentDir, name))
		if err != nil {
			return err
		}
		return f.Close()
	}
	fe.OnNewFolder = func(parentDir, name string) error {
		if err := may(filepath.Join(parentDir, name)); err != nil {
			return err
		}
		return os.Mkdir(filepath.Join(parentDir, name), 0o755)
	}
	fe.OnRename = func(e files.FileEntry, newName string) error {
		newPath := filepath.Join(filepath.Dir(e.Path), newName)
		if err := may(newPath); err != nil {
			return err
		}
		if err := os.Rename(e.Path, newPath); err != nil {
			return err
		}
		// Renaming a .glimmer.go also renames its companion .go and rewrites
		// the derived receiver type in both, so the pair keeps compiling.
		return renamePairedGoFiles(e.Path, newPath)
	}
	// A .glimmer.go carries a hand-authored companion .go (its Build() lives
	// in the .glimmer.go, the rest of the type in the companion); deleting one
	// without the other leaves an orphan that fails to compile. Surface the
	// companion in the confirmation and remove it alongside.
	fe.DeleteExtras = func(es []files.FileEntry) []string {
		var extra []string
		for _, e := range es {
			if c, ok := existingCompanion(e.Path); ok {
				extra = append(extra, c)
			}
		}
		return extra
	}
	// Warn when the project still references a widget being deleted — deleting
	// it would leave dangling NewFoo() calls / catalog entries that break the
	// build (and the designer's ability to open referencing pages).
	fe.DeleteWarnings = func(es []files.FileEntry) []string {
		return projectReferenceWarnings(fe.RootPath, es)
	}
	fe.OnDelete = func(es []files.FileEntry) error {
		for _, e := range es {
			var err error
			if e.IsDir {
				err = os.RemoveAll(e.Path)
			} else {
				err = os.Remove(e.Path)
			}
			if err != nil {
				return err
			}
			if c, ok := existingCompanion(e.Path); ok {
				if err := os.Remove(c); err != nil {
					return err
				}
			}
		}
		return nil
	}
	// OnMove is the drag-and-drop relocation hook: each dragged entry is renamed
	// into destDir, keeping its basename. Wiring it is also what lets the
	// FileExplorer arm a drag at all (DragToMove is on by default). A move leaves
	// the basename unchanged, so a .glimmer.go's companion .go just travels
	// alongside with no receiver rewrite (unlike OnRename) — but the pair's
	// `package` clause is rewritten to the destination directory's package, so
	// dragging a file across design directories (pages/ → cards/) can't leave
	// the destination with two packages in one directory (a build break).
	fe.OnMove = func(es []files.FileEntry, destDir string) error {
		for _, e := range es {
			if err := may(filepath.Join(destDir, filepath.Base(e.Path))); err != nil {
				return err
			}
		}
		return moveExplorerEntries(es, destDir)
	}
}

// moveExplorerEntries relocates each entry into destDir, keeping basenames. A
// moved .glimmer.go carries its companion .go alongside, and every moved .go
// file is re-declared into the destination directory's package (a no-op for
// same-package moves). Moving a file onto an existing name is refused before
// anything moves, so a drop can neither clobber nor half-apply.
func moveExplorerEntries(es []files.FileEntry, destDir string) error {
	destPkg := movePackageForDir(destDir)
	for _, e := range es {
		newPath := filepath.Join(destDir, filepath.Base(e.Path))
		if _, err := os.Stat(newPath); err == nil {
			return &os.LinkError{Op: "move", Old: e.Path, New: newPath, Err: os.ErrExist}
		}
	}
	for _, e := range es {
		if e.IsDir {
			newPath := filepath.Join(destDir, filepath.Base(e.Path))
			if _, err := os.Stat(newPath); err == nil {
				continue // raced by an earlier entry in this batch; keep going
			}
			if err := os.Rename(e.Path, newPath); err != nil {
				return err
			}
			continue
		}
		newPath := filepath.Join(destDir, filepath.Base(e.Path))
		if _, err := os.Stat(newPath); err == nil {
			continue // already moved as another entry's companion; keep going
		}
		companion, hasCompanion := existingCompanion(e.Path)
		if err := os.Rename(e.Path, newPath); err != nil {
			return err
		}
		if strings.HasSuffix(newPath, ".go") {
			if err := rewritePackageClause(newPath, destPkg); err != nil {
				return err
			}
		}
		if hasCompanion {
			newCompanion := filepath.Join(destDir, filepath.Base(companion))
			if err := os.Rename(companion, newCompanion); err != nil {
				return err
			}
			if err := rewritePackageClause(newCompanion, destPkg); err != nil {
				return err
			}
		}
	}
	return nil
}

// movePackageForDir reports the Go package a file moved into dir must declare:
// the package dir's existing .go files already use, or — for an empty directory
// — the sanitized directory base name (mirroring gowrite's emit-time naming).
// Returns "" when neither yields a valid identifier; callers then leave moved
// files' clauses untouched rather than writing an invalid one.
func movePackageForDir(dir string) string {
	if entries, err := os.ReadDir(dir); err == nil {
		fset := token.NewFileSet()
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
				continue
			}
			if f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, parser.PackageClauseOnly); err == nil && f.Name != nil && isMoveGoIdent(f.Name.Name) {
				return f.Name.Name
			}
		}
	}
	base := strings.ReplaceAll(filepath.Base(dir), "-", "")
	base = strings.ReplaceAll(base, ".", "")
	if !isMoveGoIdent(base) {
		return ""
	}
	return base
}

// packageClauseRe matches a Go package clause at line start.
var packageClauseRe = regexp.MustCompile(`(?m)^package\s+[A-Za-z_][A-Za-z0-9_]*`)

// rewritePackageClause re-declares the file at path into pkg. A no-op when the
// path isn't a .go file, pkg is empty/invalid, or the file already declares pkg.
// Only the package clause line is touched; build tags, doc comments, imports,
// and the rest of the file are preserved byte-for-byte.
func rewritePackageClause(path, pkg string) error {
	if !strings.HasSuffix(path, ".go") || !isMoveGoIdent(pkg) {
		return nil
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	fset := token.NewFileSet()
	cur, err := parser.ParseFile(fset, path, src, parser.PackageClauseOnly)
	if err != nil {
		return err
	}
	if cur.Name == nil || cur.Name.Name == pkg {
		return nil
	}
	updated := packageClauseRe.ReplaceAllString(string(src), "package "+pkg)
	if updated == string(src) {
		return nil
	}
	return os.WriteFile(path, []byte(updated), 0o644)
}

// isMoveGoIdent reports whether s is a valid Go identifier for a package clause.
func isMoveGoIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		ok := r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (i > 0 && r >= '0' && r <= '9')
		if !ok {
			return false
		}
	}
	return true
}

// existingCompanion returns the hand-authored companion .go path for a
// .glimmer.go file when that companion exists on disk, and ok=false for any
// other path or when no companion is present.
func existingCompanion(glimmerPath string) (string, bool) {
	if !strings.HasSuffix(glimmerPath, docExt) {
		return "", false
	}
	companion := strings.TrimSuffix(glimmerPath, docExt) + ".go"
	if _, err := os.Stat(companion); err != nil {
		return "", false
	}
	return companion, true
}
