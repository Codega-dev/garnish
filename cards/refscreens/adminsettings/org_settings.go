package adminsettings

import (
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
)

// orgName is the sample organisation's display name; the delete dialog asks the
// user to type it back.
const orgName = "Northwind"

// OrgSettings is the organisation settings page: grouped settings navigation
// on the left, titled sections (Profile, Preferences, Danger zone) in a
// bounded column on the right, and a type-to-confirm delete dialog. Its child
// tree is declared in org_settings.glimmer.go.
//
// **invariant:** NewOrgSettings always returns a fully built page — Build has
// run, so a caller never sees an empty tree.
// **invariant:** the Save button is enabled exactly while a profile field
// differs from the last saved value (dirty); the delete button is enabled
// exactly while the typed text equals orgName.
type OrgSettings struct {
	*core.BaseWidget

	dirty     bool
	navPicked bool
	archived  bool
}

// NewOrgSettings builds the page. Nullary, so the designer canvas can
// construct it.
func NewOrgSettings() *OrgSettings {
	s := &OrgSettings{BaseWidget: core.NewBaseWidget("settings")}
	s.Build()
	s.wire()
	return s
}

// navItem is one row of the settings navigation: a section heading or a page.
type navItem struct {
	Key, Label, Icon string
	Heading          bool
}

var navItems = []navItem{
	{"h-org", "Organisation", "", true},
	{"general", "General", "settings", false},
	{"h-access", "Access", "", true},
	{"members", "Members", "group", false},
	{"teams", "Teams", "hub", false},
	{"roles", "Roles", "key", false},
	{"h-security", "Security", "", true},
	{"auth", "Authentication", "lock", false},
	{"audit", "Audit log", "history", false},
	{"h-billing", "Billing", "", true},
	{"plans", "Plans and invoices", "description", false},
	{"h-integrations", "Integrations", "", true},
	{"apps", "Connected apps", "extension", false},
}

// NavSourceColumns is the design-time column menu for NavSource.
func (s *OrgSettings) NavSourceColumns() []inputs.TreeColumn {
	return []inputs.TreeColumn{{Title: "Section", Field: "label"}}
}

// NavSource is the "Function Call" source the settings navigation binds to:
// section headings are Subheader rows, pages are icon rows.
func (s *OrgSettings) NavSource() inputs.DataSource {
	return &inputs.SliceSource[navItem]{
		Items: navItems,
		Key:   func(n navItem) inputs.RowKey { return inputs.RowKey(n.Key) },
		Row: func(n navItem) inputs.Row {
			return inputs.Row{
				Key: inputs.RowKey(n.Key), Label: n.Label, Icon: n.Icon, Subheader: n.Heading,
				Texts:  []string{n.Label},
				Record: map[string]any{"label": n.Label, "key": n.Key},
			}
		},
	}
}

// wire attaches what has no statement form in Build: the slug's fixed prefix
// adornment (TextInput.StartAdornment is a widget, which the reader cannot
// model) and the initially selected navigation row (a Tree has no selected-key
// field). Every signal subscription is in Build's Wires.
func (s *OrgSettings) wire() {
	if slug, ok := core.FindByID(s, "settings-slug").(*inputs.TextInput); ok {
		// conformance:ignore go-built-cells -- reference screen wire(): StartAdornment has no .glimmer.go statement form the reader can model
		slug.StartAdornment = inputs.NewLabel("", "app.example.com/")
	}
	s.pickNav()
}

// pickNav selects the General row. A source-fed Tree has no Root(); its rows
// are the visible nodes, and a SliceSource has them as soon as bindData ran.
func (s *OrgSettings) pickNav() {
	nav, ok := core.FindByID(s, "settings-nav-list").(*inputs.Tree)
	if !ok || s.navPicked {
		return
	}
	for _, n := range nav.VisibleNodes() {
		if k, _ := n.Record["key"].(string); k == "general" {
			nav.Select(n)
			s.navPicked = true
			return
		}
	}
}

