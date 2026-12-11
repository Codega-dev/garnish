package pages

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/garnishemit"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/models/modelemit"
	"example.com/garnish/app/models/modelread"
	"example.com/garnish/app/models/variantio"
	"example.com/garnish/app/models/windowconfig"
)

// docExt is the canonical extension for garnish-managed source files.
const docExt = ".glimmer.go"

// modelsDir is the project-relative directory holding code-generated
// table model files. Tables in the UML diagram round-trip through these
// files via internal/project/modelemit and modelread.
const modelsDir = "models"

func hasGoExt(path string) bool { return strings.HasSuffix(path, docExt) }

// openDoc loads a project document from path. .glimmer.go files are parsed
// through goread; legacy garnish files go through garnishemit. The disk
// schema in <projectDir>/models/ wins over whatever Tables the project file
// carried.
func openDoc(path string, reg *catalog.Registry) (*models.Document, error) {
	var (
		doc *models.Document
		err error
	)
	if hasGoExt(path) {
		doc, err = goread.Parse(path, reg)
	} else {
		doc, err = garnishemit.LoadFile(path)
	}
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(filepath.Dir(path), modelsDir)
	tables, _, lerr := modelread.LoadAll(dir)
	if lerr == nil && len(tables) > 0 {
		doc.Tables = mergeTablesByName(doc.Tables, tables)
	}
	loadProjectVariants(filepath.Dir(path), doc)
	// Captured sample snapshots were cut from the unified Configure data
	// dialog (design configure-data-unified round 3): the canvas draws the
	// widget's own Preview() offline instead. Existing layouts carrying
	// snapshots are fixed on open — read-size-discard, never a refusal.
	dropSampleSnapshots(doc)
	return doc, nil
}

// projectOwner tags variants owned by a project's own files: the file-level
// variant model records every variant under its file owner, so a project
// switch unregisters only the previous project's set (never another owner's,
// e.g. an mci plugin's). Single-window designer, so a package var is
// sufficient session state.
func projectOwner(projectDir string) string { return "project:" + projectDir }

// loadedVariantsDir tracks the project whose file-level variants are currently
// registered in the (process-global) catalog. Single-window designer, so a
// package var is sufficient session state.
var loadedVariantsDir string

// loadProjectVariants makes the catalog registry reflect projectDir's variants:
// on a project switch it unregisters only the prior project's owner set, then
// reads the project-wide variants file (if present) and registers each under
// this project's owner tag. Malformed or stale entries are skipped (they must
// not break project open). It also mirrors them onto doc.Variants for callers
// that still read it. The live catalog registry — not doc.Variants — is the
// authoritative source the tab edits and the saver persists (so multiple tabs
// of one project stay consistent).
func loadProjectVariants(projectDir string, doc *models.Document) {
	if projectDir != loadedVariantsDir {
		if loadedVariantsDir != "" {
			catalog.UnregisterOwner(projectOwner(loadedVariantsDir))
		}
		loadedVariantsDir = projectDir
	}
	src, err := os.ReadFile(filepath.Join(projectDir, variantio.FileName))
	if err != nil {
		return
	}
	variants, err := variantio.Parse(variantio.FileName, src)
	if err != nil {
		return
	}
	owner := projectOwner(projectDir)
	for i := range variants {
		if variants[i].Owner == "" {
			variants[i].Owner = owner
		}
	}
	doc.Variants = variants
	_ = variantio.RegisterAll(variants)
}

