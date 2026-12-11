package pages

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMergeDraft_AdditiveOverlay: a local table the server lacks is appended; a
// local file for a table the server already owns is ignored (stale, not an
// override). The server block stays verbatim and nothing is flagged.
func TestMergeDraft_AdditiveOverlay(t *testing.T) {
	server := "# header\n\ntable Users {\n  id uuid pk\n  email text\n}\n"
	local := map[string]dslBlock{
		"Tickets": {name: "Tickets", text: "table Tickets {\n  id uuid pk\n  title text\n}"}, // new -> appended
		"Users":   {name: "Users", text: "table Users {\n  id uuid pk\n  STALE text\n}"},     // on server -> ignored
	}
	draft, added := mergeDraft(server, local)

	if !strings.Contains(draft, "table Tickets {") || !strings.Contains(draft, "title text") {
		t.Errorf("local-only Tickets not appended:\n%s", draft)
	}
	if strings.Contains(draft, "STALE text") {
		t.Errorf("stale local Users must be ignored (server owns it):\n%s", draft)
	}
	if !strings.Contains(draft, "table Users {\n  id uuid pk\n  email text\n}") {
		t.Errorf("server Users block not kept verbatim:\n%s", draft)
	}
	if len(added) != 1 || added[0] != "Tickets" {
		t.Errorf("added = %v, want [Tickets]", added)
	}
}

// TestLoadLocalDelta reads per-table blocks from a dir, keyed by name, skipping
// the merged schema.dsl.
func TestLoadLocalDelta(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, dir, "Tickets.dsl", "table Tickets {\n  id uuid pk\n}\n")
	mustWrite(t, dir, "schema.dsl", "table Ignored {\n  id uuid pk\n}\n") // must be skipped
	got := loadLocalDelta(dir)
	if _, ok := got["Tickets"]; !ok {
		t.Errorf("Tickets not loaded: %v", keys(got))
	}
	if _, ok := got["Ignored"]; ok {
		t.Errorf("schema.dsl should be skipped, got %v", keys(got))
	}
}

func mustWrite(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func keys(m map[string]dslBlock) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}