func (s *OrgSettings) saveButton() *inputs.Button {
	b, _ := core.FindByID(s, "settings-save").(*inputs.Button)
	return b
}

// markDirty enables Save once any profile field has been edited.
func (s *OrgSettings) markDirty() {
	s.dirty = true
	if b := s.saveButton(); b != nil {
		b.Enabled = true
		b.Repaint()
	}
}

// onProfileChanged is the shared handler for the profile text fields.
func (s *OrgSettings) onProfileChanged(string) { s.markDirty() }

// save commits the profile and disables Save again.
func (s *OrgSettings) save() {
	s.dirty = false
	if b := s.saveButton(); b != nil {
		b.Enabled = false
		b.Repaint()
	}
}

// savedProfile is the last saved Profile section; Discard puts it back.
var savedProfile = map[string]string{
	"settings-name":        "Northwind",
	"settings-slug":        "northwind",
	"settings-description": "Northwind builds small tools for independent coffee roasters.",
}

// discard reverts the Profile fields to the saved values and disables Save.
func (s *OrgSettings) discard() {
	for id, v := range savedProfile {
		if t, ok := core.FindByID(s, id).(*inputs.TextInput); ok {
			t.SetText(v)
		}
	}
	s.save()
}

// on2FAChanged states the effect of the two-factor switch in its help text.
func (s *OrgSettings) on2FAChanged(i int) {
	text := "Members can sign in with a password alone."
	if i == 1 {
		text = "Members without two-factor are asked to set it up at their next sign-in."
	}
	if l, ok := core.FindByID(s, "settings-2fa-help").(*inputs.Label); ok {
		l.SetText(text)
	}
}

// onNotifyChanged enables the nested notification options only while the
// parent "Email notifications" box is checked.
func (s *OrgSettings) onNotifyChanged(sel []int) {
	s.setEnabled("settings-notify-children", len(sel) > 0)
}

// onPushChanged does the same for the push options.
func (s *OrgSettings) onPushChanged(sel []int) { s.setEnabled("settings-push-children", len(sel) > 0) }

func (s *OrgSettings) setEnabled(id string, on bool) {
	if c, ok := core.FindByID(s, id).(*inputs.Checkbox); ok {
		c.Enabled = on
		c.Repaint()
	}
}

// toggleArchive archives or restores the organisation: the banner shows while
// archived and the button offers the way back.
func (s *OrgSettings) toggleArchive() {
	s.archived = !s.archived
	if banner := core.FindByID(s, "settings-archived"); banner != nil {
		banner.Base().SetVisible(s.archived)
	}
	if btn, ok := core.FindByID(s, "settings-danger-archive-btn").(*inputs.Button); ok {
		btn.Text = "Archive"
		if s.archived {
			btn.Text = "Unarchive"
		}
		btn.Repaint()
	}
	s.Repaint()
}

func (s *OrgSettings) openDelete() {
	if d, ok := core.FindByID(s, "settings-delete-dialog").(*dialogs.Dialog); ok {
		d.OpenIn(s)
	}
}

func (s *OrgSettings) closeDelete() {
	if d, ok := core.FindByID(s, "settings-delete-dialog").(*dialogs.Dialog); ok {
		d.Close()
	}
}

// typeDeleteName sets the confirmation field's text (the test's stand-in for
// typing) and applies the same enable rule the field's change handler does.
func (s *OrgSettings) typeDeleteName(v string) {
	if t, ok := core.FindByID(s, "settings-delete-confirm").(*inputs.TextInput); ok {
		t.SetText(v)
	}
	s.onDeleteTyped(v)
}

// onDeleteTyped enables the red delete button only on an exact name match.
func (s *OrgSettings) onDeleteTyped(v string) {
	if b, ok := core.FindByID(s, "settings-delete-go").(*inputs.Button); ok {
		b.Enabled = strings.TrimSpace(v) == orgName
		b.Repaint()
	}
}

// confirmDelete closes the dialog; a real app would call the API here.
func (s *OrgSettings) confirmDelete() { s.closeDelete() }
