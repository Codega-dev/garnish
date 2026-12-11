package sourcetrip

import (
	"strings"
	"testing"
)

// TestEmit_NotificationListOpenFalse_IsWritten guards the save-side half
// of the hidden-widget round-trip: NotificationList.Open defaults to
// true, so a user-set false is the bool zero value that scalarToGoLit
// would otherwise drop — leaving the closed state unsaved. Emit must
// write an explicit `nl.Open = false` so a garnish restart restores it.
func TestEmit_NotificationListOpenFalse_IsWritten(t *testing.T) {
	lines, _, _ := Emit("*inputs.NotificationList", "nl", "nl", map[string]interface{}{
		"Open": false,
	})
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "nl.Open = false") {
		t.Errorf("expected `nl.Open = false` in emit, got:\n%s", joined)
	}
}

// TestEmit_ButtonClearedText_RoundTrips guards the text-clear round-trip: the
// inspector stores text under the CamelCase "Text" key, while the constructor
// reads the lowercase "text" key seeded on parse. A cleared "Text" must reach
// the constructor as "" rather than reverting to the stale parsed text —
// otherwise deleting a button's label and saving leaves the old label on
// reopen (the per-field emit drops the empty zero-value string).
func TestEmit_ButtonClearedText_RoundTrips(t *testing.T) {
	lines, _, _ := Emit("*inputs.Button", "b", "b", map[string]interface{}{
		"text": "Old label", // lowercase ctor key seeded on parse
		"Text": "",          // inspector cleared the field
	})
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, `NewButton("b", "")`) {
		t.Errorf("cleared Text should emit an empty constructor arg, got:\n%s", joined)
	}
	if strings.Contains(joined, "Old label") {
		t.Errorf("stale parsed text must not survive a clear, got:\n%s", joined)
	}
}

// TestEmit_ButtonTextEdit_RidesCtorArg confirms an edited text rides the
// constructor arg only — not also a redundant `b.Text = ...` field line.
func TestEmit_ButtonTextEdit_RidesCtorArg(t *testing.T) {
	lines, _, _ := Emit("*inputs.Button", "b", "b", map[string]interface{}{
		"Text": "Save",
	})
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, `NewButton("b", "Save")`) {
		t.Errorf("edited Text should ride the constructor arg, got:\n%s", joined)
	}
	if strings.Contains(joined, "b.Text =") {
		t.Errorf("Text should not also be emitted as a field line, got:\n%s", joined)
	}
}

// TestEmit_DefaultFalseBoolOmitted confirms the fix is scoped: a bool whose
// default is already false is still omitted at its zero value, so output
// stays minimal and existing round-trips are unaffected.
func TestEmit_DefaultFalseBoolOmitted(t *testing.T) {
	// NotificationList.Expanded defaults false — an explicit false should
	// not be emitted (it equals the default).
	lines, _, _ := Emit("*inputs.NotificationList", "nl", "nl", map[string]interface{}{
		"Expanded": false,
	})
	joined := strings.Join(lines, "\n")
	if strings.Contains(joined, "Expanded") {
		t.Errorf("default-false bool should be omitted at its zero value, got:\n%s", joined)
	}
}
