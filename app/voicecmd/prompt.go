package voicecmd

import (
	"fmt"
	"strings"
)

// toolName is the tool the command's question is put under.
const toolName = "voice.command"

// systemText is sent verbatim as the system, so it is a stable prefix.
const systemText = `You turn one spoken command from a person designing a user interface into edits to the page they are looking at.
You are given the command with numbered pointer marks, what each mark points at, the selected widget, an outline
of the page, and the catalog. Answer with one JSON object.

kind "edits": the command changes this page's widgets and the catalog as listed can do it. Give the edits in order.
- insert: widget (a catalog type), parent and index (the insert position of the mark the person pointed at when
  they said where), an optional variant, optional fields.
- set_variant: node, variant.
- set_field: node, field, value. Only a field listed for that widget.
- move: node, parent, index.
- delete: node.
Use the nearest thing that exists: a catalog widget first, then one of its variants, then a listed field.
Never invent a widget, variant or field name, and never use several edits to imitate a look.

kind "no_fit": the command asks for a look or behaviour that no listed widget, variant or field gives, such as a
colour or border that no variant has. Set node to the widget concerned. Give no edits.

kind "chat": the command is a question, or asks to change code, data, or anything that is not this page's
widgets, or is too large for a few edits. Give no edits.

kind "unclear": you cannot tell what is meant or what is pointed at. Give no edits.

say: one short sentence. For edits, what was done, in the past tense. For no_fit, what is missing. For unclear,
what you need to know. For chat, leave it empty.

A word such as "this", "that", "here" or "there" carries a mark like [1] when the pointer was on something as it
was spoken: use the mark. With no mark, use the selected widget, then the pointer at release.
The command comes from speech recognition: ignore filler words and repeated starts, and read through small
mis-hearings.`

// retryLine is the final line a second ask carries when the first answer's
// edits could not be applied.
const retryLine = "Your last answer could not be applied: "

func retryPrompt(prompt string, err error) string {
	return prompt + "\n" + retryLine + err.Error()
}

// buildPrompt renders the changing part of the question: the command with
// its marks, what each mark points at, the pointer at release and the
// selection, the page outline, and the catalog with full fields for every
// marked, released and selected target's type.
func buildPrompt(r resolution) string {
	lines := []string{"Command: " + r.cmdline}
	for _, m := range distinctMarks(r.marks) {
		lines = append(lines, fmt.Sprintf("[%d] %s", m.n, targetLine(m.target)))
	}
	release := "not on the page"
	if r.releaseOK {
		release = targetLine(r.release)
	}
	selected := "nothing"
	if r.selectedOK {
		selected = targetLine(r.selected)
	}
	lines = append(lines,
		"Pointer at release: "+release,
		"Selected: "+selected,
		"Page outline:",
		r.outline,
		"Catalog:",
		r.catalog,
	)
	return strings.Join(lines, "\n")
}

// commandText is what a chat answer sends and what the history's user row
// keeps: the Command line and the mark lines.
func commandText(cmdline string, marks []wordMark) string {
	lines := []string{"Command: " + cmdline}
	for _, m := range distinctMarks(marks) {
		lines = append(lines, fmt.Sprintf("[%d] %s", m.n, targetLine(m.target)))
	}
	return strings.Join(lines, "\n")
}

// catalogTypes are the types of every marked, released and selected target,
// in order of first appearance.
func catalogTypes(r resolution) []string {
	var types []string
	seen := map[string]bool{}
	add := func(t Target) {
		if t.Type != "" && !seen[t.Type] {
			seen[t.Type] = true
			types = append(types, t.Type)
		}
	}
	for _, m := range r.marks {
		add(m.target)
	}
	if r.releaseOK {
		add(r.release)
	}
	if r.selectedOK {
		add(r.selected)
	}
	return types
}

// schema is the answer's JSON schema, inside the subset mci's question
// engine accepts.
func schema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"properties":           schemaProperties(),
		"required":             []string{"kind", "say", "edits"},
		"additionalProperties": false,
	}
}

func schemaProperties() map[string]any {
	return map[string]any{
		"kind": map[string]any{"type": "string", "enum": []string{"edits", "chat", "no_fit", "unclear"}},
		"say":  map[string]any{"type": "string"},
		"edits": map[string]any{
			"type":  "array",
			"items": editSchema(),
		},
		"node": map[string]any{"type": "string"},
	}
}

func editSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"op":      map[string]any{"type": "string", "enum": []string{"insert", "set_variant", "set_field", "move", "delete"}},
			"node":    map[string]any{"type": "string"},
			"widget":  map[string]any{"type": "string"},
			"variant": map[string]any{"type": "string"},
			"field":   map[string]any{"type": "string"},
			"value":   map[string]any{"type": "string"},
			"parent":  map[string]any{"type": "string"},
			"index":   map[string]any{"type": "integer"},
			"fields": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type":                 "object",
					"properties":           map[string]any{"field": map[string]any{"type": "string"}, "value": map[string]any{"type": "string"}},
					"required":             []string{"field", "value"},
					"additionalProperties": false,
				},
			},
		},
		"required":             []string{"op"},
		"additionalProperties": false,
	}
}
