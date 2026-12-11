package views

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/models"
	"example.com/garnish/app/models/datasetio"
	"github.com/ricochet2200/glimmer/predicate"
)

func seriesTestDoc() *Doc {
	return &Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
			{Type: "Label", ID: "v"},
			{Type: "Chart", ID: "samples"},
		}},
		Records: []DocRecord{{
			Target: "root",
			Fields: []DocField{{Target: "v", Column: "title"}},
		}},
		Series: []DocSeries{{
			Target: "samples", Scope: "root",
			QueryField:   "objectiveSamplesSeries",
			FilterColumn: "objectiveId", FilterFrom: "id",
			SpanFrom: "span", Aggregate: "avg",
			GoalFrom: "target", TitleFrom: "metric",
		}},
	}
}

func TestValidateDoc_AcceptsSeries(t *testing.T) {
	if reasons := ValidateDoc(seriesTestDoc()); len(reasons) != 0 {
		t.Fatalf("series doc rejected: %s", DocIssue(reasons))
	}
	constOnly := seriesTestDoc()
	constOnly.Series[0].Scope = ""
	constOnly.Series[0].FilterFrom = ""
	constOnly.Series[0].GoalFrom = ""
	constOnly.Series[0].TitleFrom = ""
	constOnly.Series[0].SpanFrom = ""
	constOnly.Series[0].FilterValue = "obj-1"
	constOnly.Series[0].GoalValue = floatPtr(0.5)
	constOnly.Series[0].Title = "Fix rate"
	if reasons := ValidateDoc(constOnly); len(reasons) != 0 {
		t.Fatalf("const series rejected: %s", DocIssue(reasons))
	}
}

func floatPtr(f float64) *float64 { return &f }

func TestValidateDoc_RejectsBadSeries(t *testing.T) {
	doc := seriesTestDoc()
	doc.Series = []DocSeries{
		{Target: "ghost", QueryField: "s"},
		{Target: "samples", Scope: "ghost", QueryField: "s"},
		{Target: "samples", QueryField: "s", GoalFrom: "target"},
		{Target: "samples", QueryField: "s", FilterValue: "x"},
		{Target: "samples", Scope: "root", QueryField: "s", FilterColumn: "oid", FilterValue: "x", FilterFrom: "id"},
		{Target: "samples", Scope: "root", QueryField: "s", Aggregate: "middle"},
		{Target: "samples", Scope: "root", QueryField: "s", SpanDays: -1},
		{Target: "samples", Scope: "root", QueryField: "s", BucketHours: -2},
		{Target: "samples", Scope: "root", QueryField: "s", GoalValue: floatPtr(1), GoalFrom: "target"},
		{Target: "samples", Scope: "root", QueryField: "s", Title: "t", TitleFrom: "metric"},
		{Target: "samples"},
	}
	joined := DocIssue(ValidateDoc(doc))
	for _, want := range []string{
		"targets unknown widget", "names no record scope",
		"with no scope", "with no filter column",
		"both a const filter and a row filter",
		"aggregates", "spans -1", "buckets -2",
		"both a const goal and a row goal",
		"both a const title and a row title",
		"names no series field",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("reasons %q lack %q", joined, want)
		}
	}
}

func TestValidateDoc_ValueFuncFields(t *testing.T) {
	datasetio.RegisterFunc(datasetio.FuncDef{
		Name: "panelsTestGreet", Args: []string{"string"}, Returns: "string",
		GoName: "panelsTestGreet",
		Call:   func(args []any) (any, error) { return "hi", nil },
	})
	good := seriesTestDoc()
	good.Records[0].Fields = []DocField{{
		Target: "v",
		Func:   &models.FuncCall{Func: "panelsTestGreet", Args: []string{"title"}},
	}}
	if reasons := ValidateDoc(good); len(reasons) != 0 {
		t.Fatalf("func field rejected: %s", DocIssue(reasons))
	}

	bad := seriesTestDoc()
	bad.Records[0].Fields = []DocField{
		{Target: "v", Column: "title", Func: &models.FuncCall{Func: "panelsTestGreet", Args: []string{"title"}}},
		{Target: "v", Func: &models.FuncCall{Func: "nope", Args: []string{"title"}}},
		{Target: "v", Func: &models.FuncCall{Func: "panelsTestGreet", Args: []string{""}}},
		{Target: "v", Func: &models.FuncCall{Args: []string{"title"}}},
	}
	joined := DocIssue(ValidateDoc(bad))
	for _, want := range []string{
		"both a column and a value function",
		`unknown value function "nope"`,
		"empty arg column",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("reasons %q lack %q", joined, want)
		}
	}
}

