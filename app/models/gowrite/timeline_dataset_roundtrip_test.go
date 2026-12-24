package gowrite

import (
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/ops"
	"github.com/ricochet2200/glimmer/inputs"
)

// A Timeline bound in the wizard must survive save → reopen: the dataset var
// keeps its spec and marks, and bindData wires the feed through a
// TimelineAdapter. Before Timeline emitted, a configured feed silently lost
// its binding on save.
func TestGowrite_TimelineBindingRoundTrip(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Timeline", ID: "feed"})
	spec := models.TimelineSpec{
		ActorField:  "actor",
		ActionField: "action",
		TargetField: "target",
		TitleField:  "title",
		BodyField:   "body",
		TimeField:   "created_at",
		MarkField:   "state",
		Marks: []inputs.ValueIcon{
			{Value: "done", Icon: "check", Tone: inputs.ToneSuccess},
			{Value: "pending"},
		},
	}
	doc.Datasets = []models.Dataset{{
		Name:     "activity",
		Target:   "feed",
		Op:       ops.TableQuery{Field: "activities"},
		Timeline: &spec,
	}}

	src, err := EmitFile(catalog.New(), doc, "pages", "Dash")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	for _, want := range []string{
		"var DashActivityDataset = models.Dataset{",
		"Timeline: &models.TimelineSpec{",
		`MarkField: "state"`,
		`Marks: []inputs.ValueIcon{{Value: "done", Icon: "check", Tone: inputs.ToneSuccess}, {Value: "pending"}}`,
		"gqlsource.NewTimelineAdapter(",
		"feed.SetSource(activityEvents)",
		"feed.OnUpdate = activityEvents.Poll",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("emitted file missing %q:\n%s", want, got)
		}
	}

	parsed, err := goread.ParseSource("dash.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, got)
	}
	if len(parsed.Datasets) != 1 {
		t.Fatalf("expected 1 dataset, got %d", len(parsed.Datasets))
	}
	back := parsed.Datasets[0]
	if back.Timeline == nil {
		t.Fatal("parsed dataset lost its Timeline spec")
	}
	if !reflect.DeepEqual(*back.Timeline, spec) {
		t.Errorf("Timeline = %#v, want %#v", *back.Timeline, spec)
	}
}
