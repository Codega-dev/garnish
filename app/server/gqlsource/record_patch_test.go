package gqlsource

import "testing"

// SetRecordValue is the write-side twin of RecordValue: whatever path the cell
// reads, the commit has to be able to write.
func TestSetRecordValue_RoundTripsEveryPathRecordValueReads(t *testing.T) {
	rec := map[string]any{
		"title":      "Crash on save",
		"assigneeId": "u-1",
		"assignee":   map[string]any{"name": "Ada"},
	}
	for _, tc := range []struct{ path, val string }{
		{"assigneeId", "u-2"},
		{"assignee.name", "Grace"},
	} {
		SetRecordValue(rec, tc.path, tc.val)
		if got := FormatRecordValue(rec, tc.path); got != tc.val {
			t.Errorf("after SetRecordValue(%q, %q), RecordValue = %q", tc.path, tc.val, got)
		}
	}
	if rec["title"] != "Crash on save" {
		t.Errorf("unrelated field disturbed: %v", rec["title"])
	}
}

// A row whose join came back null has no nested object to write into. The
// commit still has to land, or re-assigning an unassigned row would show
// nothing until the next fetch.
func TestSetRecordValue_BuildsMissingIntermediates(t *testing.T) {
	rec := map[string]any{"assigneeId": nil}
	SetRecordValue(rec, "assignee.name", "Ada")
	if got := FormatRecordValue(rec, "assignee.name"); got != "Ada" {
		t.Errorf("assignee.name = %q, want Ada", got)
	}
}

// A non-object sitting where the path expects one is overwritten rather than
// silently dropping the write.
func TestSetRecordValue_ReplacesScalarIntermediate(t *testing.T) {
	rec := map[string]any{"assignee": "not-an-object"}
	SetRecordValue(rec, "assignee.name", "Ada")
	if got := FormatRecordValue(rec, "assignee.name"); got != "Ada" {
		t.Errorf("assignee.name = %q, want Ada", got)
	}
}

func TestSetRecordValue_IgnoresNilAndEmptyPath(t *testing.T) {
	SetRecordValue(nil, "a.b", "x") // must not panic
	rec := map[string]any{}
	SetRecordValue(rec, "", "x")
	if len(rec) != 0 {
		t.Errorf("empty path wrote %v", rec)
	}
}

func TestOptionLabel(t *testing.T) {
	opts := []Option{{Value: "u-1", Label: "Ada"}, {Value: "u-2", Label: "Grace"}}
	if got := OptionLabel(opts, "u-2"); got != "Grace" {
		t.Errorf("OptionLabel = %q, want Grace", got)
	}
	// Options still warming, or a value no longer in the set: the id is a worse
	// label than a name but a better one than blank.
	if got := OptionLabel(nil, "u-9"); got != "u-9" {
		t.Errorf("OptionLabel(nil) = %q, want the value itself", got)
	}
}
