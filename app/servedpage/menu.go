package servedpage

import (
	"cmp"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
)

// Choice is an entry of a wire's Menu. Its Args, like those of Text, Detail and When, are
// of the row that the menu was opened on.
type Choice struct {
	Label  string
	Text   *Arg // in place of Label
	Detail *Arg // a second, quieter line
	Icon   string
	// When has the entry be there only where it holds something.
	When *Arg
	// Command is what it runs, as a Wire's. Without one it is a line to read.
	Command string
	Args    []Arg
	Confirm *Confirm
	Then    Steps
}

// wire is the choice as a wire of the menu's sender.
func (c Choice) wire(w Wire) Wire {
	return Wire{SenderID: w.SenderID, Signal: w.Signal, Command: c.Command, Args: c.Args, Confirm: c.Confirm, Then: c.Then}
}

// offer opens the menu of w beside its sender, or the cell that was clicked. Where there
// is nothing to choose it does nothing.
func (s *scope) offer(w Wire, row *inputs.RowActivated) {
	says := func(a *Arg) string {
		if a == nil {
			return ""
		}
		return text(s.args([]Arg{*a}, row)[cmp.Or(a.Name, "0")])
	}
	var items []menus.MenuItem
	for _, c := range w.Menu {
		if c.When != nil && !holds(s.args([]Arg{*c.When}, row)[cmp.Or(c.When.Name, "0")]) {
			continue
		}
		item := menus.MenuItem{Label: cmp.Or(says(c.Text), c.Label), Detail: says(c.Detail), IconName: c.Icon, Disabled: c.Command == ""}
		if !item.Disabled {
			item.OnClick = func() { s.run(c.wire(w), row) }
		}
		items = append(items, item)
	}
	var at core.Widget = s.cell
	if at == nil {
		at = s.find(w.SenderID)
	}
	if len(items) == 0 || at == nil {
		return
	}
	if s.View.menu == nil {
		s.View.menu = inputs.NewMenu(s.View.ID()+"-menu", nil)
	}
	s.View.menu.SetItems(items)
	s.View.menu.ShowAnchored(at)
}