// saveDoc writes doc to path (.glimmer.go via gowrite, other extensions
// via garnishemit), then emits the per-Table models/<name>.go files for
// garnish's own widget binding. Codegen errors are swallowed: a partial
// output is still useful to the user.
//
// It deliberately does NOT write the schema/*.dsl bundle: the schema is the
// omni server's source of truth, edited through the UML page's draft overlay
// (which curates schema/ as a delta and applies via /schema/apply). The old
// codegen-migrate dump that wholesale-rewrote schema/ from a hardcoded preamble
// is gone — it clobbered the curated delta and resurrected stale framework files.
func saveDoc(path string, doc *models.Document, reg *catalog.Registry) error {
	if hasGoExt(path) {
		if err := gowrite.Save(path, doc, reg); err != nil {
			return err
		}
		_ = gowrite.CleanImports(path)
	} else {
		if err := garnishemit.SaveFile(path, doc); err != nil {
			return err
		}
	}
	projectDir := filepath.Dir(path)
	_, _ = modelemit.SaveAll(filepath.Join(projectDir, modelsDir), doc)
	if hasGoExt(path) {
		if err := saveProjectVariants(projectDir, gowrite.PackageNameFor(path)); err != nil {
			return fmt.Errorf("page saved, but its variants file was not written: %w", err)
		}
	}
	// A saved MainWidget root rewires a scaffold-shaped cmd/*/main.go to
	// the configs/window.json loader, so Window-row edits apply to the
	// built app. Gated on the file's existence (the user opted into window
	// config) and idempotent (a rewired main no longer matches the shape).
	if hasGoExt(path) && doc != nil && doc.Root.Type == "MainWidget" {
		if root := projectRootForDoc(path); root != "" {
			if _, err := os.Stat(windowconfig.Path(root)); err == nil {
				_, _ = PatchProjectMainGo(root)
			}
		}
	}
	return nil
}

// projectRootForDoc reports the project root for a page file path: the
// parent of a pages/ directory, or "" when the file lives elsewhere.
func projectRootForDoc(path string) string {
	dir := filepath.Dir(path)
	if filepath.Base(dir) != "pages" {
		return ""
	}
	return filepath.Dir(dir)
}

// saveProjectVariants writes (or removes) the project-wide variants file from
// the live catalog registry's variants owned by this project — the
// authoritative, cross-tab-consistent set (not any single tab's stale
// doc.Variants copy, and never another owner's, e.g. a plugin's). The file
// lives in the same package as the page files so its init() registers the
// variants in a built app; an empty set removes any stale file rather than
// leaving a dead init().
//
// The returned error is a refused variants file (variantio.WriteFile: it
// would not compile in its package, so nothing was written); the page file
// itself is already saved by then.
func saveProjectVariants(projectDir, packageName string) error {
	// Persist this project's set: its tagged variants plus untagged customs
	// authored in-session (e.g. Variants-tab duplicates, which clear Owner).
	// Other owners' files (plugins) and built-ins are never claimed here.
	owned := catalog.OwnerVariants(projectOwner(projectDir))
	for _, v := range catalog.CustomVariants() {
		if v.Owner == "" {
			owned = append(owned, v)
		}
	}
	// WriteFile keeps only this package's own variants (a glimmer package
	// never receives another package's — see variantio.FilterForPackage),
	// refuses a file that would not compile there (leaving any prior file
	// untouched), and removes a stale file when the set is empty.
	importPath := models.PackageImportPath(filepath.Join(projectDir, variantio.FileName))
	if importPath == "" {
		// No go.mod above the project (legacy folder, preview temp dir): no
		// package to build the file in, so emit filtered but unchecked.
		path := filepath.Join(projectDir, variantio.FileName)
		if len(variantio.FilterForPackage(packageName, owned)) == 0 {
			_ = os.Remove(path)
			return nil
		}
		src, err := variantio.EmitChecked(packageName, owned)
		if err != nil {
			return err
		}
		_ = os.WriteFile(path, src, 0o644)
		return nil
	}
	return variantio.WriteFile(projectDir, variantio.FileName, packageName, importPath, owned)
}

// renameInCompanionGoFile updates a hand-authored companion .go file when a
// widget ID is renamed in the designer. glimmerPath is the .glimmer.go path;
// the companion is the matching .go file. Two substitutions are made:
//
//   - String literals:  "old-id" → "new-id"
//   - Go variable names: old_id → new_id  (hyphens converted to underscores,
//     matched at word boundaries so partial names are not touched)
//
// Returns nil if the companion file doesn't exist or contains neither pattern.
func renameInCompanionGoFile(glimmerPath, oldID, newID string) error {
	companion := strings.TrimSuffix(glimmerPath, ".glimmer.go") + ".go"
	src, err := os.ReadFile(companion)
	if err != nil {
		return nil // companion absent — not an error
	}
	content := string(src)
	updated := content

	// Replace exact string literals.
	updated = strings.ReplaceAll(updated, `"`+oldID+`"`, `"`+newID+`"`)

	// Replace Go variable names derived from the ID (hyphens → underscores).
	oldVar := strings.ReplaceAll(oldID, "-", "_")
	newVar := strings.ReplaceAll(newID, "-", "_")
	if oldVar != oldID || oldVar != newVar {
		re := regexp.MustCompile(`\b` + regexp.QuoteMeta(oldVar) + `\b`)
		updated = re.ReplaceAllString(updated, newVar)
	}

	if updated == content {
		return nil
	}
	return os.WriteFile(companion, []byte(updated), 0o644)
}

