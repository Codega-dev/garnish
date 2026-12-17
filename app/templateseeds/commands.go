package templateseeds

import (
	"context"
	"fmt"

	"example.com/garnish/app/notify"
	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/core"
)

// Creator creates one live ticket from a seed ticket: parentID is the new
// ID of the seed parent ("" for the epic), assignee the bulk override for
// this key ("" = none). It returns the new ticket ID. Pages bind it to
// ops.CreateTicket plus the assignee update; tests substitute a fake.
type Creator func(ctx context.Context, ticket SeedTicket, parentID, assignee string) (string, error)

// Deps wires template verbs to the world: ProjectDir roots the
// template-seeds folder, SelectedTemplate is the picker's current slug,
// NewSlug prompts for a slug (ok=false means cancelled), GroupID names the
// group cloned tickets land in, Overrides maps seed keys to assignees,
// Create performs live-ticket creation, OpenTemplate navigates to a seed,
// Notify reports outcomes to the shell as toasts.
type Deps struct {
	ProjectDir       func() string
	SelectedTemplate func() string
	NewSlug          func() (string, bool)
	GroupID          func() string
	Overrides        func() map[string]string
	CreateTicket     Creator
	OpenTemplate     func(slug string)
	Notify           notify.Func
}

func (d Deps) dir() string {
	if d.ProjectDir == nil {
		return ""
	}
	return d.ProjectDir()
}

// RegisterCommands declares template.new, template.duplicate, and
// template.instantiate once and binds them at scope (the Templates page in
// production, nil for application-wide in tests). A nil scope binds
// application-wide.
func RegisterCommands(reg *action.Registry, d Deps, scope core.Widget) {
	_ = reg.Declare(action.Action{ID: "template.new", Label: "New template"})
	_ = reg.Declare(action.Action{ID: "template.duplicate", Label: "Duplicate template"})
	_ = reg.Declare(action.Action{ID: "template.instantiate", Label: "Instantiate template"})
	bind := func(id string, run func()) {
		h := action.Handler{Run: func(context.Context, action.Args) (action.Result, error) {
			run()
			return action.Result{}, nil
		}}
		_, _ = reg.Handle(scope, id, h)
		if scope != nil {
			_, _ = reg.Handle(nil, id, h)
		}
	}
	bind("template.new", func() {
			if d.NewSlug == nil {
				d.Notify.Info("template.new", "Cannot prompt for a name here.")
				return
			}
			slug, ok := d.NewSlug()
			if !ok {
				return
			}
			if !validSlug(slug) {
				d.Notify.Error("template.new", fmt.Sprintf("Invalid template name %q.", slug))
				return
			}
			if _, err := Load(d.dir(), slug); err == nil {
				d.Notify.Error("template.new", fmt.Sprintf("Template %q already exists.", slug))
				return
			}
			seed := Seed{{Key: "epic", Title: "Untitled process"}}
			if err := Save(d.dir(), slug, seed); err != nil {
				d.Notify.Error("template.new", "New template failed: "+err.Error())
				return
			}
			if d.OpenTemplate != nil {
				d.OpenTemplate(slug)
			}
			d.Notify.Success("template.new", fmt.Sprintf("Created template %q.", slug))
	})
	bind("template.duplicate", func() {
			var src string
			if d.SelectedTemplate != nil {
				src = d.SelectedTemplate()
			}
			if src == "" {
				d.Notify.Info("template.duplicate", "Select a template first.")
				return
			}
			if d.NewSlug == nil {
				d.Notify.Info("template.duplicate", "Cannot prompt for a name here.")
				return
			}
			dst, ok := d.NewSlug()
			if !ok {
				return
			}
			if !validSlug(dst) {
				d.Notify.Error("template.duplicate", fmt.Sprintf("Invalid template name %q.", dst))
				return
			}
			if _, err := Load(d.dir(), dst); err == nil {
				d.Notify.Error("template.duplicate", fmt.Sprintf("Template %q already exists.", dst))
				return
			}
			seed, err := Load(d.dir(), src)
			if err != nil {
				d.Notify.Error("template.duplicate", "Duplicate failed: "+err.Error())
				return
			}
			if err := Save(d.dir(), dst, seed); err != nil {
				d.Notify.Error("template.duplicate", "Duplicate failed: "+err.Error())
				return
			}
			if d.OpenTemplate != nil {
				d.OpenTemplate(dst)
			}
			d.Notify.Success("template.duplicate", fmt.Sprintf("Duplicated %q as %q.", src, dst))
		})
	bind("template.instantiate", func() {
			var slug string
			if d.SelectedTemplate != nil {
				slug = d.SelectedTemplate()
			}
			if slug == "" {
				d.Notify.Info("template.instantiate", "Select a template first.")
				return
			}
			if d.CreateTicket == nil {
				d.Notify.Info("template.instantiate", "Not connected.")
				return
			}
			seed, err := Load(d.dir(), slug)
			if err != nil {
				d.Notify.Error("template.instantiate", "Instantiate failed: "+err.Error())
				return
			}
			ordered, err := seed.CreateOrder()
			if err != nil {
				d.Notify.Error("template.instantiate", "Instantiate failed: "+err.Error())
				return
			}
			var overrides map[string]string
			if d.Overrides != nil {
				overrides = d.Overrides()
			}
			ids := map[string]string{}
			ctx := context.Background()
			for _, t := range ordered {
				id, err := d.CreateTicket(ctx, t, ids[t.Parent], overrides[t.Key])
				if err != nil {
					d.Notify.Error("template.instantiate", fmt.Sprintf("Instantiated %q: failed on %q: %s.", slug, t.Key, err.Error()))
					return
				}
				ids[t.Key] = id
			}
			d.Notify.Success("template.instantiate", fmt.Sprintf("Instantiated %q: %d tickets.", slug, len(ordered)))
	})
}
