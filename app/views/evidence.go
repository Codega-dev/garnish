package views

import (
	"example.com/garnish/app/models"
)

// EvidenceType names the served-doc node a renderer stages a ticket's
// finding into: the staged pictures and facts built from the scope row,
// so the reviewer reads the finding where the ticket is read. The
// renderer builds it from the row on every arrival and clears it with
// the scopes; an empty finding stages its facts face, never a blank.
const EvidenceType = "Evidence"

// evidenceMergeKeys lists the record columns the evidence merge reads:
// the data side-channel under the typed columns that win over it.
var evidenceMergeKeys = []string{"data", "component", "repo", "filePath"}

// EvidenceColumns lists the record columns the Evidence nodes inside
// scope (or scope itself) read, deduplicated in document order — the
// columns a fetching scope must carry in its projection for its evidence
// to stage. A doc with no Evidence nodes yields nothing.
func EvidenceColumns(doc *Doc, scope string) []string {
	if doc == nil || scope == "" {
		return nil
	}
	sub, ok := findNode(doc.Root, scope)
	if !ok {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	var walk func(n models.NodeJSON)
	walk = func(n models.NodeJSON) {
		if n.Type == EvidenceType {
			for _, column := range evidenceMergeKeys {
				if !seen[column] {
					seen[column] = true
					out = append(out, column)
				}
			}
		}
		for i := range n.Children {
			walk(n.Children[i])
		}
	}
	walk(sub)
	return out
}
