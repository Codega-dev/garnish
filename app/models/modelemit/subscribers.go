package modelemit

import (
	"fmt"
	"strings"

	"example.com/garnish/app/models"
)

// CoreImportPath is the import the publishers and Change struct depend on.
// Generated model files import it whenever they emit the lifecycle block.
const CoreImportPath = "github.com/ricochet2200/glimmer/core"

// changeStructName returns the Go identifier for the update payload type
// associated with t (e.g. "User" -> "UserChange").
func changeStructName(t models.Table) string { return t.Name + "Change" }

// publisherNames returns the three publisher variable names for t in
// (inserted, updated, deleted) order.
func publisherNames(t models.Table) (insertedVar, updatedVar, deletedVar string) {
	return t.Name + "Inserted", t.Name + "Updated", t.Name + "Deleted"
}

// emitChangeStruct returns the source text of the <Type>Change struct
// the runtime uses as the update payload. Designer-owned: regenerated on
// every save.
func emitChangeStruct(t models.Table) string {
	var b strings.Builder
	fmt.Fprintf(&b, "// %s is the payload for %s update events. Designer-owned.\n",
		changeStructName(t), t.Name)
	fmt.Fprintf(&b, "type %s struct {\n", changeStructName(t))
	fmt.Fprintf(&b, "\tBefore *%s\n", t.Name)
	fmt.Fprintf(&b, "\tAfter  *%s\n", t.Name)
	b.WriteString("}\n")
	return b.String()
}

// emitPublishersBlock returns the var(...) block declaring the three
// lifecycle publishers. Designer-owned.
func emitPublishersBlock(t models.Table) string {
	ins, upd, del := publisherNames(t)
	change := changeStructName(t)
	var b strings.Builder
	fmt.Fprintf(&b, "// Lifecycle publishers for %s — fire from the runtime CRUD layer.\n", t.Name)
	b.WriteString("// Designer-owned. Subscribers are registered in init() below; handlers\n")
	b.WriteString("// are user-written and preserved across designer saves.\n")
	b.WriteString("var (\n")
	fmt.Fprintf(&b, "\t%s core.Publisher[*%s]\n", ins, t.Name)
	fmt.Fprintf(&b, "\t%s  core.Publisher[%s]\n", upd, change)
	fmt.Fprintf(&b, "\t%s  core.Publisher[*%s]\n", del, t.Name)
	b.WriteString(")\n")
	return b.String()
}

// emitInitFunc returns the source of the init() function that registers
// the named subscribers from the diagram. Returns "" when t has no valid
// subscribers — callers should omit the init() entirely in that case.
//
// Designer-owned: regenerated on every save based on the current
// Subscribers slice.
func emitInitFunc(t models.Table) string {
	subs := validSubscribers(t)
	if len(subs) == 0 {
		return ""
	}
	ins, upd, del := publisherNames(t)
	var b strings.Builder
	fmt.Fprintf(&b, "// init registers the subscribers declared in the %s UML diagram.\n", t.Name)
	b.WriteString("// Designer-owned: regenerated on every save.\n")
	b.WriteString("func init() {\n")
	for _, s := range subs {
		switch normalisedEventType(s.EventType) {
		case "update":
			fmt.Fprintf(&b, "\t%s.Subscribe(%s)\n", upd, s.Name)
		case "delete":
			fmt.Fprintf(&b, "\t%s.Subscribe(%s)\n", del, s.Name)
		default: // "insert" (or unrecognised) — default to insert
			fmt.Fprintf(&b, "\t%s.Subscribe(%s)\n", ins, s.Name)
		}
	}
	b.WriteString("}\n")
	return b.String()
}

// emitHandlerStub returns a hand-written-style function declaration that
// the user fills in. Designer emits it once when the subscriber first
// appears; subsequent saves never replace an existing function with the
// same name.
func emitHandlerStub(t models.Table, s models.Subscriber) string {
	var b strings.Builder
	switch normalisedEventType(s.EventType) {
	case "update":
		fmt.Fprintf(&b, "// %s fires when a %s is updated.\n", s.Name, t.Name)
		fmt.Fprintf(&b, "func %s(c %s) {\n", s.Name, changeStructName(t))
		b.WriteString("\t// user-written\n")
		b.WriteString("}\n")
	case "delete":
		fmt.Fprintf(&b, "// %s fires when a %s is deleted.\n", s.Name, t.Name)
		fmt.Fprintf(&b, "func %s(u *%s) {\n", s.Name, t.Name)
		b.WriteString("\t// user-written\n")
		b.WriteString("}\n")
	default: // insert
		fmt.Fprintf(&b, "// %s fires when a new %s is inserted.\n", s.Name, t.Name)
		fmt.Fprintf(&b, "func %s(u *%s) {\n", s.Name, t.Name)
		b.WriteString("\t// user-written\n")
		b.WriteString("}\n")
	}
	return b.String()
}

// validSubscribers filters t.Subscribers to those whose Name is a valid
// Go identifier (so we don't emit a malformed init()).
func validSubscribers(t models.Table) []models.Subscriber {
	out := make([]models.Subscriber, 0, len(t.Subscribers))
	for _, s := range t.Subscribers {
		if isValidLowerOrUpperIdent(s.Name) {
			out = append(out, s)
		}
	}
	return out
}

// normalisedEventType maps Subscriber.EventType to one of the three
// canonical event names. Empty/unknown defaults to "insert".
func normalisedEventType(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "update":
		return "update"
	case "delete":
		return "delete"
	default:
		return "insert"
	}
}

// isValidLowerOrUpperIdent is a relaxed identifier check that accepts
// camelCase handler names (`onUserAdded`) as well as exported names
// (`OnUserAdded`). Distinct from isValidIdent which requires uppercase.
func isValidLowerOrUpperIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_') {
				return false
			}
			continue
		}
		if !(r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')) {
			return false
		}
	}
	return true
}
