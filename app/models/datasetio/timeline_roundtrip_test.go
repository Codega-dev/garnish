package datasetio

import (
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/inputs"
)

// An event-feed dataset must survive the dataset-var round trip: emit the
// var, parse it back, and get the same spec — fields and marks alike. A
// configured timeline that loses its mapping on save is the failure this
// guards.
func TestEmitParse_TimelineDatasetRoundTrip(t *testing.T) {
	want := models.Dataset{
		Name:   "activity",
		Target: "feed",
		Timeline: &models.TimelineSpec{
			ActorField:  "actor",
			ActionField: "action",
			TargetField: "target",
			TitleField:  "title",
			BodyField:   "body",
			TimeField:   "created_at",
			MarkField:   "state",
			Marks: []inputs.ValueIcon{
				{Value: "done", Icon: "check", Tone: inputs.ToneSuccess},
				{Value: "blocked", Icon: "close", Tone: inputs.ToneError},
				{Value: "pending"},
			},
		},
	}
	got, err := Parse("roundtrip.go", []byte("package p\n\n"+Emit(want)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("parsed %d datasets, want 1", len(got))
	}
	if !reflect.DeepEqual(got[0].Timeline, want.Timeline) {
		t.Errorf("Timeline = %#v, want %#v", got[0].Timeline, want.Timeline)
	}
}

// TestEmitTimelineBinding asserts the feed wiring: a rows source projecting
// the mapped fields, the adapter over the spec literal, SetSource onto the
// feed, and the per-frame pump.
func TestEmitTimelineBinding(t *testing.T) {
	ds := models.Dataset{
		Name:   "activity",
		Target: "feed",
		Timeline: &models.TimelineSpec{
			ActorField:  "actor",
			ActionField: "action",
			TargetField: "target",
			TimeField:   "created_at",
			MarkField:   "state",
			Marks: []inputs.ValueIcon{
				{Value: "done", Icon: "check", Tone: inputs.ToneSuccess},
				{Value: "pending"},
			},
		},
	}
	appear := "\tfeed.OnAppear = func() { feedSrc.Activate() }\n"
	watch := "\tgo feedSrc.Watch(ctx)\n"
	out, err := emitTimelineBinding(ds, BindContext{}, "feedSrc", "feed", "ActivityDataset", appear, watch)
	if err != nil {
		t.Fatalf("emitTimelineBinding: %v", err)
	}
	for _, want := range []string{
		`feedSrc := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), ActivityDataset, gqlsource.FieldsFromNames([]string{"actor", "action", "target", "created_at", "state"}))`,
		`feedSrc.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })`,
		`feedSrc.SetAuthFailFn(authstate.Fail)`,
		`feedEvents := gqlsource.NewTimelineAdapter(feedSrc, models.TimelineSpec{ActorField: "actor", ActionField: "action", TargetField: "target", TimeField: "created_at", MarkField: "state", Marks: []inputs.ValueIcon{{Value: "done", Icon: "check", Tone: inputs.ParseTone("success")}, {Value: "pending"}}})`,
		`feed.SetSource(feedEvents)`,
		`feed.OnUpdate = feedEvents.Poll`,
		appear,
		watch,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("emitted binding is missing %q\n--- got ---\n%s", want, out)
		}
	}
}

// A timeline with neither an action nor a title field cannot show an event
// line, so the emitter refuses it rather than binding a feed that renders
// nothing.
func TestEmitTimelineBinding_NeedsLine(t *testing.T) {
	ds := models.Dataset{
		Name:     "activity",
		Target:   "feed",
		Timeline: &models.TimelineSpec{ActorField: "actor"},
	}
	if _, err := emitTimelineBinding(ds, BindContext{}, "feedSrc", "feed", "ActivityDataset", "", ""); err == nil {
		t.Fatal("emitting a timeline with no action and no title field succeeded, want an error")
	}
}

// A function-backed timeline projects the function's rows through the same
// spec: no query source, no Watch, no appear wiring.
func TestEmitTimelineBinding_FuncSource(t *testing.T) {
	ds := models.Dataset{
		Name:       "activity",
		Target:     "feed",
		SourceFunc: &models.FuncSource{Name: "FeedRows"},
		Timeline:   &models.TimelineSpec{TitleField: "title"},
	}
	out, err := emitTimelineBinding(ds, BindContext{}, "feedSrc", "feed", "ActivityDataset", "", "")
	if err != nil {
		t.Fatalf("emitTimelineBinding: %v", err)
	}
	for _, want := range []string{
		`feedEvents := gqlsource.NewTimelineAdapter(FeedRows(), models.TimelineSpec{TitleField: "title"})`,
		`feed.SetSource(feedEvents)`,
		`feed.OnUpdate = feedEvents.Poll`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("emitted binding is missing %q\n--- got ---\n%s", want, out)
		}
	}
	if strings.Contains(out, "Watch") || strings.Contains(out, "OnAppear") {
		t.Errorf("a function-backed timeline must not wire a query source:\n%s", out)
	}
}

// A mark's colour is its tone: a hand-authored Color on a mark entry is a
// validation error, not a silent drop.
func TestEmitParse_TimelineMarkColorRefused(t *testing.T) {
	src := "package p\n\nvar feedDataset = models.Dataset{\n" +
		"\tName: \"feed\",\n" +
		"\tTarget: \"feed\",\n" +
		"\tTimeline: &models.TimelineSpec{\n" +
		"\t\tMarks: []inputs.ValueIcon{{Value: \"done\", Icon: \"check\", Color: nil}},\n" +
		"\t},\n" +
		"}\n"
	_, err := Parse("color.go", []byte(src))
	if err == nil {
		t.Fatal("parsing a mark with a Color succeeded, want an error")
	}
	if !strings.Contains(err.Error(), "colour is its tone") {
		t.Errorf("error = %v, want it to name the tone rule", err)
	}
}

// A tone word no tone answers to is refused rather than silently dropped to
// neutral.
func TestEmitParse_TimelineUnknownToneRefused(t *testing.T) {
	src := "package p\n\nvar feedDataset = models.Dataset{\n" +
		"\tName: \"feed\",\n" +
		"\tTarget: \"feed\",\n" +
		"\tTimeline: &models.TimelineSpec{\n" +
		"\t\tMarks: []inputs.ValueIcon{{Value: \"done\", Tone: inputs.ParseTone(\"sucess\")}},\n" +
		"\t},\n" +
		"}\n"
	if _, err := Parse("tone.go", []byte(src)); err == nil {
		t.Fatal("parsing an unknown tone word succeeded, want an error")
	}
}