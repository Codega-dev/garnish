package schemapatch

import (
	"strings"
	"testing"
)

// fragmentFixture is one group fragment: two tables with directives, plus a
// rename block for Orders. Every golden below pins its exact bytes.
const fragmentFixture = `table Orders {
  id  uuid  pk  default(gen_random_uuid())
  title  text
  group_id  uuid  ->Groups.id  filter
  @scoped
  @timestamps
}

table Lines {
  id  uuid  pk  default(gen_random_uuid())
  qty  int
  order_id  uuid  ->Orders.id
  @timestamps
}

rename Orders {
  column name title
}
`

// TestRoundTripUntouched pins the core guarantee: patching nothing changes
// nothing, byte-for-byte. Every function below is exercised for the
// no-change path through here (add/remove of nothing is an error, rename to
// self is an error) except AddTable, whose append is the change.
func TestRoundTripUntouched(t *testing.T) {
	// AddField + RemoveField cancel out exactly.
	added, err := AddField(fragmentFixture, "Orders", "priority  int  default(3)")
	if err != nil {
		t.Fatalf("AddField: %v", err)
	}
	back, err := RemoveField(added, "Orders", "priority")
	if err != nil {
		t.Fatalf("RemoveField: %v", err)
	}
	if back != fragmentFixture {
		t.Fatalf("add/remove round-trip drifted:\n--- got ---\n%s\n--- want ---\n%s", back, fragmentFixture)
	}
}

// TestAddFieldInsertsBeforeDirectives pins where the new line lands: after
// the last field, ahead of the directives, with every other byte intact.
func TestAddFieldInsertsBeforeDirectives(t *testing.T) {
	got, err := AddField(fragmentFixture, "Orders", "priority  int  default(3)")
	if err != nil {
		t.Fatalf("AddField: %v", err)
	}
	// The full golden: only one line added, ahead of @scoped.
	wantFull := strings.Replace(fragmentFixture,
		"  group_id  uuid  ->Groups.id  filter\n  @scoped",
		"  group_id  uuid  ->Groups.id  filter\n  priority  int  default(3)\n  @scoped", 1)
	if got != wantFull {
		t.Fatalf("AddField drifted:\n--- got ---\n%s\n--- want ---\n%s", got, wantFull)
	}
}

// TestAddFieldErrors pins the refusals: unknown table, duplicate field,
// empty line, and a fragment the scanner cannot read.
func TestAddFieldErrors(t *testing.T) {
	if _, err := AddField(fragmentFixture, "Missing", "x  text"); err == nil {
		t.Error("AddField accepted an unknown table")
	}
	if _, err := AddField(fragmentFixture, "Orders", "title  text"); err == nil {
		t.Error("AddField accepted a duplicate field")
	}
	if _, err := AddField(fragmentFixture, "Orders", "   "); err == nil {
		t.Error("AddField accepted an empty field line")
	}
	broken := "table Orders {\n  title text\n  }\n}\n"
	if _, err := AddField(broken, "Orders", "x  text"); err == nil {
		t.Error("AddField accepted a fragment with an indented close")
	}
	unclosed := "table Orders {\n  title text\n"
	if _, err := AddField(unclosed, "Orders", "x  text"); err == nil {
		t.Error("AddField accepted an unclosed block")
	}
}

