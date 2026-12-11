package datasetio

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
)

// Format has to survive the emit/parse cycle, or the designer's next save of
// any page carrying one silently drops it and the field falls back to printing
// the column.
func TestRecordFieldFormat_RoundTrips(t *testing.T) {
	rb := models.RecordBinding{
		Target: "bug",
		Fields: []models.RecordFieldBinding{
			{Target: "title", Column: "title"},
			{Target: "data", Column: "data", Format: "fence:bug-shot"},
		},
	}
	src := EmitRecord(rb)
	if !strings.Contains(src, `Format: "fence:bug-shot"`) {
		t.Fatalf("Format was not emitted:\n%s", src)
	}
	if strings.Count(src, "Format:") != 1 {
		t.Errorf("a field with no Format emitted one anyway:\n%s", src)
	}

	got, err := ParseRecords("bug.glimmer.go", []byte("package widgets\n\n"+src))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(got[0].Fields) != 2 {
		t.Fatalf("parsed %+v", got)
	}
	if f := got[0].Fields[1]; f.Format != "fence:bug-shot" {
		t.Errorf("Format = %q after the round trip, want fence:bug-shot", f.Format)
	}
	if f := got[0].Fields[0]; f.Format != "" {
		t.Errorf("an unformatted field came back with Format %q", f.Format)
	}
}

func TestFenceKind(t *testing.T) {
	for format, want := range map[string]string{
		"fence:bug-shot": "bug-shot",
		"fence: omni":    "omni",
		"fence:":         "",
		"":               "",
		"markdown":       "", // a format that is not a fence names no embed
	} {
		if got := (models.RecordFieldBinding{Format: format}).FenceKind(); got != want {
			t.Errorf("FenceKind(%q) = %q, want %q", format, got, want)
		}
	}
}
