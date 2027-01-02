package pages

import (
	"strings"
	"time"

	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// designPollEvery bounds how often an active design tab whose round is
// running is re-read.
const designPollEvery = 3 * time.Second

// designKindIcon names the tab icon for a design kind: description for
// page, widgets for widget, label for card.
func designKindIcon(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "page":
		return "description"
	case "widget":
		return "widgets"
	case "card":
		return "label"
	}
	return ""
}

// designRowName reads a row's display name.
func designRowName(row map[string]any) string {
	if row == nil {
		return ""
	}
	if name, ok := row["name"].(string); ok {
		return strings.TrimSpace(name)
	}
	return ""
}

// OpenDesignTab opens id in a designer-canvas-tabs tab whose page is a
// *cards.DesignTicketPanel showing that design, or selects the tab
// already open for id. With a row it routes as the designs list does:
// SetRow, then SetRecordID for a page-model or undecided row. With a nil
// row it loads by id. The tab title is the design's name ("Design" until
// known) and its icon is the kind icon. Publishes raiseRequested like
// OpenCanvasTab.
func (d *Designer) OpenDesignTab(id string, row map[string]any) {
	if d.canvasTabs == nil || strings.TrimSpace(id) == "" {
		return
	}
	id = strings.TrimSpace(id)
	if d.designTabs != nil {
		if panel, ok := d.designTabs[id]; ok && panel != nil {
			for i := 0; i < d.canvasTabs.Stack().Count(); i++ {
				if d.canvasTabs.Stack().PageAt(i) == core.Widget(panel) {
					d.canvasTabs.Select(i)
					d.activateCanvasTab(i)
					d.raiseRequested.Publish(struct{}{})
					return
				}
			}
		}
	}
	panel := cards.NewDesignTicketPanel()
	if pv := panel.Page(); pv != nil {
		pv.OnOpenCanvas = d.OpenCanvasTab
	}
	name := designRowName(row)
	if name == "" {
		name = "Design"
	}
	idx := d.addCanvasTab(name, panel)
	if kind, ok := row["designKind"].(string); ok {
		if icon := designKindIcon(kind); icon != "" {
			d.canvasTabs.SetTabIcon(idx, icon)
		}
	}
	if d.designTabs == nil {
		d.designTabs = map[string]*cards.DesignTicketPanel{}
	}
	d.designTabs[id] = panel
	if row != nil {
		panel.SetRow(row)
		if cards.IsPageModelRow(row) || cards.RouteUndecided(row) {
			panel.SetRecordID(id)
		}
	} else {
		panel.SetRecordID(id)
	}
	d.canvasTabs.Select(idx)
	d.activateCanvasTab(idx)
	d.syncCanvasPlaceholder()
	d.raiseRequested.Publish(struct{}{})
}

// ActiveDesign returns the active tab's *cards.DesignTicketPanel, nil
// when the active tab is a file or no tab is open.
func (d *Designer) ActiveDesign() *cards.DesignTicketPanel {
	if d.canvasTabs == nil || d.canvasTabs.Active() < 0 {
		return nil
	}
	if panel, ok := d.canvasTabs.Stack().PageAt(d.canvasTabs.Active()).(*cards.DesignTicketPanel); ok {
		return panel
	}
	return nil
}

// pumpDesignTabs pumps every open design tab's panel so queued results
// land, and polls only the active design tab while its round runs.
func (d *Designer) pumpDesignTabs() {
	if d.designTabs == nil {
		return
	}
	for _, panel := range d.designTabs {
		if panel != nil {
			panel.Update()
		}
	}
	active := d.ActiveDesign()
	if active == nil || time.Since(d.lastDesignPoll) < designPollEvery {
		return
	}
	d.lastDesignPoll = time.Now()
	if active.Board().Running() {
		active.RefreshRunning()
	}
}

// designActivated opens the design tab for a designs-list row activation.
func (d *Designer) designActivated(row map[string]any) {
	id := ""
	if row != nil {
		if v, ok := row["id"].(string); ok {
			id = v
		}
	}
	if id == "" {
		return
	}
	d.OpenDesignTab(id, row)
}

// populateSideTabs resolves the right-hand strip and hides its New design
// tab until a new-design request shows it. The hide is runtime state, not
// declared in Build: the emitter does not model SetTabHidden. The
// designs-list subscriptions live in Build() as wires; this only resolves
// the strip handle and the Notes tab's list card.
func (d *Designer) populateSideTabs() {
	if w, ok := core.FindByID(d, "canvas-page-side-tabs").(*inputs.TabView); ok && w != nil {
		d.sideTabs = w
		d.sideTabs.SetTabHidden(d.sideTabs.RailLen()-1, true)
	}
	d.notesList, _ = core.FindByID(d, "design-notes").(*cards.NotesList)
	d.watchNotesActivated()
	if idx := d.sideNotesIndex(); idx >= 0 {
		d.sideTabs.SetTabHidden(idx, true)
	}
}

