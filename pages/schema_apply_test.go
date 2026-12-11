package pages

import (
	"strings"
	"testing"

	"example.com/garnish/app/server/schemaadmin"
)

// TestCollapseSteps_CreatedTableFolds: a created table's PK/FK/check/column
// steps collapse into the single "create table" line.
func TestCollapseSteps_CreatedTableFolds(t *testing.T) {
	steps := []schemaadmin.Step{
		{Description: "create table tickets"},
		{Description: "add primary key on tickets (id)"},
		{Description: "add foreign key tickets_state_id_fkey on tickets"},
		{Description: "add check tickets_priority_enum on tickets"},
		{Description: "add column tickets.title"},
		{Description: "create index tickets_path_gist on tickets"},
	}
	lines := collapseSteps(steps)
	if len(lines) != 1 {
		t.Fatalf("expected 1 collapsed line, got %d: %v", len(lines), lines)
	}
	if !strings.Contains(lines[0], "create table tickets") {
		t.Errorf("line = %q", lines[0])
	}
}

// TestCollapseSteps_DroppedTableFolds: a dropped table plus its dependent
// constraint drops collapse into one "drop table" line (matched by name and by
// the <table>_… constraint-name convention).
func TestCollapseSteps_DroppedTableFolds(t *testing.T) {
	steps := []schemaadmin.Step{
		{Description: "drop table foo", Destructive: true},
		{Description: "drop foreign key foo_bar_id_fkey", Destructive: true},
		{Description: "drop index foo_name_idx", Destructive: true},
		{Description: "drop column foo.bar", Destructive: true},
	}
	lines := collapseSteps(steps)
	if len(lines) != 1 || !strings.Contains(lines[0], "drop table foo") {
		t.Fatalf("expected 1 'drop table foo' line, got %v", lines)
	}
}

// TestCollapseSteps_KeepsUnrelatedChanges: an alter to an existing table is not
// folded — it's a real, separately-reviewable change.
func TestCollapseSteps_KeepsUnrelatedChanges(t *testing.T) {
	steps := []schemaadmin.Step{
		{Description: "create table tickets"},
		{Description: "add primary key on tickets (id)"},
		{Description: "add column users.nickname"}, // existing table, not created/dropped
	}
	lines := collapseSteps(steps)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines (create tickets + alter users), got %d: %v", len(lines), lines)
	}
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "create table tickets") || !strings.Contains(joined, "add column users.nickname") {
		t.Errorf("unexpected lines: %v", lines)
	}
}
