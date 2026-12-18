package omniblocks

import (
	"sort"
	"strings"

	"example.com/omni/omnitable"
	"github.com/ricochet2200/glimmer/core"
)

// ConfigureTableBinding opens the app's table-binding editor for a table
// block — the designer's Configure-data wizard. It is installed by the app
// shell (pages.NewMainPage), because omniblocks cannot import the wizard
// directly: pages depends on app, not the reverse.
//
// host is the embed widget the dialog mounts under; addFrameHook registers a
// per-frame pump for the dialog's async fetches and returns its remover; blk
// is the block being edited; commit persists an edited block (the embed
// re-serializes the fence body and rebinds).
//
// A nil hook means no editor is installed (headless tests); the table embed
// then shows no gear at all — no dead controls.
var ConfigureTableBinding func(host core.Widget, addFrameHook func(func()) func(), blk omnitable.Block, commit func(omnitable.Block))

// serializeBlock renders a Block back to the omni-table fence body — the
// inverse of omnitable.Parse for the keys garnish authors. The filter JSON
// must stay on one line (Parse is line-oriented); the wizard adapter emits
// compact single-line JSON. The optional hierarchy key round-trips so a
// wizard commit doesn't drop a hierarchy-mode binding. Unknown Params keys
// (e.g. hand-authored computed:/actions: bindings for registry value
// functions) round-trip verbatim in sorted order so a wizard commit never
// silently drops a binding it cannot represent.
func serializeBlock(b omnitable.Block) string {
	lines := []string{"query: " + b.Query}
	if b.Query == "table" {
		lines = append(lines, "table: "+b.Params["table"])
		if len(b.Columns) > 0 {
			lines = append(lines, "columns: ["+strings.Join(b.Columns, ", ")+"]")
		}
		if h := strings.TrimSpace(b.Params["hierarchy"]); h != "" {
			lines = append(lines, "hierarchy: "+h)
		}
		if d := strings.TrimSpace(b.Params["insertDefaults"]); d != "" {
			lines = append(lines, "insertDefaults: "+d)
		}
		if f := strings.TrimSpace(b.Params["filter"]); f != "" {
			lines = append(lines, "filter: "+f)
		}
		for _, k := range sortedUnknownParams(b.Params) {
			lines = append(lines, k+": "+strings.TrimSpace(b.Params[k]))
		}
	}
	return strings.Join(lines, "\n")
}

// sortedUnknownParams returns the Params keys serializeBlock does not
// author explicitly, in sorted order for a stable fence body. Empty values
// are dropped — Parse ignores blank lines, so they would not round-trip.
func sortedUnknownParams(params map[string]string) []string {
	const known = "table\x00hierarchy\x00insertDefaults\x00filter\x00"
	var out []string
	for k, v := range params {
		if strings.Contains(known, k+"\x00") {
			continue
		}
		if strings.TrimSpace(v) == "" {
			continue
		}
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// commitConfig updates Body() to the committed value, then rebinds the
// tree/source to the new table/columns/filter (the source watcher for the old
// binding is cancelled by the rebind).
func (e *tableEmbed) commitConfig(blk omnitable.Block) {
	body := serializeBlock(blk)
	e.blk, e.body = blk, body
	if e.host != nil {
		e.host.CommitBody(body)
	}
	e.rebind()
}

// openConfig routes the table block's gear to the installed Configure-data
// wizard. The gear is only installed when the hook is (see newTableEmbed),
// so this never runs hookless.
func (e *tableEmbed) openConfig() {
	if ConfigureTableBinding == nil {
		return
	}
	ConfigureTableBinding(e.root, e.root.addFrameHook, e.blk, e.commitConfig)
}
