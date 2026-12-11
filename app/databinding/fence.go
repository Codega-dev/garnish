package databinding

import (
	"encoding/json"
	"strings"
)

// AsFence renders a record column as a fenced block of the given kind — the
// coercer the generated record Apply uses for a field whose
// RecordFieldBinding.Format is "fence:<kind>".
//
// It exists because a column holding structured data has no readable scalar
// form: AsString sends a decoded JSON object through Go's %v and the field
// shows `map[path:x rule:y]`, which is neither a document nor the data. Wrapped
// in a fence, the same value reaches an editor that already knows how to turn
// a fence into a widget (editors.RegisterFenceEmbed), so the column is
// DISPLAYED BY a widget rather than printed. Which widget is then a property of
// the data — declared once in the binding — and not something a page assembles
// by hand.
//
// The body is the value's JSON when it is structured and the string itself when
// it is already text, so an embed can parse either and an unregistered fence
// still degrades to readable source rather than Go's map syntax.
//
// An empty or absent value yields "" — no fence, so a row with nothing to show
// renders no embed rather than an empty box.
func AsFence(kind string, v any) string {
	body := fenceBody(v)
	if body == "" || strings.TrimSpace(kind) == "" {
		return ""
	}
	// A body containing a fence delimiter would close the block early and spill
	// its remainder into the document as prose; a longer delimiter nests it.
	delim := "```"
	for strings.Contains(body, delim) {
		delim += "`"
	}
	return delim + kind + "\n" + body + "\n" + delim + "\n"
}

func fenceBody(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimRight(x, "\n")
	default:
		b, err := json.MarshalIndent(x, "", "  ")
		if err != nil {
			// Unmarshalable is still worth showing — the fence's own embed can
			// report what it could not read better than an empty panel can.
			return AsString(v)
		}
		if s := string(b); s != "null" && s != "{}" && s != "[]" {
			return s
		}
		return ""
	}
}
