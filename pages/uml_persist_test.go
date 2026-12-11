package pages

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
)

// persistFixture: a server base table (Users) and a local delta table (Tickets),
// with baseline snapshotted as if just imported and baseNames marking Users as
// server-provided.
func persistFixture() *Uml {
	doc := &models.Document{
		Tables: []models.Table{
			{NodeID: "Users", Name: "Users", Fields: []models.TableField{{Name: "email", Type: "string"}}},
			{NodeID: "Tickets", Name: "Tickets", Fields: []models.TableField{{Name: "title", Type: "string"}}},
		},
	}
	return &Uml{
		doc:       doc,
		baseline:  snapshotBaseline(doc.Tables, doc.References),
		baseNames: map[string]bool{"Users": true},
	}
}

// TestDeltaWrites_UnchangedBaseTableNotPersisted: a pure server table that the
// user hasn't touched produces no delta file.
func TestDeltaWrites_UnchangedBaseTableNotPersisted(t *testing.T) {
	u := persistFixture()
	write, keep := u.deltaWrites()
	if _, ok := write["Users"]; ok {
		t.Error("unchanged base table should not be written to the delta")
	}
	if keep["Users"] {
		t.Error("unchanged base table should not be kept in the delta")
	}
}

// TestDeltaWrites_UnchangedDeltaTableKept: an unedited ticket keeps its existing
// file verbatim (not re-emitted, so its macros/ltree survive).
func TestDeltaWrites_UnchangedDeltaTableKept(t *testing.T) {
	u := persistFixture()
	write, keep := u.deltaWrites()
	if _, ok := write["Tickets"]; ok {
		t.Error("unedited delta table must not be re-emitted (would clobber its file)")
	}
	if !keep["Tickets"] {
		t.Error("unedited delta table should be kept")
	}
}

// TestDeltaWrites_EditedDeltaTableReemitted: editing a ticket re-emits its file.
func TestDeltaWrites_EditedDeltaTableReemitted(t *testing.T) {
	u := persistFixture()
	u.doc.Tables[1].Fields = append(u.doc.Tables[1].Fields, models.TableField{Name: "rank", Type: "int"})
	write, _ := u.deltaWrites()
	body, ok := write["Tickets"]
	if !ok {
		t.Fatal("edited delta table should be written")
	}
	if !strings.Contains(string(body), "rank  int") {
		t.Errorf("re-emitted file missing the new column:\n%s", body)
	}
}

// TestDeltaWrites_EditedBaseTablePersistedAsOverride: adding a column to a server
// table writes a delta file (a local override).
func TestDeltaWrites_EditedBaseTablePersistedAsOverride(t *testing.T) {
	u := persistFixture()
	u.doc.Tables[0].Fields = append(u.doc.Tables[0].Fields, models.TableField{Name: "nickname", Type: "string"})
	write, _ := u.deltaWrites()
	if _, ok := write["Users"]; !ok {
		t.Error("edited base table should be persisted as a local override")
	}
}

// TestDeltaWrites_NewTableWritten: a brand-new table is written to the delta.
func TestDeltaWrites_NewTableWritten(t *testing.T) {
	u := persistFixture()
	u.doc.Tables = append(u.doc.Tables, models.Table{NodeID: "n1", Name: "Gamma", Fields: []models.TableField{{Name: "label", Type: "string"}}})
	write, _ := u.deltaWrites()
	if _, ok := write["Gamma"]; !ok {
		t.Error("new table should be written to the delta")
	}
}
