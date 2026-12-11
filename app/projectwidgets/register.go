package projectwidgets

import (
	"strconv"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/review"
	"example.com/garnish/app/sourcetrip"
	"example.com/garnish/cards"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
)

// The review loop's resolver learns the project-widget names at LINK time,
// not at RegisterAll time. The supervisor half of the review loop (sync,
// shadow generation) runs before any Designer is wired, so a deposit that
// waited for RegisterAll would leave the supervisor unable to resolve
// garnish/widgets/font_card — shadows for garnish widgets silently never
// generated, while the GUI half resolved the same components fine.
func init() {
	for name := range Builders {
		review.RegisterProjectWidget(name)
	}
}

// RegisterAll registers each entry in Builders (emitted by
// cmd/genprojectwidgets) as a catalog Entry. Once registered, project
// widgets become first-class palette/drop targets — Canvas.instantiate's
// existing registry.Get(typ) lookup resolves them naturally, and
// goread.Parse can recognise widgets.New<Name>() calls in saved pages.
//
// Driving registration off Builders rather than off LoadProjectWidgets'
// section tree avoids a chicken-and-egg ordering: pages saved by the
// designer reference widgets.New<Name>() in their .glimmer.go files, and
// goread.Parse needs the catalog entry to exist BEFORE it parses those
// files. Builders is generated, so the names are known without any
// parsing step.
//
// Project widgets are opaque atoms: AcceptsChildren is false, and the
// widget tree New<Name>() builds is treated as a single canvas node with
// internal IDs the user can't address from the parent canvas. To edit a
// project widget's contents, open its source file (the .glimmer.go in
// widgets/) directly.
//
// If a project widget's Name collides with a glimmer-side catalog Type
// (e.g. "Button"), the registration is skipped so we never shadow a
// built-in. A name already in the catalog under this widget's OWN package is
// not a collision — see builderQualifier.
func RegisterAll(reg *catalog.Registry) {
	registerBuiltinGarnishWidgets(reg)
	for name := range Builders {
		name := name // capture for the closures
		qualifier := builderQualifier(name)
		if existing := reg.Get(name); existing != nil {
			// Two very different reasons the name can already be here.
			//
			// A glimmer built-in of the same name: leave it completely alone,
			// or dropping the original widget becomes impossible.
			//
			// This same widget, self-registered from its own package with a
			// richer entry (its ConfigFields, its doc): keep that entry, but
			// still complete the registrations below. Skipping them left the
			// widget absent from sourcetrip, so the emitter fell through to
			// the generic path and wrote `cards.NewFontCard("fontCard")` —
			// an argument the no-arg constructor doesn't take, in a file
			// missing the import as well. A page carrying one saved to source
			// that would not compile.
			if existing.Qualifier != qualifier {
				continue
			}
		} else {
			reg.Register(buildEntry(name))
		}
		// The review loop resolves a bug's component to a widget name; without
		// this deposit a bug about a garnish widget (garnish/widgets/font_card)
		// resolves to nothing and silently never badges. review keeps its own
		// tiny registry because it cannot import this package — projectwidgets
		// builds real widgets, and the widgets package already imports review.
		review.RegisterProjectWidget(name)
		// Also register with sourcetrip so the canvas/round-trip generic
		// pipeline (which doesn't read the catalog Entry's Construct /
		// EmitGo / ParseGo closures) can instantiate this project widget.
		ctorName := "New" + name
		sourcetrip.RegisterProjectWidget(name, sourcetrip.ProjectWidget{
			Qualifier: qualifier,
			Build: func(_ string) core.Widget {
				if build, ok := Builders[name]; ok {
					return build()
				}
				return nil
			},
			EmitGoCall: func(varName, _, targetPkg string) string {
				// When writing into the widget's own package, drop the
				// qualifier — Go forbids self-imports, so a qualified call
				// would not compile.
				if targetPkg != "" && targetPkg == qualifier {
					return varName + " := " + ctorName + "()"
				}
				return varName + " := " + qualifier + "." + ctorName + "()"
			},
		})
	}
}

// builderQualifier is the Go package identifier a project widget's constructor
// lives in, from the generator (widgets/, cards/, pages/, …). Falls back to "widgets"
// for a Builder registered without one (none today, but a stable default is
// cheap). It also doubles as the "is this entry mine?" test in RegisterAll: a
// catalog entry under the same qualifier IS this widget, self-registered from
// its own package, not a glimmer built-in that happens to share the name.
func builderQualifier(name string) string {
	if q := BuilderQualifiers[name]; q != "" {
		return q
	}
	return "widgets"
}

