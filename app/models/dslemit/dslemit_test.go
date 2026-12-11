package dslemit

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
)

// TestEmitTableBlock_Modifiers exercises each field modifier the emitter writes.
func TestEmitTableBlock_Modifiers(t *testing.T) {
	tbl := models.Table{NodeID: "n", Name: "Widget", Fields: []models.TableField{
		{Name: "code", Type: "string", Unique: true, Filter: true},
		{Name: "rank", Type: "int", Sort: true},
		{Name: "secret", Type: "string", Hidden: true},
		{Name: "note", Type: "string", Nullable: true},
		{Name: "status", Type: "string", Default: "'draft'"},
		{Name: "owner", Type: "uuid.UUID", Reference: "Author"},
	}}
	out := string(EmitTableBlock(tbl, nil))
	if !strings.HasPrefix(out, "table Widget {") {
		t.Errorf("block should open with the table header:\n%s", out)
	}
	for _, want := range []string{
		"  id  uuid  pk  default(gen_random_uuid())\n",
		"  code  text  unique  filter\n",
		"  rank  int  sort\n",
		"  secret  text  hidden\n",
		"  note  text  ?\n",
		"  status  text  default('draft')\n",
		"  owner  uuid  ->Author.id\n",
		"  @timestamps\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

// TestEmitTableBlock_FKFromTargetsDeduped: foreign keys synthesized from edge
// targets dedupe their column names, and a target already carried by a field's
// Reference is not synthesized again.
func TestEmitTableBlock_FKFromTargetsDeduped(t *testing.T) {
	tbl := models.Table{NodeID: "m", Name: "Message", Fields: []models.TableField{
		{Name: "sender_id", Type: "uuid.UUID", Reference: "User"}, // already references User
	}}
	out := string(EmitTableBlock(tbl, []string{"User", "Channel", "Channel"}))
	// The field-carried FK to User stays; the edge target to User is NOT
	// duplicated as a synthesized user_id column.
	if !strings.Contains(out, "  sender_id  uuid  ->User.id\n") {
		t.Errorf("field FK to User missing:\n%s", out)
	}
	if strings.Contains(out, "user_id") {
		t.Errorf("a target already covered by a field Reference must not be synthesized:\n%s", out)
	}
	// Two edges to Channel synthesize channel_id and channel_id_2.
	if !strings.Contains(out, "  channel_id  uuid  ->Channel.id\n") || !strings.Contains(out, "  channel_id_2  uuid  ->Channel.id\n") {
		t.Errorf("duplicate edge targets must dedupe column names:\n%s", out)
	}
}

func TestDslType(t *testing.T) {
	cases := map[string]string{
		"string": "text", "int": "int", "int64": "int", "uint32": "int",
		"float64": "decimal", "bool": "bool", "time.Time": "timestamptz",
		"uuid.UUID": "uuid", "[]string": "jsonb", "[]byte": "jsonb",
		"somethingWeird": "text",
	}
	for goType, want := range cases {
		if got := dslType(goType, nil); got != want {
			t.Errorf("dslType(%q) = %q, want %q", goType, got, want)
		}
	}
	if got := dslType("string", []string{"a", "b"}); got != "enum(a,b)" {
		t.Errorf("enum values should promote to enum(...): got %q", got)
	}
}

// TestIsFrameworkTable spot-checks the server-owned table set.
func TestIsFrameworkTable(t *testing.T) {
	for _, name := range []string{"Users", "Groups", "Tickets", "WorkflowStates"} {
		if !IsFrameworkTable(name) {
			t.Errorf("%s should be a framework table", name)
		}
	}
	if IsFrameworkTable("Widget") {
		t.Error("a user table must not be a framework table")
	}
}
