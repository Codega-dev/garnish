package pages

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Local draft overlay for the UML page.
//
// The server's live schema is the BASE. The local schema/*.dsl files are a
// DELTA — tables you're authoring but haven't applied yet (e.g. the ticketing
// tables). The page shows base ∪ delta so you can see and edit unapplied work
// across sessions; Apply deploys the merge to the server.
//
// A delta table whose name also exists on the server is a CONFLICT (edited in
// both places); mergeDraft reports those rather than guessing, so the page can
// prompt before choosing a side.

// resolveSchemaDir locates garnish's local draft-delta directory: <garnish
// module root>/schema, found by walking up from the working directory to the
// nearest go.mod. "" when none is found.
//
// This is deliberately NOT appsettings.SchemaPath — that points at the omni
// deploy source (the server's own schema), which is the BASE, not the delta.
// The delta is garnish-local WIP (e.g. the ticket tables) overlaid on the
// server.
// The nearest go.mod must be garnish's own. Launched from inside another
// checkout, a bare nearest-ancestor walk would bind the overlay to THAT
// module's schema/ — and persistDelta writes and deletes files there.
func resolveSchemaDir() string {
	cwd, err := os.Getwd()
	if err != nil {
		return ""
	}
	for dir := cwd; ; {
		if isGarnishModule(filepath.Join(dir, "go.mod")) {
			return filepath.Join(dir, "schema")
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// garnishModulePath is the module line of the checkout whose schema/ directory
// holds the UML page's local draft delta.
const garnishModulePath = "example.com/garnish"

// isGarnishModule reports whether path is garnish's own go.mod.
func isGarnishModule(path string) bool {
	body, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(body), "\n") {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module ")) == garnishModulePath
		}
	}
	return false
}

// loadLocalDelta reads every <Table>.dsl block under dir, keyed by table name.
// The merged schema.dsl (if present) is skipped — it duplicates the per-table
// files. Returns an empty map when dir is "" or unreadable (no overlay).
func loadLocalDelta(dir string) map[string]dslBlock {
	out := map[string]dslBlock{}
	if dir == "" {
		return out
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".dsl") || e.Name() == "schema.dsl" {
			continue
		}
		body, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		_, blocks := splitDSLBlocks(string(body))
		for _, blk := range blocks {
			out[blk.name] = blk
		}
	}
	return out
}

// mergeDraft overlays the local delta onto the server base. The server is
// AUTHORITATIVE for the tables it has: its blocks are kept verbatim, and a local
// file for a table the server already owns is IGNORED (it's stale — e.g. a
// codegen preamble copy — not a deliberate override). Local tables the server
// does NOT have are appended: those are the genuine unapplied additions. `added`
// lists them for an optional status line.
func mergeDraft(serverDSL string, local map[string]dslBlock) (draft string, added []string) {
	header, serverBlocks := splitDSLBlocks(serverDSL)
	onServer := map[string]bool{}
	for _, b := range serverBlocks {
		onServer[b.name] = true
	}

	var sb strings.Builder
	sb.WriteString(strings.TrimRight(header, "\n"))
	sb.WriteByte('\n')
	for _, b := range serverBlocks {
		sb.WriteByte('\n')
		sb.WriteString(b.text)
		sb.WriteByte('\n')
	}

	for name := range local {
		if !onServer[name] {
			added = append(added, name)
		}
	}
	sort.Strings(added) // deterministic order
	for _, name := range added {
		sb.WriteByte('\n')
		sb.WriteString(local[name].text)
		sb.WriteByte('\n')
	}
	return sb.String(), added
}
