package pages

import (
	"context"
	"encoding/json"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/schemaadmin"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// schemaPlanTimeout bounds one plan or apply round-trip to the server.
const schemaPlanTimeout = 30 * time.Second

// pluginProposalQuery builds the on-demand query for one plugin's proposal.
// The proposal is fetched here and not in the roster projection: one unknown
// field fails the whole roster query on an older server, and the text is
// kilobytes per row. The text it selects is later used byte for byte (see
// reviewPluginSchema). The row's uuid addresses it; an id-less row (rosterKey
// fell back to the name) is addressed by name instead.
func pluginProposalQuery(row pluginConfigRow) string {
	field, val := "id", row.ID
	if row.ID == "" {
		field, val = "name", row.Name
	}
	lit, _ := json.Marshal(val)
	return `{ plugins(filter: {` + field + `: {_eq: ` + string(lit) + `}}) { name status proposedSchema } }`
}

// reviewPluginSchema fetches the selected needs-schema plugin's announced
// proposal and plans it in the plugin's own fragment (the fragment is the
// plugin name), then shows the steps in showSchemaReview. The proposal is
// the decoded GraphQL string handed on byte for byte: no trimming, newline
// normalisation or re-formatting, because the server compares the applied
// fragment text with the proposal and a changed byte leaves the plugin
// needs-schema. A missing or empty proposal, and a fetch or plan failure,
// surface through showAlert and never reach apply.
func (p *Plugins) reviewPluginSchema(id string) {
	if id == "" {
		return
	}
	display := p.displayName(id)
	var row pluginConfigRow
	if rr, ok := p.rows[id]; ok {
		row = rr.row
	} else {
		row = pluginConfigRow{ID: id, Name: id}
	}
	title := "Review schema " + display
	p.setLifecycleBusy(true)
	cfg := appsettings.Load()
	go func() {
		var (
			dsl  string
			name = row.Name
			plan schemaadmin.Result
			none bool
			err  error
		)
		ctx, cancel := context.WithTimeout(context.Background(), schemaPlanTimeout)
		defer cancel()
		raw, err := gql.New(cfg.ServerURL, cfg.DataToken()).Execute(ctx, pluginProposalQuery(row), nil)
		if err == nil {
			var resp struct {
				Plugins []struct {
					Name           string  `json:"name"`
					ProposedSchema *string `json:"proposedSchema"`
				} `json:"plugins"`
			}
			if err = json.Unmarshal(raw, &resp); err == nil {
				if len(resp.Plugins) == 0 || resp.Plugins[0].ProposedSchema == nil || *resp.Plugins[0].ProposedSchema == "" {
					none = true
				} else {
					dsl = *resp.Plugins[0].ProposedSchema
					if resp.Plugins[0].Name != "" {
						name = resp.Plugins[0].Name
					}
				}
			}
		}
		if err == nil && !none {
			var client *schemaadmin.Client
			if client, err = schemaadmin.New(cfg.ServerURL, cfg.DataToken()); err == nil {
				plan, err = client.PlanInFragment(ctx, dsl, name)
			}
		}
		p.enqueue(func() {
			p.setLifecycleBusy(false)
			switch {
			case err != nil:
				p.showAlert(title, "Schema preview failed: "+err.Error())
			case none:
				p.showAlert(title, "The plugin announced no schema proposal.")
			default:
				p.showSchemaReview(name, dsl, plan)
			}
		})
	}()
}

// showSchemaReview opens the review dialog for one planned proposal: the
// collapsed steps (destructive ones marked), a Cancel button and an apply
// button. The dsl is kept as the exact string that was planned and is
// handed to applyPluginSchema unchanged, byte for byte; allowDestructive
// is true only for a destructive plan whose "Apply anyway" was pressed.
func (p *Plugins) showSchemaReview(name, dsl string, plan schemaadmin.Result) {
	p.schemaName = name
	p.schemaDSL = dsl
	p.schemaDestructive = plan.Destructive
	text := "Planned steps:\n" + stepList(plan.Steps)
	if plan.NoOp {
		text = "No migration steps — applying records the proposal so the plugin leaves needs-schema."
	}
	if plan.Destructive {
		text += "\n\nThis plan includes destructive steps (data loss). The schema change can't be undone."
	}
	if body, ok := core.FindByID(p, "plugin-schema-review-steps").(*inputs.Label); ok {
		body.SetText(text)
	}
	if apply, ok := core.FindByID(p, "plugin-schema-review-apply").(*inputs.Button); ok {
		if plan.Destructive {
			errFG := theme.Active().Tokens.Error
			apply.NormalStyle = &render.Style{TextColor: &errFG}
			apply.SetText("Apply anyway")
			apply.SetVariant(theme.ButtonText)
		} else {
			// Clear the destructive plan's error-coloured NormalStyle: the
			// button is persistent, so without this a later non-destructive
			// review would keep the red style from the previous plan.
			apply.NormalStyle = nil
			apply.SetText("Apply")
			apply.SetVariant(theme.ButtonFilled)
		}
	}
	if dlg, ok := core.FindByID(p, "plugin-schema-review").(*dialogs.Dialog); ok {
		dlg.Title = "Review schema — " + name
		dlg.Show(pickerBounds(p))
	}
}

func (p *Plugins) cancelSchemaReview() {
	if dlg, ok := core.FindByID(p, "plugin-schema-review").(*dialogs.Dialog); ok {
		dlg.Close()
	}
}

func (p *Plugins) doSchemaReviewApply() {
	name, dsl, destructive := p.schemaName, p.schemaDSL, p.schemaDestructive
	if dlg, ok := core.FindByID(p, "plugin-schema-review").(*dialogs.Dialog); ok {
		dlg.Close()
	}
	p.applyPluginSchema(name, dsl, destructive)
}

// applyPluginSchema applies the proposal as the plugin's fragment, with the
// lifecycle buttons busy meanwhile. The dsl is the string that was planned,
// sent byte for byte: any change would leave the plugin needs-schema.
// allowDestructive is passed through as the operator confirmed it. Failure
// raises the alert strip; success clears it (warning when the live reload
// needs a restart) and re-pages the roster so the status updates without
// waiting for the live event.
func (p *Plugins) applyPluginSchema(name, dsl string, allowDestructive bool) {
	p.setLifecycleBusy(true)
	cfg := appsettings.Load()
	go func() {
		var res schemaadmin.Result
		client, err := schemaadmin.New(cfg.ServerURL, cfg.DataToken())
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), schemaadmin.ApplyTimeout)
			defer cancel()
			res, err = client.ApplyInFragment(ctx, dsl, name, allowDestructive)
		}
		p.enqueue(func() {
			p.setLifecycleBusy(false)
			if err != nil {
				p.showAlert("Apply schema "+name, "Apply failed: "+err.Error())
				return
			}
			p.clearAlert()
			if res.ReloadRequired {
				msg, _ := applyMessage(res)
				p.showAlert("Apply schema "+name, msg)
			}
			p.reloadRosterRows()
		})
	}()
}
