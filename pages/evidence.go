package pages

import (
	"encoding/json"

	"example.com/garnish/app/databinding"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/views"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/inputs"
)

func init() {
	cards.RegisterStagedNode(views.EvidenceType, stageEvidence)
}

// evidenceShotColumns is the typed columns the evidence merge carries,
// keyed by the name they take in the finding body. A producer duplicating
// them into data lets the two disagree; the columns win because they are
// the record, and anything of the same name in data is a stale echo.
var evidenceShotColumns = map[string]string{
	"component": "component",
	"repo":      "repo",
	"path":      "filePath",
}

// stageEvidence renders one ticket's finding into host from the scope row:
// the row's data side-channel merged under its typed columns, built by the
// shared finding-content builder without the full-size expander. Display
// only — the content builder makes no editable widgets.
func stageEvidence(host *inputs.Container, id string, row map[string]any) {
	merged := map[string]any{}
	switch data := gqlsource.RecordValue(row, "data").(type) {
	case map[string]any:
		for k, v := range data {
			merged[k] = v
		}
	case string:
		if data != "" {
			_ = json.Unmarshal([]byte(data), &merged)
		}
	}
	for key, column := range evidenceShotColumns {
		if s := databinding.AsString(gqlsource.RecordValue(row, column)); s != "" {
			merged[key] = s
		}
	}
	body, err := json.Marshal(merged)
	if err != nil {
		host.AddChild(bugPreviewNote("This finding could not be staged: " + err.Error()))
		return
	}
	host.AddChild(bugShotContent(parseBugShot(string(body)), id, host, false))
}
