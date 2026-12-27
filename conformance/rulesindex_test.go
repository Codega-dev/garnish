package conformance

import (
	"strings"
	"testing"
)

func TestParseRuleIndexFixture(t *testing.T) {
	t.Parallel()
	doc := "intro\n" +
		"\n## Rule index\n" +
		"\n| Page | Rule | Extra | Severity | Scope | Check | Backlog |\n" +
		"| --- | --- | --- | --- | --- | --- | --- |\n" +
		"| [Spacing](spacing.md) | `spacing` | ignored | high | `named`, `hand` | `checks` | listed |\n" +
		"| [Hand wiring](hand-wiring.md) | `hand-wiring` | ignored | medium | `scan` |  | empty |\n" +
		"\nafter the table\n"
	rows, err := ParseRuleIndex(doc)
	if err != nil {
		t.Fatalf("ParseRuleIndex(fixture) error = %v, want nil", err)
	}
	if len(rows) != 2 {
		t.Fatalf("len(rows) = %d, want 2 (%+v)", len(rows), rows)
	}
	want := []IndexRow{
		{Rule: "spacing", Severity: "high", Scope: []string{"named", "hand"}, Check: "checks", Backlog: "listed", Page: "spacing.md"},
		{Rule: "hand-wiring", Severity: "medium", Scope: []string{"scan"}, Check: "", Backlog: "empty", Page: "hand-wiring.md"},
	}
	for i := range want {
		got := rows[i]
		if got.Rule != want[i].Rule || got.Severity != want[i].Severity ||
			got.Check != want[i].Check || got.Backlog != want[i].Backlog ||
			got.Page != want[i].Page ||
			strings.Join(got.Scope, ",") != strings.Join(want[i].Scope, ",") {
			t.Errorf("row %d = %+v, want %+v", i, got, want[i])
		}
	}

	if _, err := ParseRuleIndex("# Rules\n\n| Rule | Severity | Scope | Check | Backlog | Page |\n"); err == nil || !strings.Contains(err.Error(), `no "## Rule index" section`) {
		t.Errorf("missing heading: error = %v, want one saying no \"## Rule index\" section", err)
	}

	if _, err := ParseRuleIndex("## Rule index\n\n## Adding a rule\n\ntext\n"); err == nil || !strings.Contains(err.Error(), `no table after "## Rule index"`) {
		t.Errorf("heading before any table: error = %v, want one saying no table after \"## Rule index\"", err)
	}

	if _, err := ParseRuleIndex("## Rule index\n\n| Rule | Severity | Scope | Check | Page |\n| --- | --- | --- | --- | --- |\n| `spacing` | high | `named` | `checks` | [Spacing](spacing.md) |\n"); err == nil || !strings.Contains(err.Error(), "Backlog") {
		t.Errorf("missing Backlog column: error = %v, want one naming Backlog", err)
	}

	if _, err := ParseRuleIndex("## Rule index\n\n| Rule | Severity | Scope | Check | Backlog | Page |\n| --- | --- | --- | --- | --- | --- |\n| `spacing` | high | `named` | `checks` | 3 | [Spacing](spacing.md) |\n"); err == nil || !strings.Contains(err.Error(), "spacing") || !strings.Contains(err.Error(), `is neither "listed" nor "empty"`) {
		t.Errorf("Backlog cell of 3: error = %v, want one with the rule name and neither listed nor empty", err)
	}

	stopped := "## Rule index\n\n| Rule | Severity | Scope | Check | Backlog | Page |\n| --- | --- | --- | --- | --- | --- |\n| `spacing` | high | `named` | `checks` | listed | [Spacing](spacing.md) |\n\nprose\n\n| `hand-wiring` | medium | `scan` |  | empty | [Hand wiring](hand-wiring.md) |\n"
	rows, err = ParseRuleIndex(stopped)
	if err != nil {
		t.Fatalf("ParseRuleIndex(table end) error = %v, want nil", err)
	}
	if len(rows) != 1 || rows[0].Rule != "spacing" {
		t.Errorf("rows after a non-| line = %+v, want exactly one spacing row", rows)
	}
}
