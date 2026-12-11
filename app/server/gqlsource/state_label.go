package gqlsource

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// StateLabel renders a workflow state's stored name for display: underscores
// become spaces and each word starts upper-case, so the seeded identifiers
// ("fix_proposed", "auto_resolved") read as the names they stand for ("Fix
// Proposed", "Auto Resolved").
//
// The workflowStates.name column is documented as a display name, and states
// authored through the designer are written that way; the ones mci seeds for
// its typed ticket kinds are identifiers. This normalises both without a data
// migration — a name that is already prose survives it unchanged ("In Code
// Review"), because the transform only touches word boundaries and the first
// letter of each word.
func StateLabel(name string) string {
	if name == "" {
		return ""
	}
	words := strings.FieldsFunc(name, func(r rune) bool { return r == '_' || r == ' ' })
	for i, w := range words {
		r, size := utf8.DecodeRuneInString(w)
		words[i] = string(unicode.ToUpper(r)) + w[size:]
	}
	return strings.Join(words, " ")
}
