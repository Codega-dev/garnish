package pages

import (
	"strings"
	"testing"
)

// usersSchemaMeta is omni's live Users table (schema/schema.dsl): a unique
// non-null email, a NULLABLE "Display name", a hidden password the describe
// endpoint already drops, an enum kind, and an FK to Plans. It is the table the
// blank-picker report came from, so it is the fixture the resolver is pinned
// against.
func usersSchemaMeta() []schemaColumn {
	return []schemaColumn{
		{Name: "createdAt", Base: "timestamptz"},
		{Name: "email", Base: "text"},
		{Name: "id", Base: "uuid"},
		{Name: "kind", Base: "enum", EnumValues: []string{"human", "plugin"}},
		{Name: "name", Base: "text", Nullable: true},
		{Name: "planId", Base: "uuid", IsFK: true, FKTable: "plans"},
	}
}

// TestRelationLabelFields_RanksWhatTheSchemaDeclares: the ranking is over the
// fields the table actually has. Ids, foreign keys, enums and non-text columns
// can't name a row and never appear.
func TestRelationLabelFields_RanksWhatTheSchemaDeclares(t *testing.T) {
	got := relationLabelFields(usersSchemaMeta())
	want := []string{"name", "email"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("label fields = %v, want %v", got, want)
	}
	for _, bad := range []string{"id", "planId", "kind", "createdAt"} {
		for _, g := range got {
			if g == bad {
				t.Errorf("%q is not a label for a row", bad)
			}
		}
	}
}

// TestRelationLabelFallback_PrefersNonNullable is the fix for the report. name
// is the conventional label, so it stays primary — but it is nullable, so the
// fallback has to be the field that is always there.
func TestRelationLabelFallback_PrefersNonNullable(t *testing.T) {
	cols := usersSchemaMeta()
	if got := relationLabelField(cols); got != "name" {
		t.Errorf("primary label = %q, want name (the conventional display column)", got)
	}
	if got := relationLabelFallback(cols, "name"); got != "email" {
		t.Errorf("fallback = %q, want email (non-null, so a null name still names the row)", got)
	}
}

// A table with none of the conventional names still gets a label — its first
// plain text column — rather than a field name picked out of the air.
func TestRelationLabelField_NoConventionalColumn(t *testing.T) {
	cols := []schemaColumn{
		{Name: "id", Base: "uuid"},
		{Name: "sku", Base: "text"},
		{Name: "notes", Base: "text"},
	}
	if got := relationLabelField(cols); got != "sku" {
		t.Errorf("label = %q, want sku (first plain text column)", got)
	}
	if got := relationLabelFallback(cols, "sku"); got != "notes" {
		t.Errorf("fallback = %q, want notes", got)
	}
}

// A table with nothing textual labels rows by id: an empty label field makes
// FetchValues fall back to the id, which reads poorly but never errors.
func TestRelationLabelField_NothingTextual(t *testing.T) {
	cols := []schemaColumn{
		{Name: "id", Base: "uuid"},
		{Name: "ownerId", Base: "uuid", IsFK: true, FKTable: "users"},
		{Name: "count", Base: "int"},
	}
	if got := relationLabelField(cols); got != "" {
		t.Errorf("label = %q, want empty (label by id)", got)
	}
	if got := relationLabelFallback(cols, ""); got != "" {
		t.Errorf("fallback = %q, want empty", got)
	}
}

// TestColumnFilterSource_LabelComesFromTheRelatedSchema is the regression for
// the hardcoded "name". A foreign key's picker label has to be read off the
// target table — a name assumed without looking is either a query the server
// rejects or a row that reads blank.
func TestColumnFilterSource_LabelComesFromTheRelatedSchema(t *testing.T) {
	fk := schemaColumn{Name: "assigneeId", Base: "uuid", IsFK: true, FKTable: "users"}

	fs := columnFilterSource(fk, usersSchemaMeta())
	if fs == nil || fs.Kind != "relation" {
		t.Fatalf("FilterSource = %+v, want a relation", fs)
	}
	if fs.LabelField != "name" || fs.LabelFallback != "email" {
		t.Errorf("label/fallback = %q/%q, want name/email", fs.LabelField, fs.LabelFallback)
	}
	if fs.FKField != "assigneeId" || fs.Table != "users" {
		t.Errorf("relation target = %s.%s, want users via assigneeId", fs.Table, fs.FKField)
	}

	// A table that declares no "name" must not be handed one.
	noName := []schemaColumn{{Name: "id", Base: "uuid"}, {Name: "slug", Base: "text"}}
	if fs := columnFilterSource(fk, noName); fs.LabelField != "slug" {
		t.Errorf("label = %q for a table with no name column, want slug", fs.LabelField)
	}

	// With no schema at hand, guessing is worse than labelling by id.
	if fs := columnFilterSource(fk, nil); fs.LabelField != "" {
		t.Errorf("label = %q with no schema, want empty rather than a guess", fs.LabelField)
	}
}

// An explicitly-authored relation path keeps the field the author chose, and
// still gets a fallback so a null value can't blank the option list.
func TestRelationSource_AuthoredPathKeepsItsFieldAndGetsAFallback(t *testing.T) {
	fk := schemaColumn{Name: "ownerUserId", Base: "uuid", IsFK: true, FKTable: "users"}
	fs := relationSource(fk, "name", usersSchemaMeta())
	if fs.LabelField != "name" {
		t.Errorf("LabelField = %q, want the authored name", fs.LabelField)
	}
	if fs.LabelFallback != "email" {
		t.Errorf("LabelFallback = %q, want email", fs.LabelFallback)
	}
}

// The wizard's own include path seeds the same label pair as the canvas kebab —
// they read one resolver, so a column means the same thing whichever surface
// bound it.
func TestFilterSourceFor_RelationPathSeedsLabelPair(t *testing.T) {
	ct, doc := relationWizard(t)
	ct.toggleField("assignee.name", true)

	ds := datasetForTarget(doc, "grid")
	fs := ds.Columns[0].FilterSource
	if fs == nil {
		t.Fatal("no FilterSource on the relation column")
	}
	// ticketsSchemaMeta's persons table: name is the conventional label, email
	// the next candidate.
	if fs.LabelField != "name" || fs.LabelFallback != "email" {
		t.Errorf("label/fallback = %q/%q, want name/email", fs.LabelField, fs.LabelFallback)
	}
}
