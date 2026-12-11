package gowrite

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// comboOptionsDoc builds a page with a ComboBox whose option list is bound to a
// query: the dataset records the single label column ("name"), and the emitted
// bindData wires the combo through a StringAdapter over the source.
func comboOptionsDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "ComboBox", ID: "owner"})
	doc.Datasets = []models.Dataset{{
		Name:    "owner",
		Target:  "owner",
		Op:      ops.TableQuery{Field: "users"},
		Columns: []models.ColumnBinding{{Field: "name"}},
	}}
	return doc
}

// TestEmitFile_ComboOptionsDataset checks item 3's options emission: the source
// projects only the label field, a StringAdapter adapts it to the ComboBox's
// string-option rail, and SetSource binds it. The combo pumps its own source
// (glimmer ComboBox.Update), so no OnUpdate wiring is emitted.
func TestEmitFile_ComboOptionsDataset(t *testing.T) {
	src, err := EmitFile(catalog.New(), comboOptionsDoc(), "pages", "Board")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	for _, want := range []string{
		`ownerSrc := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), BoardOwnerDataset, gqlsource.FieldsFromNames([]string{"name"}))`,
		`ownerOptions := gqlsource.NewStringAdapter(ownerSrc)`,
		`owner.SetSource(ownerOptions)`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("emitted file missing %q", want)
		}
	}
	// The combo pumps itself — no host OnUpdate/OnReload wiring like Tree.
	if strings.Contains(got, "owner.OnUpdate") || strings.Contains(got, "owner.OnReload") {
		t.Error("options binding should not emit OnUpdate/OnReload (the ComboBox pumps its own source)")
	}
	if t.Failed() {
		t.Logf("emitted file:\n%s", got)
	}
}