// renamePairedGoFiles handles the file-system side effects of renaming a
// .glimmer.go file in the designer. The receiver type name is derived from
// the file stem (models.DeriveReceiverTypeName), so a rename also changes the
// type, and the hand-authored companion .go is named after the same stem.
// This:
//
//   - renames the companion oldStem.go → newStem.go (if it exists), and
//   - rewrites the old type name → new type name in both the renamed
//     .glimmer.go and the renamed companion, so the pair keeps compiling.
//
// Scope is the two paired files only — references to the type elsewhere in
// the project are not touched. No-ops when oldPath/newPath aren't .glimmer.go
// paths. Call after the .glimmer.go itself has been moved to newPath.
func renamePairedGoFiles(oldPath, newPath string) error {
	if !strings.HasSuffix(oldPath, docExt) || !strings.HasSuffix(newPath, docExt) {
		return nil
	}
	oldType := models.DeriveReceiverTypeName(oldPath)
	newType := models.DeriveReceiverTypeName(newPath)

	// Rewrite the type in the just-moved .glimmer.go (Build()'s receiver).
	if err := rewriteTypeName(newPath, oldType, newType); err != nil {
		return err
	}

	// Move and rewrite the companion .go, if one exists.
	oldCompanion := strings.TrimSuffix(oldPath, docExt) + ".go"
	if _, err := os.Stat(oldCompanion); err != nil {
		return nil // no companion — nothing more to do
	}
	newCompanion := strings.TrimSuffix(newPath, docExt) + ".go"
	if oldCompanion != newCompanion {
		if err := os.Rename(oldCompanion, newCompanion); err != nil {
			return err
		}
	}
	return rewriteTypeName(newCompanion, oldType, newType)
}

// rewriteTypeName replaces whole-word occurrences of oldType with newType in
// the file at path. The word boundaries keep TypeFoo from matching Type. A
// no-op when oldType == newType or the type doesn't appear.
func rewriteTypeName(path, oldType, newType string) error {
	if oldType == newType || oldType == "" {
		return nil
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	re := regexp.MustCompile(`\b` + regexp.QuoteMeta(oldType) + `\b`)
	updated := re.ReplaceAllString(string(src), newType)
	if updated == string(src) {
		return nil
	}
	return os.WriteFile(path, []byte(updated), 0o644)
}

// mergeTablesByName produces a Tables slice that keeps positions/IDs from
// inMem (the project file's saved positions) but overwrites schema from
// onDisk (the models/ source-of-truth). Tables present only on disk are
// appended with default positions; tables present only in inMem are kept
// as-is so they get written to models/ on next save.
func mergeTablesByName(inMem, onDisk []models.Table) []models.Table {
	memByName := map[string]int{}
	for i, t := range inMem {
		memByName[t.Name] = i
	}
	out := append([]models.Table(nil), inMem...)
	for _, d := range onDisk {
		if i, ok := memByName[d.Name]; ok {
			out[i].Fields = d.Fields
			continue
		}
		out = append(out, d)
	}
	return out
}

// dropSampleSnapshots clears every captured sample snapshot on doc's
// datasets — Dataset.SampleRows plus the nested Edge and UMLEdges snapshots.
// It returns the total rows dropped: read the size, then discard. Stamping
// paths already no-op on empty snapshots (the canvas draws Preview()), so
// an old layout opens clean and saves clean without refusing.
func dropSampleSnapshots(doc *models.Document) int {
	if doc == nil {
		return 0
	}
	dropped := 0
	for i := range doc.Datasets {
		ds := &doc.Datasets[i]
		dropped += len(ds.SampleRows)
		ds.SampleRows = nil
		if ds.Edge != nil {
			dropped += len(ds.Edge.SampleRows)
			ds.Edge.SampleRows = nil
		}
		if ds.UMLEdges != nil {
			dropped += len(ds.UMLEdges.SampleRows)
			ds.UMLEdges.SampleRows = nil
		}
	}
	return dropped
}
