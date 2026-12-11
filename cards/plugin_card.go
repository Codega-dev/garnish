package cards

import (
	"encoding/json"
	"fmt"
	"strings"

	"example.com/garnish/app/accessrequests"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// PluginCard is the root widget defined by plugin_card.glimmer.go. Build() (in that
// file) lays out the initial child tree; add any extra setup below.
type PluginCard struct {
	*core.BaseWidget

	status    *inputs.Label
	manifest  *inputs.Label
	templates *inputs.Label
	sync      *inputs.Label
	enable    *inputs.Button
	openReq   *inputs.Button
	actions   *inputs.Container
	box       *inputs.Container

	pluginName    string
	openRequestID string

	// OnEnable fires when the admin picks "Enable for group…"; the host
	// page owns the group picker and the /plugins/enable call, so the
	// card only signals intent. OnOpenRequest fires with the open
	// request id when the admin follows the linked request.
	OnEnable      func(plugin string)
	OnOpenRequest func(requestID string)
}

// NewPluginCard constructs a PluginCard: seeds the base widget, runs Build() to install
// the designer-defined layout, then performs any further wiring.
func NewPluginCard() *PluginCard {
	pluginCard := &PluginCard{BaseWidget: core.NewBaseWidget("pluginCard")}
	pluginCard.Build()
	pluginCard.status, _ = core.FindByID(pluginCard, "accessStatus").(*inputs.Label)
	pluginCard.manifest, _ = core.FindByID(pluginCard, "accessManifest").(*inputs.Label)
	pluginCard.templates, _ = core.FindByID(pluginCard, "accessTemplates").(*inputs.Label)
	pluginCard.sync, _ = core.FindByID(pluginCard, "accessSync").(*inputs.Label)
	pluginCard.enable, _ = core.FindByID(pluginCard, "btnEnableGroup").(*inputs.Button)
	pluginCard.openReq, _ = core.FindByID(pluginCard, "btnOpenRequest").(*inputs.Button)
	pluginCard.box, _ = core.FindByID(pluginCard, "accessBox").(*inputs.Container)
	pluginCard.actions, _ = core.FindByID(pluginCard, "accessActions").(*inputs.Container)
	pluginCard.syncAccess(accessPlugin{}, PluginAccess{})
	return pluginCard
}

// accessPlugin carries the plugin row's own columns the card renders.
type accessPlugin struct {
	Name          string
	Status        string
	StatusMessage string
	Declared      []accessrequests.Grant
}

// PluginAccess carries what of the declared manifest is granted: the
// granted and pending grants beside the declared ones, the open request
// linked when one exists, the role templates the plugin ships, and the
// last enable sync preview.
type PluginAccess struct {
	Granted       []accessrequests.Grant
	Pending       []accessrequests.Grant
	Templates     []string
	OpenRequestID string
	CanEnable     bool
	SyncPreview   string
}

func show(w *inputs.Label, text string) {
	if w == nil {
		return
	}
	w.SetText(text)
	w.Base().SetVisible(strings.TrimSpace(text) != "")
}

func showButton(w *inputs.Button, v bool) {
	if w != nil {
		w.Base().SetVisible(v)
	}
}

// SetPlugin renders the plugin row with its access summary: the declared
// manifest and what of it is granted (granted, pending, with the open
// request linked), the needs-permissions status rendered like
// needs-schema (a title-grade state, not a silent badge), the role
// templates it ships, and the enable action. With no open request and no
// enable right, both buttons hide — no dead controls — and the action row hides as a
// unit with them, so no empty row and no stray layout gap remain.
func (card *PluginCard) SetPlugin(row map[string]any, access PluginAccess) {
	plug := accessPlugin{
		Name:          strField(row, "name"),
		Status:        strField(row, "status"),
		StatusMessage: strField(row, "statusMessage"),
		Declared:      decodeGrants(strField(row, "declaredPermissions")),
	}
	card.pluginName = plug.Name
	card.openRequestID = access.OpenRequestID
	card.syncAccess(plug, access)
}

// syncAccess renders the access box from the row and the summary. The
// action row hides as a unit when both buttons hide, so an empty row never
// renders and leaves no stray gap inside the box.
func (card *PluginCard) syncAccess(plug accessPlugin, access PluginAccess) {
	if card.status != nil {
		line := accessStatusLine(plug)
		card.status.SetText(line)
		card.status.Base().SetVisible(strings.TrimSpace(line) != "")
	}
	show(card.manifest, accessManifestLine(plug.Declared, access.Granted, access.Pending))
	show(card.templates, accessTemplatesLine(access.Templates))
	show(card.sync, access.SyncPreview)
	showEnable := access.CanEnable
	showOpen := strings.TrimSpace(access.OpenRequestID) != ""
	showButton(card.enable, showEnable)
	showButton(card.openReq, showOpen)
	if card.actions != nil {
		card.actions.Base().SetVisible(showEnable || showOpen)
	}
	// The box itself hides when every line and the action row hide, so a
	// card with nothing to say renders no empty region.
	if card.box != nil {
		card.box.Base().SetVisible(len(core.VisibleChildren(card.box.Children())) != 0)
	}
}

// accessStatusLine renders the plugin's state with needs-permissions in
// the same slot needs-schema occupies: a title-grade state naming what
// is missing, never a silent badge.
func accessStatusLine(plug accessPlugin) string {
	return PluginStatusLine(plug.Status, plug.StatusMessage)
}

// PluginStatusLine renders a plugin status with needs-permissions in the
// same slot needs-schema occupies: a title-grade state naming what is
// missing, never a silent badge. Shared with the plugins page Access tab
// so both read identically.
func PluginStatusLine(status, message string) string {
	if status == "needs-permissions" {
		if message != "" {
			return "needs-permissions — " + message
		}
		return "needs-permissions — declared manifest exceeds granted"
	}
	if status == "needs-schema" {
		if message != "" {
			return "needs-schema — " + message
		}
		return "needs-schema — vocabulary proposal unapplied"
	}
	if status != "" && status != "ready" {
		return status
	}
	return ""
}

// accessManifestLine names the declared manifest and what of it is
// granted: counts plus the pending rules, so the admin sees the grant
// gap before approving.
func accessManifestLine(declared, granted, pending []accessrequests.Grant) string {
	return PluginManifestLine(declared, granted, pending)
}

// PluginManifestLine names the declared manifest and what of it is
// granted: counts plus the pending rules, so the admin sees the grant
// gap before approving. Shared with the plugins page Access tab.
func PluginManifestLine(declared, granted, pending []accessrequests.Grant) string {
	if len(declared) == 0 && len(granted) == 0 && len(pending) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "manifest %d declared, %d granted", len(declared), len(granted))
	if len(pending) > 0 {
		names := make([]string, 0, len(pending))
		for _, g := range pending {
			names = append(names, g.Action+" "+g.Resource)
		}
		fmt.Fprintf(&b, ", pending: %s", strings.Join(names, ", "))
	}
	return b.String()
}