// sideNotesIndex returns the header index of the strip's Notes tab, -1
// when the strip has none.
func (d *Designer) sideNotesIndex() int {
	if d.sideTabs == nil {
		return -1
	}
	for i := 0; i < d.sideTabs.RailLen(); i++ {
		if btn := d.sideTabs.HeaderButton(i); btn != nil && btn.Text == "Notes" {
			return i
		}
	}
	return -1
}

// refreshDesignNotes shows the active design's open notes in the Notes tab
// and its count badge, and follows that panel's notes-changed signal. With
// no active design the list and badge are empty.
func (d *Designer) refreshDesignNotes() {
	if d.ActiveDesign() == nil && d.fileNotesVisible() {
		d.refreshFileNotes()
		return
	}
	panel := d.ActiveDesign()
	if panel != d.notesPanel {
		if d.notesUnsub != nil {
			d.notesUnsub()
			d.notesUnsub = nil
		}
		d.notesPanel = panel
		if panel != nil {
			d.notesUnsub = d.watchDesignNotes(panel, func() { d.refreshDesignNotes() })
		}
	}
	var rows []cards.NoteRow
	if panel != nil {
		rows = panel.OpenNotes()
	}
	if d.notesList != nil {
		d.notesList.SetNotes(rows)
	}
	if idx := d.sideNotesIndex(); idx >= 0 {
		d.sideTabs.SetTabBadgeCount(idx, len(rows))
	}
}

// noteActivated jumps to a note picked in the Notes tab: the active design
// selects that board or alternative and opens its mark's note box, or a
// file tab's note opens its mark's box on the canvas.
func (d *Designer) noteActivated(row cards.NoteRow) {
	if panel := d.ActiveDesign(); panel != nil {
		panel.ShowNote(row.Alt, row.Mark)
		return
	}
	if fn := d.activeFileNotes(); fn != nil {
		if node := fn.NoteNode(row.Mark); node != "" && d.canvas != nil {
			d.canvas.ShowNode(node)
			d.refreshParts()
			fn.Update() // its mark shows with it
		}
		fn.ShowNote(row.Mark)
	}
}

// syncSideTabsForActiveTab applies the strip rule for the active tab:
// with a design tab active the Inspector, Widgets, Connect and Variants
// tabs are hidden, the Notes tab is shown and Chat is selected if a hidden
// tab was selected; with a file tab or no tab the four show again and
// Notes hides (selecting Chat if Notes was active), leaving any other
// selected tab alone. The Notes list and badge follow the active design.
func (d *Designer) syncSideTabsForActiveTab() {
	if d.sideTabs == nil {
		return
	}
	designActive := d.ActiveDesign() != nil
	chatIdx := -1
	for i := 0; i < d.sideTabs.RailLen(); i++ {
		if btn := d.sideTabs.HeaderButton(i); btn != nil && btn.Text == "Chat" {
			chatIdx = i
			break
		}
	}
	wasHidden := false
	notesWasHidden := false
	for i := 0; i < d.sideTabs.RailLen(); i++ {
		btn := d.sideTabs.HeaderButton(i)
		if btn == nil {
			continue
		}
		switch btn.Text {
		case "Inspector", "Widgets", "Connect", "Variants":
			if designActive {
				if d.sideTabs.Active() == i {
					wasHidden = true
				}
				d.sideTabs.SetTabHidden(i, true)
			} else {
				d.sideTabs.SetTabHidden(i, false)
			}
		case "Notes":
			if designActive || d.fileNotesVisible() {
				d.sideTabs.SetTabHidden(i, false)
			} else {
				if d.sideTabs.Active() == i {
					notesWasHidden = true
				}
				d.sideTabs.SetTabHidden(i, true)
			}
		}
	}
	if designActive && wasHidden && chatIdx >= 0 {
		d.sideTabs.Select(chatIdx)
	}
	if !designActive && notesWasHidden && chatIdx >= 0 {
		d.sideTabs.Select(chatIdx)
	}
	d.refreshDesignNotes()
	d.refreshLinkDesignWatch()
}

// showNewDesignTab shows the strip's New design tab and selects it; it
// stays shown until garnish closes.
func (d *Designer) showNewDesignTab() {
	if d.sideTabs == nil {
		return
	}
	for i := 0; i < d.sideTabs.RailLen(); i++ {
		if btn := d.sideTabs.HeaderButton(i); btn != nil && btn.Text == "New design" {
			d.sideTabs.SetTabHidden(i, false)
			d.sideTabs.Select(i)
			return
		}
	}
}
