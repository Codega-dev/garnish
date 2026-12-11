package cards

import (
	"fmt"
	"strings"

	"example.com/garnish/app/runsfeed"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// The Training page's step cards share one discipline, kept here: every card
// is refilled from the same run ticket, shows its evidence or says it was not
// reached, and writes every absent number as an em dash — never a zero.

// absent is how a number the record does not carry reads.
const absent = runsfeed.Absent

// alignRight right-aligns the named columns of a Tree. Build declares the
// columns, but the designer's column literal carries no alignment, so the
// number columns are aligned here, where the card owns its tables.
func alignRight(tree *inputs.Tree, cols ...int) {
	if tree == nil {
		return
	}
	all := tree.Columns()
	for _, i := range cols {
		if i >= 0 && i < len(all) {
			all[i].Align = inputs.ColumnAlignRight
		}
	}
	tree.SetColumns(all)
}

// bindGrid binds a grid Tree to the page's corpus source: the Tree pages the
// Family → Domain → Stratum rows itself and takes its columns from the
// source, so a bound grid is never refilled by the card. A nil tree or source
// is skipped, so a renamed grid degrades to a card without it.
func bindGrid(tree *inputs.Tree, src inputs.DataSource) {
	if tree == nil || src == nil {
		return
	}
	tree.SetSource(src)
}

// treeByID resolves a Tree declared by Build, nil when it is absent.
func treeByID(root core.Widget, id string) *inputs.Tree {
	t, _ := core.FindByID(root, id).(*inputs.Tree)
	return t
}

func labelByID(root core.Widget, id string) *inputs.Label {
	l, _ := core.FindByID(root, id).(*inputs.Label)
	return l
}

func chipByID(root core.Widget, id string) *inputs.Chip {
	c, _ := core.FindByID(root, id).(*inputs.Chip)
	return c
}

func alertByID(root core.Widget, id string) *inputs.NotificationList {
	a, _ := core.FindByID(root, id).(*inputs.NotificationList)
	return a
}

func buttonByID(root core.Widget, id string) *inputs.Button {
	b, _ := core.FindByID(root, id).(*inputs.Button)
	return b
}

func linkByID(root core.Widget, id string) *inputs.Link {
	l, _ := core.FindByID(root, id).(*inputs.Link)
	return l
}

// setShown shows or hides the widgets named by id; an absent id is skipped,
// so a renamed control degrades to a card that lacks that piece.
func setShown(root core.Widget, on bool, ids ...string) {
	for _, id := range ids {
		if w := core.FindByID(root, id); w != nil {
			w.Base().SetVisible(on)
		}
	}
}

// gate shows a card's content when its step was reached and the "not
// reached" note otherwise; the content ids are the Build controls the step
// owns.
func gate(root core.Widget, state string, reached bool, content ...string) {
	setShown(root, !reached, state+"-unreached")
	if !reached {
		setShown(root, false, content...)
		return
	}
	setShown(root, true, content...)
}

func setLabelText(l *inputs.Label, text string) {
	if l != nil {
		l.SetText(text)
	}
}

func setChip(c *inputs.Chip, text string) {
	if c != nil {
		c.SetText(text)
	}
}

// setAlert shows an alert with a body at severity, or hides it when on is
// false.
func setAlert(a *inputs.NotificationList, on bool, severity inputs.NoticeSeverity, body string) {
	if a == nil {
		return
	}
	if !on {
		a.Hide()
		return
	}
	a.SetSeverity(severity)
	a.SetBody(body)
	a.Show()
}

// fillTable replaces a table's rows: the first cell of each row is the
// node's label (column 0), the rest its column texts. With no rows it shows
// note in the first column, so an empty table says why rather than reading
// as zeros.
func fillTable(tree *inputs.Tree, rows [][]string, note string) {
	if tree == nil {
		return
	}
	root := &inputs.TreeNode{Expanded: true}
	if len(rows) == 0 {
		root.Children = []*inputs.TreeNode{{Label: note}}
		tree.SetRoot(root)
		return
	}
	for _, r := range rows {
		node := &inputs.TreeNode{Label: r[0], Texts: append([]string{""}, r[1:]...)}
		root.Children = append(root.Children, node)
	}
	tree.SetRoot(root)
}

// score3 renders a score at three places, an absent one as an em dash.
func score3(p *float64) string {
	if p == nil {
		return absent
	}
	return fmt.Sprintf("%.3f", *p)
}

func dash(s string) string {
	if strings.TrimSpace(s) == "" {
		return absent
	}
	return s
}

// count renders a row count.
func count(n int) string { return fmt.Sprintf("%d", n) }