// accessTemplatesLine lists the role templates the plugin ships for
// /plugins/enable to instantiate per group.
func accessTemplatesLine(templates []string) string {
	return PluginTemplatesLine(templates)
}

// PluginTemplatesLine lists the role templates the plugin ships for
// /plugins/enable to instantiate per group. Shared with the plugins page
// Access tab.
func PluginTemplatesLine(templates []string) string {
	if len(templates) == 0 {
		return ""
	}
	return "templates: " + strings.Join(templates, ", ")
}

func (card *PluginCard) requestEnable() {
	if card.OnEnable != nil && strings.TrimSpace(card.pluginName) != "" {
		card.OnEnable(card.pluginName)
	}
}

func (card *PluginCard) openRequest() {
	if card.OnOpenRequest != nil && strings.TrimSpace(card.openRequestID) != "" {
		card.OnOpenRequest(card.openRequestID)
	}
}

func strField(row map[string]any, key string) string {
	if row == nil {
		return ""
	}
	if v, ok := row[key].(string); ok && v != "" {
		return v
	}
	if v := row[key]; v != nil && fmt.Sprint(v) != "<nil>" {
		if s := fmt.Sprint(v); s != "" {
			return s
		}
	}
	return ""
}

func decodeGrants(raw string) []accessrequests.Grant {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []accessrequests.Grant
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}