func TestPrefixIDs_CoversSeries(t *testing.T) {
	doc := seriesTestDoc()
	out := PrefixIDs(doc, "mci/")
	if out.Series[0].Target != "mci/samples" || out.Series[0].Scope != "mci/root" {
		t.Fatalf("prefixed series = %+v, want mci/ ids", out.Series[0])
	}
	if doc.Series[0].Target != "samples" {
		t.Fatal("PrefixIDs mutated its input")
	}
}

func TestValidateDoc_Funnel(t *testing.T) {
	good := &Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
			{Type: "Chart", ID: "funnel"},
		}},
		Funnels: []DocFunnel{{Target: "funnel", TicketKind: "bugs"}},
	}
	if reasons := ValidateDoc(good); len(reasons) != 0 {
		t.Fatalf("funnel doc rejected: %s", DocIssue(reasons))
	}
	bad := &Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
			{Type: "Chart", ID: "funnel"},
		}},
		Funnels: []DocFunnel{
			{Target: "ghost", TicketKind: "bugs"},
			{Target: "funnel", From: "soon"},
			{Target: "funnel", From: "2026-09-01T00:00:00Z", To: "2026-08-01T00:00:00Z"},
			{Target: ""},
		},
	}
	joined := DocIssue(ValidateDoc(bad))
	for _, want := range []string{
		"targets unknown widget", "is not RFC3339", "window is backwards",
		"funnel with no target",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("reasons %q lack %q", joined, want)
		}
	}
	out := PrefixIDs(good, "mci/")
	if out.Funnels[0].Target != "mci/funnel" {
		t.Fatalf("prefixed funnel = %+v, want mci/ ids", out.Funnels[0])
	}
}

func TestDocSeries_IsJSONSafe(t *testing.T) {
	doc := seriesTestDoc()
	doc.Series[0].GoalValue = floatPtr(0)
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("Doc with series must marshal: %v", err)
	}
	var back Doc
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("Doc with series must round-trip: %v", err)
	}
	if back.Series[0].QueryField != "objectiveSamplesSeries" || back.Series[0].GoalValue == nil {
		t.Fatalf("round-trip lost series data: %+v", back.Series[0])
	}
}

func TestParseSpan(t *testing.T) {
	for in, want := range map[string]time.Duration{
		"7d": 7 * 24 * time.Hour,
		"6h": 6 * time.Hour,
		"5m": 5 * time.Minute,
	} {
		if got, ok := ParseSpan(in); !ok || got != want {
			t.Errorf("ParseSpan(%q) = %v, %v; want %v, true", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "soon", "0h", "-3d", "7x"} {
		if _, ok := ParseSpan(in); ok {
			t.Errorf("ParseSpan(%q) should read as absent", in)
		}
	}
}

func TestSeriesFromDataset(t *testing.T) {
	ds := models.Dataset{
		Name:   "objSamples",
		Target: "samples",
		Series: &models.SeriesSpec{
			QueryField: "objectiveSamplesSeries",
			Relative:   "7d",
			Bucket:     "24h",
			Aggregates: []string{"avg"},
			Filter:     models.SeriesFilterCanonical("objectiveId", "obj-1"),
		},
		ChartLayers: []models.ChartLayer{
			{Mark: "line", X: "time", Y: "avg"},
			{Mark: "rule", Value: 0.5, Horizontal: true},
		},
	}
	served, ok := SeriesFromDataset(ds, "")
	if !ok {
		t.Fatal("authored series dataset should project")
	}
	if served.Target != "samples" || served.QueryField != "objectiveSamplesSeries" {
		t.Errorf("served = %+v, want the chart and field", served)
	}
	if served.Span != "7d" || served.Bucket != "24h" || served.Aggregate != "avg" {
		t.Errorf("served window = %+v, want the expressions verbatim", served)
	}
	if served.FilterColumn != "objectiveId" || served.FilterValue != "obj-1" {
		t.Errorf("served filter = %+v, want the const slice", served)
	}
	if served.GoalValue == nil || *served.GoalValue != 0.5 {
		t.Errorf("served goal = %+v, want the rule layer's value", served.GoalValue)
	}
	if served.Scope != "" || served.TitleFrom != "" || served.GoalFrom != "" || served.FilterFrom != "" {
		t.Errorf("served row knobs = %+v, want none without a scope", served)
	}

	doc := &Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
			{Type: "Chart", ID: "samples"},
		}},
		Series: []DocSeries{served},
	}
	if reasons := ValidateDoc(doc); len(reasons) != 0 {
		t.Fatalf("projected series rejected: %s", DocIssue(reasons))
	}

	if _, ok := SeriesFromDataset(models.Dataset{}, ""); ok {
		t.Error("dataset with no series should not project")
	}
	untargeted := ds
	untargeted.Target = ""
	if _, ok := SeriesFromDataset(untargeted, ""); ok {
		t.Error("dataset with no target should not project")
	}
}

