package pages

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"example.com/garnish/app/accessrequests"
	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/models/datasetio"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// pluginAccessClient builds the accessrequests client from app settings.
func (plugins *Plugins) pluginAccessClient() (*accessrequests.Client, error) {
	cfg := appsettings.Load()
	return accessrequests.New(cfg.ServerURL, cfg.DataToken())
}

// accessSelectedName reports the roster-picked plugin's name.
func (plugins *Plugins) accessSelectedName() string {
	tree, _ := core.FindByID(plugins, "Tree1").(*inputs.Tree)
	if tree == nil {
		return ""
	}
	return tree.SelectedRowField("name")
}

// refreshAccessTab renders the Access tab for the picked plugin: the
// declared manifest and what of it is granted (granted, pending, with the
// open request linked), the needs-permissions status rendered like
// needs-schema, and the role templates it ships.
func (plugins *Plugins) refreshAccessTab() {
	name := plugins.accessSelectedName()
	status, _ := core.FindByID(plugins, "accessStatus").(*inputs.Label)
	manifest, _ := core.FindByID(plugins, "accessManifest").(*inputs.Label)
	templates, _ := core.FindByID(plugins, "accessTemplates").(*inputs.Label)
	sync, _ := core.FindByID(plugins, "accessSync").(*inputs.Label)
	open, _ := core.FindByID(plugins, "openRequestBtn").(*inputs.Button)
	enable, _ := core.FindByID(plugins, "enableGroupBtn").(*inputs.Button)
	if strings.TrimSpace(name) == "" {
		setAccessText(status, "")
		setAccessText(manifest, "")
		setAccessText(templates, "")
		setAccessText(sync, "")
		if open != nil {
			open.Base().SetVisible(false)
		}
		if enable != nil {
			enable.Base().SetVisible(false)
		}
		return
	}
	client, err := plugins.pluginAccessClient()
	if err != nil {
		setAccessText(status, "not connected")
		return
	}
	// The fetch runs off the UI goroutine; what it found is applied back on
	// it (enqueue, drained each frame), never from here: the labels and
	// buttons are read by layout and draw while the fetch is in flight.
	go func() {
		sum, err := client.PluginSummary(context.Background(), name)
		plugins.enqueue(func() {
			// A newer pick owns the tab; this answer is for a row no longer shown.
			if plugins.accessSelectedName() != name {
				return
			}
			if err != nil {
				setAccessText(status, "load failed")
				return
			}
			setAccessText(status, cards.PluginStatusLine(sum.Status, sum.StatusMessage))
			setAccessText(manifest, cards.PluginManifestLine(sum.Declared, sum.Granted, sum.Pending))
			names := make([]string, 0, len(sum.Templates))
			for _, t := range sum.Templates {
				names = append(names, t.Name)
			}
			setAccessText(templates, cards.PluginTemplatesLine(names))
			if open != nil {
				open.Base().SetVisible(strings.TrimSpace(sum.OpenRequestID) != "")
			}
			// A plugin with no role templates has nothing to enable for a
			// group (omni refuses it), so the button is not offered.
			if enable != nil {
				enable.Base().SetVisible(len(sum.Templates) > 0)
			}
		})
	}()
}

func setAccessText(label *inputs.Label, text string) {
	if label == nil {
		return
	}
	label.SetText(text)
	label.Base().SetVisible(strings.TrimSpace(text) != "")
}

// openPluginRequest opens the approval card for the picked plugin's open
// request: the plugin's current grants beside the asked ones, approved or
// denied through the same card the approvals page shows.
func (plugins *Plugins) openPluginRequest() {
	name := plugins.accessSelectedName()
	if strings.TrimSpace(name) == "" {
		return
	}
	client, err := plugins.pluginAccessClient()
	if err != nil {
		return
	}
	go func() {
		sum, err := client.PluginSummary(context.Background(), name)
		if err != nil || strings.TrimSpace(sum.OpenRequestID) == "" {
			return
		}
		plugins.enqueue(func() {
			dlg, _ := core.FindByID(plugins, "plugin-request-dialog").(*dialogs.Dialog)
			if dlg == nil {
				return
			}
			card, _ := core.FindByID(dlg, "access-request-card").(*cards.AccessRequestCard)
			if card == nil {
				return
			}
			card.SetRecordID(sum.OpenRequestID)
			dlg.Show(pickerBounds(plugins))
		})
	}()
}

// pluginRequestDecided closes the request's dialog and reads the plugin's
// access again, so the tab stops offering the request.
func (plugins *Plugins) pluginRequestDecided() {
	if dlg, _ := core.FindByID(plugins, "plugin-request-dialog").(*dialogs.Dialog); dlg != nil {
		dlg.Close()
	}
	plugins.refreshAccessTab()
}

// openEnableDialog opens "Enable for group…": it picks a group the caller
// can administer and calls /plugins/enable, instantiating the plugin's
// role templates there. A re-enable shows what the sync would add and
// remove before the admin confirms, and reports the synced counts after.
func (plugins *Plugins) openEnableDialog() {
	name := plugins.accessSelectedName()
	if strings.TrimSpace(name) == "" {
		return
	}
	client, err := plugins.pluginAccessClient()
	if err != nil {
		return
	}
	go func() {
		sum, err := client.PluginSummary(context.Background(), name)
		if err != nil {
			return
		}
		groupList, err := client.ListGroups(context.Background())
		if err != nil {
			return
		}
		plugins.enqueue(func() { plugins.enableDialog(client, sum, groupList) })
	}()
}