// registerBuiltinGarnishWidgets enrols hand-written garnish Go widgets (with
// id-taking constructors) into the same round-trip pipeline the generated
// .glimmer.go project widgets use. ColorPair, ColorRamp and GlimmerView are
// opaque atoms: no designer-editable fields, their own state seeded at
// runtime by the host page (the Theme page seeds each ColorPair's base/On
// colours, label, and size in PreviewThemePage). TicketChatPanel registers
// its own catalog entry instead, for its Profile feature (see
// registerTicketChatPanel).
func registerBuiltinGarnishWidgets(reg *catalog.Registry) {
	const name = "ColorPair"
	if reg.Get(name) == nil {
		reg.Register(&catalog.Entry{
			Type:            name,
			Description:     "Paired colour tile — a base M3 role colour with its On colour sampled inside; click each region to edit via the colour picker.",
			Constructor:     "NewColorPair",
			AcceptsChildren: false,
		})
	}
	sourcetrip.RegisterProjectWidget(name, sourcetrip.ProjectWidget{
		Build: func(id string) core.Widget { return cards.NewColorPair(id) },
		EmitGoCall: func(varName, id, targetPkg string) string {
			ctor := "cards.NewColorPair"
			if targetPkg == "cards" {
				ctor = "NewColorPair"
			}
			return varName + " := " + ctor + "(" + strconv.Quote(id) + ")"
		},
	})

	const ramp = "ColorRamp"
	if reg.Get(ramp) == nil {
		reg.Register(&catalog.Entry{
			Type:            ramp,
			Description:     "Colour-family ramp — an authored Base colour plus its derived tones, laid out dark→light; only the Base stop is editable via the colour picker.",
			Constructor:     "NewColorRamp",
			AcceptsChildren: false,
		})
	}
	sourcetrip.RegisterProjectWidget(ramp, sourcetrip.ProjectWidget{
		Build: func(id string) core.Widget { return widgets.NewColorRamp(id) },
		EmitGoCall: func(varName, id, targetPkg string) string {
			ctor := "widgets.NewColorRamp"
			if targetPkg == "widgets" {
				ctor = "NewColorRamp"
			}
			return varName + " := " + ctor + "(" + strconv.Quote(id) + ")"
		},
	})

	registerTicketChatPanel(reg)
	registerChatTabsPanel(reg)
	registerGlimmerView(reg)
}

// registerTicketChatPanel checks the ticket-thread chat panel in. Unlike
// ColorPair it registers nothing here: cards registers the panel's own
// entry in glimmer's catalog (cards/ticket_chat_panel_register.go) — the
// id-taking constructor, the "cards" qualifier, an empty Category that
// keeps it out of the glimmer palette sections, one enum Feature, Profile,
// and one variant per chat profile — and the registry reads it from there,
// so the panel drops from the palette as it always has.
//
// Nor is the panel a sourcetrip project widget, and it must not become
// one: sourcetrip's project path builds and emits a bare constructor line
// and reads none of the statements after it, so the catalog.ApplyVariant
// line that picks a page's chat profile would vanish on the next designer
// save. Left to sourcetrip's catalog path, the panel is built through the
// entry's New, a selected variant is applied through catalog.ApplyVariant,
// and the node is written back as
//
//	chat := cards.NewTicketChatPanel("chat")
//	catalog.ApplyVariant(chat, "TicketChatPanel", "Planning")
//
// The ticket, endpoint and token stay runtime state the host sets
// (SetRecordID, app settings) — tokens must never reach saved docs — so
// the profile is all a page configures, and the entry has no Fields.
//
// **invariant:** the registry resolves TicketChatPanel to the cards entry;
// RegisterAll panics otherwise, since a page's profile would then be lost
// without a sound.
func registerTicketChatPanel(reg *catalog.Registry) {
	const name = "TicketChatPanel"
	if e := reg.Get(name); e == nil || e.Qualifier != "cards" || sourcetrip.IsProjectWidget("*cards."+name) {
		panic("projectwidgets: " + name + " must resolve to the catalog entry cards registers, never to a project widget")
	}
}