// TestRenameFieldRewritesAndExtends pins the rename: the field line's first
// token is rewritten, and the existing rename block for the table gains the
// column line. Everything else is byte-identical.
func TestRenameFieldRewritesAndExtends(t *testing.T) {
	got, err := RenameField(fragmentFixture, "Orders", "title", "subject")
	if err != nil {
		t.Fatalf("RenameField: %v", err)
	}
	want := strings.Replace(fragmentFixture, "\n  title  text\n", "\n  subject  text\n", 1)
	want = strings.Replace(want, "  column name title\n}", "  column name title\n  column title subject\n}", 1)
	if got != want {
		t.Fatalf("RenameField drifted:\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

// TestRenameFieldAppendsBlock pins the first-rename path: no rename block
// for the table yet, so one is appended to the fragment.
func TestRenameFieldAppendsBlock(t *testing.T) {
	got, err := RenameField(fragmentFixture, "Lines", "qty", "amount")
	if err != nil {
		t.Fatalf("RenameField: %v", err)
	}
	if !strings.Contains(got, "\n  amount  int\n") {
		t.Fatalf("field line not rewritten:\n%s", got)
	}
	tail := "rename Lines {\n  column qty amount\n}\n"
	if !strings.HasSuffix(got, "\n\n"+tail) {
		t.Fatalf("rename block not appended cleanly:\n--- got tail ---\n%s", got[len(got)-120:])
	}
	// The pre-existing content is untouched apart from the rewritten line.
	wantHead := strings.Replace(fragmentFixture, "\n  qty  int\n", "\n  amount  int\n", 1)
	if !strings.HasPrefix(got, wantHead) {
		t.Fatalf("rename touched pre-existing bytes:\n--- got ---\n%s", got)
	}
}

// TestRenameFieldErrors pins the refusals: unknown field, self-rename, bad
// identifiers, and a collision with a surviving field.
func TestRenameFieldErrors(t *testing.T) {
	if _, err := RenameField(fragmentFixture, "Orders", "nope", "alsono"); err == nil {
		t.Error("RenameField accepted an unknown field")
	}
	if _, err := RenameField(fragmentFixture, "Orders", "title", "title"); err == nil {
		t.Error("RenameField accepted a self-rename")
	}
	if _, err := RenameField(fragmentFixture, "Orders", "not ident!", "x"); err == nil {
		t.Error("RenameField accepted an invalid old name")
	}
	if _, err := RenameField(fragmentFixture, "Orders", "title", "group_id"); err == nil {
		t.Error("RenameField accepted a rename onto a surviving field")
	}
	if _, err := RenameField(fragmentFixture, "Missing", "a", "b"); err == nil {
		t.Error("RenameField accepted an unknown table")
	}
}

// TestTablesAndFieldNames pins the read helpers: the declared tables in
// order, and one block's columns in block order.
func TestTablesAndFieldNames(t *testing.T) {
	if got, want := Tables(fragmentFixture), []string{"Orders", "Lines"}; !equalStrings(got, want) {
		t.Errorf("Tables = %v, want %v", got, want)
	}
	fields, err := FieldNames(fragmentFixture, "Orders")
	if err != nil {
		t.Fatalf("FieldNames: %v", err)
	}
	if want := []string{"id", "title", "group_id"}; !equalStrings(fields, want) {
		t.Errorf("FieldNames = %v, want %v", fields, want)
	}
	if _, err := FieldNames(fragmentFixture, "Missing"); err == nil {
		t.Error("FieldNames accepted an unknown table")
	}
	// Directives never read as columns.
	for _, f := range fields {
		if strings.HasPrefix(f, "@") {
			t.Errorf("FieldNames leaked a directive: %q", f)
		}
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestTableIdentAndScaffold pins the new-table twins: the name normaliser
// and the fixed scaffold it heads.
func TestTableIdentAndScaffold(t *testing.T) {
	for in, want := range map[string]string{
		"shipment records": "ShipmentRecords",
		"ShipmentRecords":  "ShipmentRecords",
		"shipments":        "Shipments",
		"3rd parties":      "T3rdParties",
		"---":              "",
	} {
		if got := TableIdent(in); got != want {
			t.Errorf("TableIdent(%q) = %q, want %q", in, got, want)
		}
	}
	block, err := TableScaffold("shipment records")
	if err != nil {
		t.Fatalf("TableScaffold: %v", err)
	}
	want := "table ShipmentRecords {\n" +
		"  id  uuid  pk  default(gen_random_uuid())\n" +
		"  group_id  uuid  ->Groups.id  filter\n" +
		"  @scoped\n" +
		"  @timestamps\n" +
		"}"
	if block != want {
		t.Errorf("TableScaffold drifted:\n--- got ---\n%s\n--- want ---\n%s", block, want)
	}
	if _, err := TableScaffold("---"); err == nil {
		t.Error("TableScaffold accepted an unusable name")
	}
	if _, err := AddTable(fragmentFixture, block); err != nil {
		t.Errorf("scaffold does not append cleanly: %v", err)
	}
}

// TestRemoveFieldDropsLine pins the removal: exactly the line goes, and the
// rest is byte-identical.
func TestRemoveFieldDropsLine(t *testing.T) {
	got, err := RemoveField(fragmentFixture, "Lines", "qty")
	if err != nil {
		t.Fatalf("RemoveField: %v", err)
	}
	want := strings.Replace(fragmentFixture, "  qty  int\n", "", 1)
	if got != want {
		t.Fatalf("RemoveField drifted:\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
	if _, err := RemoveField(fragmentFixture, "Lines", "nope"); err == nil {
		t.Error("RemoveField accepted an unknown field")
	}
}

// TestAddTableAppendsScaffold pins the new-table path: the scaffold lands
// after one blank line, and the rest is byte-identical.
func TestAddTableAppendsScaffold(t *testing.T) {
	scaffold := `table Shipments {
  id  uuid  pk  default(gen_random_uuid())
  group_id  uuid  ->Groups.id  filter
  @scoped
  @timestamps
}`
	got, err := AddTable(fragmentFixture, scaffold)
	if err != nil {
		t.Fatalf("AddTable: %v", err)
	}
	want := fragmentFixture + "\n" + scaffold + "\n"
	if got != want {
		t.Fatalf("AddTable drifted:\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
	if _, err := AddTable(fragmentFixture, scaffold); err == nil {
		// Already added once — SUT is got; adding again must refuse.
		if _, err := AddTable(got, scaffold); err == nil {
			t.Error("AddTable accepted a duplicate table")
		}
	}
	if _, err := AddTable(fragmentFixture, "not a block"); err == nil {
		t.Error("AddTable accepted a block with no table header")
	}
}

// TestColumnIdent pins the ONE normaliser: user text becomes the DSL column
// identifier one way, everywhere.
func TestColumnIdent(t *testing.T) {
	cases := map[string]string{
		"Order date":  "order_date",
		"orderDate":   "order_date",
		"Order-Date":  "order_date",
		"priority":    "priority",
		"  qty! ":     "qty",
		"3rd address": "f_3rd_address",
		"HTTPServer":  "http_server",
		"group_id":    "group_id",
		"---":         "",
		"":            "",
	}
	for in, want := range cases {
		if got := ColumnIdent(in); got != want {
			t.Errorf("ColumnIdent(%q) = %q, want %q", in, got, want)
		}
	}
}
