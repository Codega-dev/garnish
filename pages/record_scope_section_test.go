package pages

import (
	"reflect"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// shownByID reports whether the section holds id and shows it.
func shownByID(w core.Widget, id string) bool {
	v, ok := core.FindByID(w, id).(interface{ IsVisible() bool })
	return ok && v.IsVisible()
}

// sectionChildIDs lists the section's direct children by id.
func sectionChildIDs(w core.Widget) []string {
	var ids []string
	for _, c := range w.Children() {
		ids = append(ids, c.ID())
	}
	return ids
}

// stampedNoteTexts reads the labels stamped under ed_recordSeedNotes, in order.
func stampedNoteTexts(t *testing.T, w core.Widget) []string {
	t.Helper()
	box := core.FindByID(w, "ed_recordSeedNotes")
	if box == nil {
		t.Fatal("no ed_recordSeedNotes container")
	}
	texts := []string{}
	for _, c := range box.Children() {
		if lbl, ok := c.(*inputs.Label); ok {
			texts = append(texts, lbl.Text)
		}
	}
	return texts
}

// The Record section declares every control once; the document decides which
// it shows, and the seed notes stamp one label per note through the card's
// source rather than being added by hand.
func TestRecordScopeSectionDeclaresEveryControl(t *testing.T) {
	wantChildren := []string{"ed_recordSource", "ed_recordFrom", "ed_recordTrigger", "ed_recordSeed"}
	checkChildren := func(t *testing.T, sec core.Widget) {
		t.Helper()
		if got := sectionChildIDs(sec); !reflect.DeepEqual(got, wantChildren) {
			t.Errorf("section children = %v, want %v", got, wantChildren)
		}
	}

	t.Run("no record binding", func(t *testing.T) {
		sec := recordSectionFor(t, detailFormDoc(), "detail-card")
		checkChildren(t, sec)
		if !shownByID(sec, "ed_recordSource") {
			t.Error("the table picker should show")
		}
		for _, id := range []string{"ed_recordFrom", "ed_recordTrigger", "ed_recordSeed"} {
			if core.FindByID(sec, id) == nil {
				t.Errorf("%s is not declared", id)
			}
			if shownByID(sec, id) {
				t.Errorf("%s shown on a container with no record binding", id)
			}
		}
	})

	t.Run("binding and a master candidate", func(t *testing.T) {
		doc := detailFormDoc()
		setRecordSource(doc, "detail-card", "tickets")
		sec := recordSectionFor(t, doc, "detail-card")
		checkChildren(t, sec)
		if !shownByID(sec, "ed_recordFrom") {
			t.Error("the master picker should show")
		}
		if shownByID(sec, "ed_recordTrigger") {
			t.Error("the trigger picker shown with no chosen master")
		}
	})

	t.Run("chosen master", func(t *testing.T) {
		doc := detailFormDoc()
		setRecordSource(doc, "detail-card", "tickets")
		setRecordKey(doc, "detail-card", "tickets-table", recordKeyOnSelect)
		sec := recordSectionFor(t, doc, "detail-card")
		checkChildren(t, sec)
		if !shownByID(sec, "ed_recordTrigger") {
			t.Error("the trigger picker should show once a master is chosen")
		}
	})

	notesCase := func(t *testing.T, doc *models.Document, cols []schemaColumn, want int) {
		t.Helper()
		reg := catalog.New()
		sec := buildRecordSection(doc, doc.FindByID("card"), reg, []string{"persons"},
			func(string) []schemaColumn { return cols }, func() {})
		if sec == nil {
			t.Fatal("no Record section")
		}
		checkChildren(t, sec)
		if !shownByID(sec, "ed_recordSeed") {
			t.Error("the seed row should show on a bound scope with columns")
		}
		var wantTexts []string
		for _, n := range recordSeedNotes(previewRecordSeed(doc, reg, "card", cols)) {
			wantTexts = append(wantTexts, n.text)
		}
		if len(wantTexts) != want {
			t.Fatalf("fixture yields %d notes, want %d: %v", len(wantTexts), want, wantTexts)
		}
		got := stampedNoteTexts(t, sec)
		if len(got) != want {
			t.Fatalf("stamped %d note labels, want %d: %q", len(got), want, got)
		}
		for i := range got {
			if got[i] != wantTexts[i] {
				t.Errorf("note %d reads %q, want %q", i, got[i], wantTexts[i])
			}
		}
	}

	t.Run("three seed notes", func(t *testing.T) {
		doc := seedDoc(
			models.NodeJSON{Type: "Label", ID: "title"},
			models.NodeJSON{Type: "Label", ID: "Title"},
			models.NodeJSON{Type: "ButtonGroup", ID: "city"},
		)
		cols := []schemaColumn{
			{Name: "title", Base: "string"},
			{Name: "city", Base: "string"},
			{Name: "age", Base: "int"},
		}
		notesCase(t, doc, cols, 3)
	})

	t.Run("one seed note", func(t *testing.T) {
		doc := seedDoc(models.NodeJSON{Type: "Label", ID: "name"})
		notesCase(t, doc, []schemaColumn{{Name: "name", Base: "string"}, {Name: "age", Base: "int"}}, 1)
	})

	t.Run("no seed notes", func(t *testing.T) {
		doc := seedDoc(models.NodeJSON{Type: "Label", ID: "name"})
		setFieldBinding(doc, "card", "name", "name") // every column shown, nothing to report
		notesCase(t, doc, []schemaColumn{{Name: "name", Base: "string"}}, 0)
	})
}