// A multi-condition rule projects as a filter expression, not a slice:
// the served shape must not drop conditions the wizard authored.
func TestSeriesFromDatasetProjectsFilterExpr(t *testing.T) {
	multi := predicate.Node{Op: predicate.OpAnd, Args: []predicate.Node{
		{Op: predicate.OpEq, Ref: "objectiveId", Val: "obj-1"},
		{Op: predicate.OpNe, Ref: "metric", Val: "rss"},
	}}.Canonical()
	ds := models.Dataset{
		Name:   "objSamples",
		Target: "samples",
		Series: &models.SeriesSpec{
			QueryField: "objectiveSamplesSeries",
			Relative:   "7d",
			Filter:     multi,
		},
	}
	served, ok := SeriesFromDataset(ds, "")
	if !ok {
		t.Fatal("authored series should project")
	}
	if served.FilterExpr != multi {
		t.Errorf("FilterExpr = %q, want the authored tree", served.FilterExpr)
	}
	if served.FilterColumn != "" || served.FilterValue != "" {
		t.Errorf("multi-condition served slice = %q/%q, want none", served.FilterColumn, served.FilterValue)
	}
	doc := &Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
			{Type: "Chart", ID: "samples"},
		}},
		Series: []DocSeries{served},
	}
	if reasons := ValidateDoc(doc); len(reasons) != 0 {
		t.Fatalf("projected filter expression rejected: %s", DocIssue(reasons))
	}
}

// A filter expression is exclusive with the slice pair, must parse, and
// must lower to something the endpoint accepts.
func TestValidateDoc_SeriesFilterExpr(t *testing.T) {
	single := models.SeriesFilterCanonical("objectiveId", "obj-1")
	good := seriesTestDoc()
	good.Series[0].Scope = ""
	good.Series[0].FilterColumn, good.Series[0].FilterFrom = "", ""
	good.Series[0].GoalFrom, good.Series[0].TitleFrom, good.Series[0].SpanFrom = "", "", ""
	good.Series[0].FilterExpr = single
	if reasons := ValidateDoc(good); len(reasons) != 0 {
		t.Fatalf("filter expression rejected: %s", DocIssue(reasons))
	}
	driven := seriesTestDoc()
	driven.Series[0].Scope = ""
	driven.Series[0].FilterColumn, driven.Series[0].FilterFrom = "", ""
	driven.Series[0].GoalFrom, driven.Series[0].TitleFrom, driven.Series[0].SpanFrom = "", "", ""
	driven.Series[0].FilterExpr = predicate.Node{Op: predicate.OpEq, Ref: "objectiveId",
		Val: map[string]any{"widget": "v", "field": "value"}}.Canonical()
	if reasons := ValidateDoc(driven); len(reasons) != 0 {
		t.Fatalf("driven filter expression rejected: %s", DocIssue(reasons))
	}
	bad := seriesTestDoc()
	bad.Series = []DocSeries{
		{Target: "samples", Scope: "", QueryField: "s", FilterColumn: "oid", FilterValue: "x", FilterExpr: single},
		{Target: "samples", Scope: "", QueryField: "s", FilterExpr: "nonsense"},
		{Target: "samples", Scope: "", QueryField: "s", FilterExpr: predicate.Node{Op: predicate.OpEq, Ref: "plugin",
			Val: map[string]any{"widget": "ghost", "field": "value"}}.Canonical()},
	}
	joined := DocIssue(ValidateDoc(bad))
	for _, want := range []string{
		"both a filter expression and a slice filter",
		"want a predicate",
		`filters from unknown widget "ghost"`,
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("reasons %q lack %q", joined, want)
		}
	}
}
