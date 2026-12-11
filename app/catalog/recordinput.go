package catalog

import "sync"

// A glimmer widget declares its bindable scalar inline, in its catalog entry's
// Inputs. A garnish (project) widget has no such entry to author: its catalog
// record is synthesised from the generated Builders table, which knows only the
// widget's name. Without a declaration hook, a project widget could never be a
// record field — the inspector's "Bind field" combo renders only for a node
// whose entry carries an Input, so a custom widget silently offered nothing.
//
// DeclareRecordInput is that hook. A widget calls it from its own file's init,
// beside the widget it describes, and projectwidgets folds the declaration into
// the synthesised entry:
//
//	func init() {
//	    catalog.DeclareRecordInput("Rating", catalog.BindInput{
//	        Field: "value", Type: "float64", Setter: "SetValue",
//	    })
//	}
//
// The setter named must exist on the widget with exactly that one-arg
// signature: a record binding's generated code calls <var>.<Setter>(v), so a
// typo becomes a compile error in a generated page rather than a silent
// no-bind. Declaring the same type twice keeps the first declaration —
// registration order across init functions is not guaranteed, so last-write
// would be nondeterministic.

var (
	recordInputsMu sync.RWMutex
	recordInputs   = map[string][]BindInput{}
)

// DeclareRecordInput declares typeName's bindable scalar — the field a record
// column populates. Ignored when typeName already has a declaration.
func DeclareRecordInput(typeName string, in BindInput) {
	recordInputsMu.Lock()
	defer recordInputsMu.Unlock()
	if _, seen := recordInputs[typeName]; seen {
		return
	}
	recordInputs[typeName] = []BindInput{in}
}

// DeclaredRecordInputs returns the inputs declared for typeName, or nil.
func DeclaredRecordInputs(typeName string) []BindInput {
	recordInputsMu.RLock()
	defer recordInputsMu.RUnlock()
	return recordInputs[typeName]
}