// registerChatTabsPanel checks the tabbed chat host in. Like TicketChatPanel
// it registers nothing here: cards registers the panel's own entry in
// glimmer's catalog (cards/chat_tabs_panel_register.go) — the id-taking
// constructor, the "cards" qualifier, an empty Category that keeps it out
// of the glimmer palette sections, one enum Feature, Profile, and one
// variant per chat profile — and the registry reads it from there, so the
// panel drops from the palette as it always has.
//
// Nor is the panel a sourcetrip project widget, and it must not become
// one: sourcetrip's project path builds and emits a bare constructor line
// and reads none of the statements after it, so the catalog.ApplyVariant
// line that picks a page's chat profile would vanish on the next designer
// save.
//
// **invariant:** the registry resolves ChatTabsPanel to the cards entry;
// RegisterAll panics otherwise, since a page's profile would then be lost
// without a sound.
func registerChatTabsPanel(reg *catalog.Registry) {
	const name = "ChatTabsPanel"
	if e := reg.Get(name); e == nil || e.Qualifier != "cards" || sourcetrip.IsProjectWidget("*cards."+name) {
		panic("projectwidgets: " + name + " must resolve to the catalog entry cards registers, never to a project widget")
	}
}

// registerGlimmerView enrols the plugin-served view host: an opaque
// placeholder the designer can drop into .glimmer.go layouts. Empty it
// renders its placeholder note; the host page seeds content at runtime
// via SetViewDoc/SetViewSpec plus SetRow/SetRecordID, so the entry
// carries no ConfigFields. The id-taking constructor keeps round-trip
// emission exact.
func registerGlimmerView(reg *catalog.Registry) {
	const name = "GlimmerView"
	if reg.Get(name) == nil {
		reg.Register(&catalog.Entry{
			Type:            name,
			Description:     "Plugin-served view host — placeholder for a served view doc; the host page mounts content at runtime via SetViewDoc/SetViewSpec.",
			Constructor:     "NewGlimmerView",
			AcceptsChildren: false,
		})
	}
	sourcetrip.RegisterProjectWidget(name, sourcetrip.ProjectWidget{
		Build: func(id string) core.Widget { return cards.NewGlimmerView(id) },
		EmitGoCall: func(varName, id, targetPkg string) string {
			ctor := "cards.NewGlimmerView"
			if targetPkg == "cards" {
				ctor = "NewGlimmerView"
			}
			return varName + " := " + ctor + "(" + strconv.Quote(id) + ")"
		},
	})
}

// buildEntry produces the catalog entry for one project widget. The
// canvas instantiation / round-trip path is driven by sourcetrip (which
// RegisterAll separately wires up via RegisterProjectWidget) — this
// catalog entry exists only so the palette / inspector / signal connector
// can enumerate project widgets alongside built-in ones.
// projectEntryPrefix marks a catalog entry this package created, so a later
// pass (InstallWireableMethods) can tell its own entries from a glimmer widget
// that happens to share a name.
const projectEntryPrefix = "Project widget — see "

func buildEntry(name string) *catalog.Entry {
	src := BuilderSourcePaths[name]
	if src == "" {
		src = "widgets/" + name + ".glimmer.go"
	}
	return &catalog.Entry{
		Type:        name,
		Description: projectEntryPrefix + src,
		Constructor: "New" + name,
		// The package the constructor really lives in. gowrite reads this to
		// decide whether a reference needs a qualifier AND whether the written
		// file needs an import for it; leaving it empty made the entry claim
		// glimmer, so a page that used the widget emitted
		// "cards.NewTicketChatPanel()" into a file that never imported
		// widgets.
		Qualifier:       builderQualifier(name),
		AcceptsChildren: false,
		// A project widget that declared a bindable scalar (catalog
		// .DeclareRecordInput, called from the widget's own file) becomes a
		// record field like any glimmer widget — without this the inspector's
		// "Bind field" combo can never render for a custom widget.
		Inputs: catalog.DeclaredRecordInputs(name),
		// Project widgets return widgets typed as core.Widget; the
		// concrete type varies per file, so leave GoType empty.
		GoType: "",
	}
}

// _ keeps the core import live for the sourcetrip closure below; the
// import is needed by RegisterAll's ProjectWidget.Build signature.
var _ core.Widget = (core.Widget)(nil)
