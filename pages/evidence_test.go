package pages

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// A folder file with an Evidence node stages the ticket's finding through
// the shared content builder: selecting the row fills the host, with no
// fetch and no server behind it.
func TestFolderPanel_EvidenceStagesFinding(t *testing.T) {
	dir := viewFixtureDir(t, "mci")
	raw := `package views

//go:build ignore

import "github.com/ricochet2200/glimmer/inputs"

func (e *Evidencekind) Build() {
	root := inputs.NewContainer("root")
	t := inputs.NewLabel("t", "")
	root.AddChild(t)
	evidence := NewEvidence("evidence")
	root.AddChild(evidence)
	e.AddChild(root)
}

const EvidencekindBindings = ` + "`" + `{
  "Records": [{"Target": "root",
    "Fields": [{"Target": "t", "Column": "title"}]}]
}` + "`" + `
`
	if err := os.WriteFile(filepath.Join(dir, "evidencekind.glimmer.go"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	prevTheme := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prevTheme) })
	prevSurvey := TicketViewSource
	TicketViewSource = ticketViewsFromFiles
	t.Cleanup(func() { TicketViewSource = prevSurvey })
	prevAuto := ticketChatAutoConnect
	ticketChatAutoConnect = false
	t.Cleanup(func() { ticketChatAutoConnect = prevAuto })

	page := NewTickets()
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no Tree1 on the page")
	}
	tree.SetSource(nil)
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		{Label: "b", Record: map[string]any{
			"id": "b-1", "kind": "evidencekind", "title": "Leak",
			"data": map[string]any{"message": "pool grows per request", "rule": "leak"},
		}},
	}})
	page.selectTicket("b-1")

	deadline := time.Now().Add(10 * time.Second)
	for {
		page.drain()
		if gv, _ := core.FindByID(page, "desc-evidencekind").(*cards.GlimmerView); gv != nil {
			host, _ := core.FindByID(gv, "desc-evidencekind/evidence").(*inputs.Container)
			if host != nil && len(host.Children()) > 0 {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("evidence host never staged the finding")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
