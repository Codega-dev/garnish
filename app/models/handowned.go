package models

import (
	"go/ast"
	"strings"
)

// GeneratedBindMarker is the phrase every generated data-section method
// (bindData, bindRecords, bindConditions) carries in its doc comment. A method
// of one of those names without it is hand-written: the designer does not own
// it, so a save must keep it — and the Build() call into it — as authored.
const GeneratedBindMarker = "re-generated on every save"

// BindMethodNames are the data-section methods the emitter generates.
var BindMethodNames = []string{"bindData", "bindRecords", "bindConditions"}

// IsBindMethod reports whether name is one of the generated data-section
// method names.
func IsBindMethod(name string) bool {
	for _, n := range BindMethodNames {
		if n == name {
			return true
		}
	}
	return false
}

// BindMethodOwnership classifies the data-section methods file declares:
// generated ones carry the marker (the emitter regenerates them, and their
// Build() call, on every save); hand-owned ones do not (the designer keeps
// them, and their dataset vars, verbatim). A method of the same name declared
// in a sibling file appears in neither set.
func BindMethodOwnership(file *ast.File) (generated, handOwned map[string]bool) {
	generated, handOwned = map[string]bool{}, map[string]bool{}
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv == nil || fn.Name == nil || !IsBindMethod(fn.Name.Name) {
			continue
		}
		if fn.Doc != nil && strings.Contains(fn.Doc.Text(), GeneratedBindMarker) {
			generated[fn.Name.Name] = true
		} else {
			handOwned[fn.Name.Name] = true
		}
	}
	return generated, handOwned
}
