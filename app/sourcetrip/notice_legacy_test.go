package sourcetrip

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// findNotice walks w's subtree for the first *inputs.Notice — the
// standalone-Alert/Snackbar migration's one authored item, reached through
// NotificationList's internal stack/toast host rather than a direct child,
// so a plain type assertion on w itself won't find it.
func findNotice(w core.Widget) *inputs.Notice {
	if n, ok := w.(*inputs.Notice); ok {
		return n
	}
	for _, c := range w.Children() {
		if n := findNotice(c); n != nil {
			return n
		}
	}
	return nil
}

// TestConstruct_AlertMigratesToNotificationList pins the NodeJSON-side
// migration: a node saved under the retired "*inputs.Alert" Type (not
// every saved project round-trips through goread's .glimmer.go source)
// must materialise as a NotificationList (NotificationListLayoutStack layout) with one
// authored Notice, not drop the message.
func TestConstruct_AlertMigratesToNotificationList(t *testing.T) {
	w := Construct("*inputs.Alert", "al", map[string]interface{}{
		"Title": "Heads up", "Body": "Watch out", "ActionLabel": "Retry",
		"ShowCloseButton": true, "Severity": "AlertWarning",
	})
	nl, ok := w.(*inputs.NotificationList)
	if !ok {
		t.Fatalf("Construct did not build a *inputs.NotificationList (got %T)", w)
	}
	if nl.ID() != "al" {
		t.Errorf("ID: got %q want al (ids must survive the migration)", nl.ID())
	}
	if nl.ListLayout != inputs.NotificationListLayoutStack {
		t.Errorf("ListLayout: got %v want NotificationListLayoutStack", nl.ListLayout)
	}
	notice := findNotice(nl)
	if notice == nil {
		t.Fatalf("no authored Notice found under the migrated NotificationList")
	}
	if notice.Title != "Heads up" || notice.Body != "Watch out" {
		t.Errorf("Title/Body: got %q/%q want Heads up/Watch out", notice.Title, notice.Body)
	}
	if notice.ActionLabel != "Retry" {
		t.Errorf("ActionLabel: got %q want Retry", notice.ActionLabel)
	}
	if !notice.Dismissible {
		t.Errorf("Dismissible: got false want true (from ShowCloseButton)")
	}
	if notice.Severity != inputs.NoticeWarning {
		t.Errorf("Severity: got %v want NoticeWarning", notice.Severity)
	}
}

// TestConstruct_AlertSeverityMigrates pins the pre-tone-migration Severity
// form the old Alert-only precedent test covered — now landing on the
// migrated Notice's Severity instead of Alert's Accent/Variant.
func TestConstruct_AlertSeverityMigrates(t *testing.T) {
	w := Construct("*inputs.Alert", "al", map[string]interface{}{"Severity": "AlertWarning", "Body": "x"})
	notice := findNotice(w)
	if notice == nil {
		t.Fatalf("no authored Notice found")
	}
	if notice.Severity != inputs.NoticeWarning {
		t.Errorf("Severity: got %v want NoticeWarning", notice.Severity)
	}
}

// TestConstruct_AlertGroupMigratesToNotificationList pins the group-level
// migration: MaxVisible/Expanded/GapMult carry over unchanged. AlertGroup
// never exposed its own NodeJSON.Children to Construct (which only ever
// sees one node's flat props map), so this only covers the list-level
// fields — see constructLegacyNotice's doc comment.
func TestConstruct_AlertGroupMigratesToNotificationList(t *testing.T) {
	w := Construct("*inputs.AlertGroup", "ag", map[string]interface{}{
		"MaxVisible": 2, "Expanded": true, "GapMult": 3,
	})
	nl, ok := w.(*inputs.NotificationList)
	if !ok {
		t.Fatalf("Construct did not build a *inputs.NotificationList (got %T)", w)
	}
	if nl.ListLayout != inputs.NotificationListLayoutStack {
		t.Errorf("ListLayout: got %v want NotificationListLayoutStack", nl.ListLayout)
	}
	if nl.MaxVisible != 2 {
		t.Errorf("MaxVisible: got %v want 2", nl.MaxVisible)
	}
	if !nl.Expanded {
		t.Errorf("Expanded: got false want true")
	}
	if nl.GapMult != 3 {
		t.Errorf("GapMult: got %v want 3", nl.GapMult)
	}
}

// TestConstruct_SnackbarMigratesToNotificationListToasts pins the
// Snackbar migration: a floating confirmation is Toasts, Inverse surface
// by default (SnackbarStandard, the dark bar), Standard for SnackbarLight.
func TestConstruct_SnackbarMigratesToNotificationListToasts(t *testing.T) {
	w := Construct("*inputs.Snackbar", "sb", map[string]interface{}{
		"Message": "Saved", "ActionLabel": "UNDO", "Variant": "SnackbarLight",
		"Anchor": "SnackbarTopRight", "AutoHideDuration": 180,
	})
	nl, ok := w.(*inputs.NotificationList)
	if !ok {
		t.Fatalf("Construct did not build a *inputs.NotificationList (got %T)", w)
	}
	if nl.ID() != "sb" {
		t.Errorf("ID: got %q want sb", nl.ID())
	}
	if nl.ListLayout != inputs.NotificationListLayoutToasts {
		t.Errorf("ListLayout: got %v want NotificationListLayoutToasts", nl.ListLayout)
	}
	if nl.Surface != inputs.NoticeStandard {
		t.Errorf("Surface: got %v want NoticeStandard (SnackbarLight)", nl.Surface)
	}
	if nl.Anchor != inputs.NoticeAnchorTopRight {
		t.Errorf("Anchor: got %v want NoticeAnchorTopRight", nl.Anchor)
	}
	if nl.AutoHideDuration != 180 {
		t.Errorf("AutoHideDuration: got %v want 180", nl.AutoHideDuration)
	}
	notice := findNotice(nl)
	if notice == nil {
		t.Fatalf("no authored Notice found")
	}
	if notice.Body != "Saved" {
		t.Errorf("Body: got %q want Saved", notice.Body)
	}
	if notice.ActionLabel != "UNDO" {
		t.Errorf("ActionLabel: got %q want UNDO", notice.ActionLabel)
	}
}

// TestConstruct_SnackbarDefaultSurfaceIsInverse pins the other Variant
// default: SnackbarStandard (the zero value, the dark bar) maps to
// NoticeInverse, mirroring the Toasts built-in variant exactly.
func TestConstruct_SnackbarDefaultSurfaceIsInverse(t *testing.T) {
	w := Construct("*inputs.Snackbar", "sb", map[string]interface{}{"Message": "Saved"})
	nl := w.(*inputs.NotificationList)
	if nl.Surface != inputs.NoticeInverse {
		t.Errorf("Surface: got %v want NoticeInverse", nl.Surface)
	}
}