// enableForm is the body of the enable dialog: the plugin's templates, the
// group picker, and an error notice for a refused enable.
//
// **invariant:** the picker's own selection is the only record of the
// chosen group, so what the trigger shows and what Enable sends are the
// same thing. A sole group is chosen for the admin; with several, none is,
// because enabling a module grants roles. The sync preview is the picker's
// helper text and a missing choice is the picker's error text.
type enableForm struct {
	body      *PluginEnableForm
	picker    *inputs.ComboBox
	failure   *inputs.Notice
	templates int
}

func newEnableForm(sum *accessrequests.PluginSummary, groupList []accessrequests.Group) *enableForm {
	f := &enableForm{templates: len(sum.Templates)}
	f.body = NewPluginEnableForm()
	info, _ := core.FindByID(f.body, "plugin-enable-info").(*inputs.Label)
	f.picker, _ = core.FindByID(f.body, "plugin-enable-group-picker").(*inputs.ComboBox)
	f.failure, _ = core.FindByID(f.body, "plugin-enable-failure").(*inputs.Notice)
	names := make([]string, 0, len(sum.Templates))
	for _, t := range sum.Templates {
		names = append(names, t.Name)
	}
	info.SetText(cards.PluginTemplatesLine(names))

	opts := make([]inputs.ComboOption, 0, len(groupList))
	for _, g := range groupList {
		opts = append(opts, inputs.ComboOption{Value: g.ID, Label: g.Name})
	}
	f.picker.SetOptionPairs(opts)
	f.picker.SetVisible(len(opts) > 0) // declared hidden until it has groups
	// A Select shows its first option until told otherwise. With one group
	// that is the only choice, so keep it; with several, make the admin pick.
	if len(groupList) != 1 {
		f.picker.ClearSelection()
	}
	f.picker.SubscribeChanged(func(inputs.ComboChangeEvent) { f.syncPicker() })
	f.syncPicker() // preview a pre-chosen sole group
	return f
}

// syncPicker clears the error state and previews the sync for the chosen
// group as the picker's helper text.
func (f *enableForm) syncPicker() {
	trigger := f.picker.Trigger()
	trigger.SetError(false)
	trigger.SetErrorText("")
	f.failure.Base().SetVisible(false)
	sel := f.picker.Selection()
	if len(sel) == 0 {
		f.picker.SetHelperText("")
		return
	}
	f.picker.SetHelperText("Syncs " + previewCount(f.templates) + " into " + f.picker.Options()[sel[0]] + "; memberships are untouched")
}

// groupID returns the chosen group, or marks the picker in error and
// reports false when none is chosen.
func (f *enableForm) groupID() (string, bool) {
	id := strings.TrimSpace(f.picker.Value())
	if id == "" {
		if len(f.picker.Options()) == 0 { // the picker is hidden: say so in the notice
			f.fail(errors.New("there are no groups to enable it for"))
			return "", false
		}
		trigger := f.picker.Trigger()
		trigger.SetErrorText("Choose a group")
		trigger.SetError(true)
		return "", false
	}
	return id, true
}

// fail shows a refused enable in the error notice.
func (f *enableForm) fail(err error) {
	f.failure.SetBody("Enable failed: " + err.Error())
	f.failure.Base().SetVisible(true)
}

// enableDialog builds the group picker: choosing a group previews the
// sync (the templates it would instantiate), and confirming enables the
// module there.
func (plugins *Plugins) enableDialog(client *accessrequests.Client, sum *accessrequests.PluginSummary, groupList []accessrequests.Group) {
	dlg := dialogs.NewDialog("plugin-enable-group")
	dlg.Title = "Enable " + sum.Name + " for a group"
	dlg.SetParent(plugins)
	form := newEnableForm(sum, groupList)
	dlg.SetContent(form.body)

	cancel := inputs.NewButton("plugin-enable-cancel", "Cancel")
	cancel.SetVariant(theme.ButtonText)
	cancel.SubscribeClicked(func() { dlg.Close() })
	confirm := inputs.NewButton("plugin-enable-confirm", "Enable")
	confirm.SetVariant(theme.ButtonFilled)
	confirm.SubscribeClicked(func() {
		groupID, ok := form.groupID()
		if !ok {
			return
		}
		go func() {
			res, err := client.EnablePlugin(context.Background(), sum.Name, groupID)
			plugins.enqueue(func() {
				if err != nil {
					form.fail(err)
					return
				}
				syncLabel, _ := core.FindByID(plugins, "accessSync").(*inputs.Label)
				setAccessText(syncLabel, accessrequests.EnablePreviewLine(res))
				dlg.Close()
				plugins.refreshAccessTab()
			})
		}()
	})
	dlg.AddAction(cancel)
	dlg.AddAction(confirm)
	dlg.Show(pickerBounds(plugins))
}

func previewCount(n int) string {
	if n == 1 {
		return "1 template"
	}
	return fmt.Sprintf("%d templates", n)
}

func init() {
	datasetio.RegisterFunc(datasetio.FuncDef{
		Name:    "pluginTrustWord",
		Args:    []string{"string"},
		Returns: "string",
		GoName:  "pluginTrustWord",
		Call: func(args []any) (any, error) {
			v, _ := args[0].(string)
			return pluginTrustWord(v), nil
		},
	})
}

// pluginTrustWord says the plugin's verdict beside its Enabled switch. An
// approved plugin may connect; its permissions are a separate request, so
// "approved" there read as if that request had been approved too.
func pluginTrustWord(verdict string) string {
	if verdict == "approved" {
		return "trusted"
	}
	return verdict
}
