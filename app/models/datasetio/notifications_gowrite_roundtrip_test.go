package datasetio_test

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/ops"
)

// A NotificationList node with an authored field mapping must round-trip
// through generated source unchanged: gowrite emits the mapping as
// Set<Field> calls on the widget (the way other Fields are emitted — no new
// emit path), the feed dataset carries the projection and the live refresh,
// and goread parses both back into an equal document.
func TestNotificationsGowriteGoreadRoundTrip(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "NotificationList", ID: "feed", Props: map[string]interface{}{
		"TitleField": "headline", "BodyField": "body", "VariantName": "Compact",
	}})
	doc.Datasets = []models.Dataset{{
		Name:    "feed",
		Target:  "feed",
		Op:      ops.TableQuery{Field: "Notifications"},
		Columns: []models.ColumnBinding{{Field: "headline"}, {Field: "body"}},
		Filter: map[string]models.Ref{
			"dismissed_at": {Kind: models.RefKindConstant, Source: "true", Op: models.FilterOp("_is_null")},
		},
		Refresh: models.RefreshOnEvent("notificationsEvents"),
	}}
	src, err := gowrite.EmitFile(catalog.New(), doc, "pages", "FeedPage")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	for _, want := range []string{
		`feed.TitleField = "headline"`,
		`feed.BodyField = "body"`,
		`feed.SetSource(feedSrc)`,
		`gqlsource.FieldsFromNames(FeedPageFeedDataset.Fields())`,
		`feed.OnUpdate = feedBinding.Poll`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("emitted page missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "NewStringAdapter") {
		t.Errorf("a feed must not bind through the options string adapter:\n%s", got)
	}

	parsed, err := goread.ParseSource("feed_page.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, got)
	}
	node := parsed.FindByID("feed")
	if node == nil {
		t.Fatal("feed node missing after round trip")
	}
	for prop, want := range map[string]string{"TitleField": "headline", "BodyField": "body", "VariantName": "Compact"} {
		if node.Props[prop] != want {
			t.Errorf("prop %s = %v, want %q (full props: %+v)", prop, node.Props[prop], want, node.Props)
		}
	}
	if len(parsed.Datasets) != 1 {
		t.Fatalf("datasets after round trip = %d, want 1", len(parsed.Datasets))
	}
	back := parsed.Datasets[0]
	if len(back.Columns) != 2 || back.Columns[0].Field != "headline" || back.Columns[1].Field != "body" {
		t.Errorf("projection after round trip = %+v, want [headline body]", back.Columns)
	}
	if ref, ok := back.Filter["dismissed_at"]; !ok || ref.Op != models.FilterOp("_is_null") || ref.Source != "true" {
		t.Errorf("dismissed clause after round trip = %+v, want the is-null clause", back.Filter)
	}
	if back.Refresh != models.RefreshOnEvent("notificationsEvents") {
		t.Errorf("refresh after round trip = %+v, want the live event policy", back.Refresh)
	}

	// Re-emitting the parsed document is byte-stable: Done emits a
	// .glimmer.go + sibling .go that round-trip unchanged.
	src2, err := gowrite.EmitFile(catalog.New(), parsed, "pages", "FeedPage")
	if err != nil {
		t.Fatalf("re-EmitFile: %v", err)
	}
	if string(src2) != got {
		t.Error("re-emit differs after a round trip — Done would dirty a clean page")
	}
}
