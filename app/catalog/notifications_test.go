package catalog

import (
	"testing"

	glimcat "github.com/ricochet2200/glimmer/catalog"
)

// TestNotificationList_CuratedMappingFields pins the feed's designer
// contract: the entry routes to the notifications target and the curated
// field list carries the ten mapping fields the Bind step authors, so the
// inspector and the dialog offer the same mapping.
func TestNotificationList_CuratedMappingFields(t *testing.T) {
	e := New().Get("NotificationList")
	if e == nil {
		t.Fatal("catalog has no NotificationList entry")
	}
	if e.DataShape != glimcat.DataShapeNotifications {
		t.Errorf("DataShape = %v, want DataShapeNotifications (it routes the gear to the feed rail)", e.DataShape)
	}
	have := map[string]bool{}
	for _, f := range e.ConfigFields {
		have[f.Name] = true
	}
	for _, want := range []string{
		"TitleField", "BodyField", "SeverityField", "IconField", "TimeField",
		"ReadField", "DismissedField", "ActionLabelField", "ActionURLField", "ScopeField",
	} {
		if !have[want] {
			t.Errorf("curated fields missing %q (have %v)", want, e.ConfigFields)
		}
	}
}
