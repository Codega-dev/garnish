//go:build shots

package main

import (
	"log"
	"strings"

	"example.com/garnish/app/databinding"
	garnishcards "example.com/garnish/cards"
	"example.com/garnish/pages"
	"example.com/garnish/wikipage"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// paletteShot builds a palette bound to the given sections, expanding the
// named ones.
func paletteShot(sections []pages.PaletteSection, expand []string) func() core.Widget {
	return func() core.Widget {
		p := garnishcards.NewPalette()
		pages.FillPaletteForShot(p, sections, expand)
		return p
	}
}

// statCardCurrencyShot builds the dashboard template's stat card — a filled
// Card holding an Overline caption over a Display figure — with its figure
// written the way a bound value sink writes it: databinding.FormatAs formats
// the scalar through the "currency" number format, so the Display reads a
// dollar sign with the thousands grouped. The typography pair is the one
// pagetemplates.statCard gives the caption and the figure; both are plain
// Labels the card stacks in its body slot, the shape the template composes.
//
// The card reports a stretch hint so the shot tool lays it out across the
// canvas's usable width instead of at its natural content size: the real
// dashboard's stat cards share the summary band's width evenly.
// hand-compose: dynamic shot fixture, no .glimmer.go by design 2026-12-17
func statCardCurrencyShot() core.Widget {
	caption := inputs.NewLabel("stat-card-currency-caption", "Revenue")
	caption.Typography = theme.UITextStyleOverline
	figure := inputs.NewLabel("stat-card-currency-figure",
		databinding.FormatAs(128456, "currency", 0, false))
	figure.Typography = theme.UITextStyleDisplay

	card := inputs.NewCard("stat-card-currency")
	card.SetCardVariant(inputs.CardFilled)
	// The card's own padding, so the caption and the figure sit inside the
	// surface rather than against its edge.
	card.SetStyle(&render.Style{Padding: render.Box{
		Left:   theme.Active().Tokens.Space(theme.InsetUnitLg),
		Top:    theme.Active().Tokens.Space(theme.InsetUnitLg),
		Right:  theme.Active().Tokens.Space(theme.InsetUnitLg),
		Bottom: theme.Active().Tokens.Space(theme.InsetUnitLg),
	}})
	body := inputs.NewContainer("stat-card-currency-body")
	body.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	body.AddChild(caption)
	body.AddChild(figure)
	card.SetContent(body)
	card.SetStretch(1, 1)
	return card
}

// wikiScene builds one scene of the wiki client (wikipage.Scenes).
func wikiScene(name string, w, h int) func() core.Widget {
	return func() core.Widget { return wikipage.Scene(name, w, h) }
}

// shotTable returns every widget shot the tool can render. Hoisted from
// main so tests can enumerate the table: each committed PNG needs a producer
// and no two entries may claim one name.
func shotTable() []shot {
	shots := []shot{
		{name: "garnish-palette", w: 280, h: 480, make: buildPalette},
		{name: "garnish-project-dialog", w: 720, h: 560, make: func() core.Widget {
			return pages.NewProjectDialog()
		}},
		{name: "garnish-project-dialog-layout", w: 720, h: 560, make: func() core.Widget {
			d := pages.NewProjectDialog()
			if st, ok := core.FindByID(d, "project-dialog-stepper").(*inputs.Stepper); ok {
				st.SetActiveStep(1)
			}
			return d
		}},
		{name: "garnish-project-dialog-theme", w: 720, h: 560, make: func() core.Widget {
			d := pages.NewProjectDialog()
			if st, ok := core.FindByID(d, "project-dialog-stepper").(*inputs.Stepper); ok {
				st.SetActiveStep(2)
			}
			return d
		}},
		{name: "garnish-palette-accordion", w: 260, h: 340, make: paletteShot([]pages.PaletteSection{{
			Title: "Inputs",
			Entries: []pages.PaletteEntry{
				{Type: "Button", Label: "Button"},
				{Type: "Checkbox", Label: "Checkbox"},
				{Type: "ButtonGroup", Label: "ButtonGroup"},
				{Type: "TextInput", Label: "TextInput"},
			},
		}}, []string{"Inputs"})},
		{name: "garnish-inspector", w: 320, h: 800, make: buildInspector},
		{name: "garnish-inspector-conditions", w: 360, h: 900, make: garnishcards.InspectorConditionsShot},
		{name: "garnish-inspector-descendants", w: 360, h: 1700, make: garnishcards.InspectorDescendantsShot},
		{name: "garnish-plugin-config", w: 1000, h: 900, make: garnishcards.PluginConfigShot},
		{name: "garnish-color-ramps", w: 1000, h: 700, make: pages.ColorRampShot},
		{name: "garnish-fix-evidence", w: 600, h: 600, make: pages.FixEvidenceShot},
		{name: "garnish-review-panel", w: 900, h: 700, make: pages.ReviewPanelShot},
		{name: "garnish-review-panel-text", w: 900, h: 700, make: pages.ReviewPanelTextShot},
		{name: "garnish-sankey", w: 760, h: 560, make: pages.SankeyChartShot},
		{name: "garnish-sankey-small", w: 760, h: 420, make: pages.SankeyChartShotSmall},
		{name: "garnish-sankey-live", w: 760, h: 560, make: pages.SankeyLiveShot},
		{name: "garnish-sankey-quiet", w: 760, h: 560, make: pages.SankeyQuietShot},
		{name: "garnish-review-strata", w: 980, h: 560, make: pages.ReviewStrataShot},
		{name: "garnish-typography-ui-cards", w: 1000, h: 1900, make: pages.TypographyUICardsShot},
		{name: "garnish-typography-editor-cards", w: 1000, h: 2000, make: pages.TypographyEditorCardsShot},
		{name: "garnish-fontcard", w: 320, h: 560, make: func() core.Widget {
			c := garnishcards.NewFontCard("fontCard")
			c.SetRoleName("Body")
			if s := c.SampleTop(); s != nil {
				s.SetText("The main content of dialogs and side panels, sized for comfortable reading.")
			}
			c.SetSizeBadge(0.94)
			return c
		}},
		{name: "garnish-fontcard-button", w: 320, h: 420, make: func() core.Widget {
			c := garnishcards.NewFontCard("fontCard")
			c.SetRoleName("Button")
			c.SetArchetype(garnishcards.FontArchetypeButton)
			if s := c.SampleTop(); s != nil {
				s.SetText("Button and action labels — short, emphasized calls to action.")
			}
			c.SetSizeBadge(0.88)
			return c
		}},
		{name: "garnish-fontcard-tooltip", w: 320, h: 420, make: func() core.Widget {
			c := garnishcards.NewFontCard("fontCard")
			c.SetRoleName("Caption")
			c.SetArchetype(garnishcards.FontArchetypeTooltip)
			if s := c.SampleTop(); s != nil {
				s.SetText("Helper text, timestamps, and small secondary info. Previews as a tooltip.")
			}
			c.SetSizeBadge(0.69)
			return c
		}},
		{name: "garnish-fontcard-overline", w: 320, h: 420, make: func() core.Widget {
			c := garnishcards.NewFontCard("fontCard")
			c.SetRoleName("Overline")
			c.SetArchetype(garnishcards.FontArchetypeOverline)
			if s := c.SampleTop(); s != nil {
				s.SetText("A tiny uppercase label that sits above a block of content.")
			}
			c.SetSizeBadge(0.62)
			return c
		}},
		{name: "garnish-fontcard-placeholder", w: 320, h: 420, make: func() core.Widget {
			c := garnishcards.NewFontCard("fontCard")
			c.SetRoleName("Placeholder")
			c.SetArchetype(garnishcards.FontArchetypePlaceholder)
			if s := c.SampleTop(); s != nil {
				s.SetText("The muted prompt text shown inside an empty input.")
			}
			c.SetSizeBadge(0.94)
			return c
		}},
		{name: "garnish-fontcard-variant-tooltip", w: 320, h: 420, make: func() core.Widget {
			// Proves the catalog variant path end-to-end: the archetype is applied
			// declaratively (not via SetArchetype), reshaping the card the same way.
			c := garnishcards.NewFontCard("fontCard")
			c.SetRoleName("Caption")
			if err := glimcat.ApplyVariant(c, "FontCard", "Tooltip"); err != nil {
				log.Printf("ApplyVariant: %v", err)
			}
			if s := c.SampleTop(); s != nil {
				s.SetText("Applied via catalog.ApplyVariant(card, \"FontCard\", \"Tooltip\").")
			}
			c.SetSizeBadge(0.69)
			return c
		}},
		{name: "garnish-fontcard-code", w: 320, h: 520, make: func() core.Widget {
			// The Code role previews through a read-only editor showing one inline
			// span and one fenced block, both painted from the Code role.
			c := garnishcards.NewFontCard("fontCard")
			c.SetRoleName("Code")
			if err := glimcat.ApplyVariant(c, "FontCard", "Code"); err != nil {
				log.Printf("ApplyVariant: %v", err)
			}
			if s := c.SampleTop(); s != nil {
				s.SetText("Use for code, inline and in blocks.")
			}
			c.SetSizeBadge(0.88)
			return c
		}},
		{name: "garnish-uml-card-table", w: 320, h: 280, make: buildUMLTableCard},
		{name: "garnish-uml-card-file", w: 280, h: 160, make: buildUMLFileCard},
		{name: "garnish-confirm-dialog", w: 360, h: 200, make: buildConfirmBody},
		{name: "garnish-main", w: 1400, h: 1000, make: pages.MainPageShot},
		{name: "garnish-board", w: 1400, h: 900, make: pages.BoardShot},
		{name: "garnish-board-drag", w: 1400, h: 900, make: pages.BoardDragShot},
		{name: "garnish-board-dark", w: 1400, h: 900, make: pages.BoardShot, dark: true},
		{name: "garnish-board-ticket", w: 1400, h: 900, make: pages.BoardShot, overlay: pages.DrawBoardTicket},
		{name: "garnish-board-ticket-history", w: 1400, h: 900, make: pages.BoardShot, overlay: pages.DrawBoardTicketHistory},
		{name: "garnish-ticket-history", w: 900, h: 620, make: garnishcards.TicketHistoryShot},
		{name: "garnish-stat-card-currency", w: 320, h: 140, make: statCardCurrencyShot},
		{name: "garnish-stat-card-currency-dark", w: 320, h: 140, make: statCardCurrencyShot, dark: true},
		{name: "garnish-configure-board", w: 960, h: 900, make: pages.ConfigureBoardShot},
		{name: "garnish-configure-board-cards", w: 960, h: 900, make: pages.ConfigureBoardShotCards},
		{name: "garnish-configure-board-moves", w: 960, h: 900, make: pages.ConfigureBoardShotMoves},
		{name: "garnish-configure-graph", w: 960, h: 900, make: pages.ConfigureGraphShot},
		{name: "garnish-configure-graph-widget", w: 960, h: 900, make: pages.ConfigureGraphShotWidget},
		{name: "garnish-configure-graph-edges", w: 960, h: 900, make: pages.ConfigureGraphShotEdges},
		{name: "garnish-configure-uml", w: 960, h: 900, make: pages.ConfigureUmlShot},
		{name: "garnish-configure-uml-classes", w: 960, h: 900, make: pages.ConfigureUmlShotClasses},
		{name: "garnish-configure-uml-associations", w: 960, h: 900, make: pages.ConfigureUmlShotAssociations},
		{name: "garnish-configure-condition", w: 960, h: 900, make: pages.ConfigureConditionShot},
		{name: "garnish-configure-condition-fields", w: 960, h: 900, make: pages.ConfigureConditionShotFields},
		{name: "garnish-configure-data", w: 960, h: 900, make: pages.ConfigureDataShot},
		{name: "garnish-configure-data-columns", w: 960, h: 900, make: pages.ConfigureDataShotColumns},
		{name: "garnish-configure-data-func-columns", w: 960, h: 900, make: pages.ConfigureDataShotFunctionColumns},
		{name: "garnish-configure-data-func-columns-drop", w: 960, h: 900, make: pages.ConfigureDataShotFunctionColumnsDropHover},
		// The drag-ghost shot reuses the Columns fixture through the
		// ConfigureDataColumnsTree seam (the generated Tree8 id is not
		// stable): row 1 is a used field inside the included run, and the
		// fixture's four authored columns keep RowReorderFlat on (RowReorderOff
		// only covers the empty/single-column states), so RowDragGhost paints.
		{name: "garnish-configure-data-drag-ghost", w: 960, h: 900, make: pages.ConfigureDataShotColumns, overlay: drawRowDragGhost(pages.ConfigureDataColumnsTree, 1)},
		{name: "garnish-configure-data-behavior", w: 960, h: 900, make: pages.ConfigureDataShotBehavior},
		{name: "garnish-configure-data-filter", w: 960, h: 900, make: pages.ConfigureDataShotFilter},
		{name: "garnish-configure-container-data", w: 960, h: 900, make: pages.ConfigureContainerDataShot},
		{name: "garnish-configure-container-widget", w: 960, h: 900, make: pages.ConfigureContainerDataShotWidget},
		{name: "garnish-data-source-picker", w: 960, h: 700, make: pages.DataSourcePickerShot},
		{name: "garnish-configure-series", w: 960, h: 900, make: pages.ConfigureSeriesShot},
		{name: "garnish-configure-series-window", w: 960, h: 900, make: pages.ConfigureSeriesShotWindow},
		{name: "garnish-configure-series-filter", w: 960, h: 900, make: pages.ConfigureSeriesShotFilter},
		{name: "garnish-configure-series-plot", w: 960, h: 900, make: pages.ConfigureSeriesShotPlot},
		{name: "garnish-funnel", w: 760, h: 700, make: pages.FunnelChartShot},
		{name: "garnish-funnel-small", w: 760, h: 420, make: pages.FunnelChartShotSmall},
		{name: "garnish-goal-rule", w: 760, h: 420, make: pages.GoalRuleShot},
		{name: "garnish-column-display-popover", w: 460, h: 380, make: pages.ColumnDisplayFormShot},
		{name: "garnish-column-display-icon-popover", w: 460, h: 600, make: pages.ColumnDisplayFormIconShot},
		{name: "garnish-column-display-status-chip-popover", w: 460, h: 760, make: pages.ColumnDisplayFormStatusChipShot},
		{name: "garnish-column-display-suggest-popover", w: 460, h: 700, make: pages.ColumnDisplayFormSuggestShot},
		{name: "garnish-column-display-parts-popover", w: 460, h: 700, make: pages.ColumnDisplayFormPartsShot},
		{name: "garnish-configure-data-row-behavior", w: 820, h: 460, make: pages.ConfigureDataRowBehaviorShot},
		{name: "garnish-handler-picker", w: 560, h: 520, make: garnishcards.HandlerPickerShot, overlay: drawOpenDropdown},
		{name: "garnish-bugs-table", w: 1040, h: 220, make: pages.BugsTableShot},
		{name: "garnish-bugs-table-narrow", w: 330, h: 200, make: pages.BugsTableEmptyShot},
		{name: "garnish-workflow", w: 960, h: 700, make: pages.WorkflowShot},
		{name: "garnish-workflow-groups", w: 960, h: 700, make: pages.WorkflowGroupsShot},
		{name: "garnish-workflow-state-panel", w: 420, h: 760, make: garnishcards.WorkflowStatePanelShot},
		{name: "garnish-ticket-runs-panel", w: 900, h: 200, make: garnishcards.TicketRunsPanelShot},
		{name: "garnish-tickets-detail", w: 1400, h: 2000, make: pages.TicketsDetailShot},
		{name: "garnish-tickets-detail-read", w: 1400, h: 2000, make: pages.TicketsDetailReadShot},
		{name: "garnish-ticket-details", w: 640, h: 1240, make: garnishcards.TicketDetailsShot},
		{name: "garnish-tree-strata", w: 900, h: 340, make: pages.TreeStrataShot},
		{name: "garnish-variants", w: 440, h: 760, make: func() core.Widget { return garnishcards.NewVariants() }},
		{name: "garnish-variants-editable", w: 440, h: 760, make: garnishcards.NewVariantsEditableShot},
		{name: "garnish-variants-descendants", w: 560, h: 900, make: garnishcards.NewVariantsDescendantsShot},

		// ── Resize variants ─────────────────────────────────────────────
		// Each pane in the designer is user-resizable via splitters, so we
		// snapshot the narrow / medium / wide states to catch layouts that
		// collapse, overflow, or fail to grow.
		{name: "garnish-palette-narrow", w: 180, h: 480, make: buildPalette},
		{name: "garnish-palette-wide", w: 380, h: 480, make: buildPalette},
		{name: "garnish-palette-tight", w: 130, h: 480, make: buildPalette},
		{name: "garnish-inspector-narrow", w: 220, h: 600, make: buildInspector},
		{name: "garnish-inspector-wide", w: 440, h: 600, make: buildInspector},
		{name: "garnish-inspector-tight", w: 170, h: 600, make: buildInspector},
		{name: "garnish-uml-card-narrow", w: 220, h: 280, make: buildUMLTableCard},
		{name: "garnish-uml-card-wide", w: 480, h: 280, make: buildUMLTableCard},
		{name: "garnish-file-explorer", w: 240, h: 240, make: buildFileExplorer},
		{name: "garnish-file-dialog", w: 900, h: 700, make: buildFileDialog},
		{name: "garnish-palette-long-names", w: 200, h: 220, make: paletteShot([]pages.PaletteSection{{
			Title: "Containers",
			Entries: []pages.PaletteEntry{
				{Type: "ButtonGroup", Label: "ButtonGroupSegmentedLongName"},
				{Type: "AccordionGroup", Label: "AccordionGroup"},
			},
		}}, []string{"Containers"})},

		// ── DnD scenes ────────────────────────────────────────────────────
		// Each scene stages a populated Canvas and primes a fake drag-over
		// at a fixed cursor position so the inline preview lands in a
		// deterministic place. Use these to iterate on the drag visual
		// without driving the live designer by hand.
		//
		// Vertical (the canvas default):
		{name: "garnish-hidden-alert", w: 540, h: 220, make: buildHiddenAlertScene},
		{name: "garnish-hspacer-in-row", w: 600, h: 120, make: buildHSpacerInRowScene},
		{name: "garnish-dnd-alert-between-inputs", w: 540, h: 200, make: buildDndAlertBetweenInputs},
		{name: "garnish-dnd-alert-after-inputs", w: 540, h: 200, make: buildDndAlertAfterInputs},
		{name: "garnish-dnd-button-empty", w: 540, h: 200, make: buildDndButtonOverEmpty},
		// Horizontal — sized roomier so widgets render at full natural width
		// without their content butting up against the next neighbour:
		{name: "garnish-dnd-horizontal-number-between-buttons", w: 660, h: 140, make: buildDndHorizontalNumberBetweenButtons},
		{name: "garnish-dnd-horizontal-card-after-row", w: 720, h: 160, make: buildDndHorizontalCardAfterRow},
		// Wrap (wrap) — textinput-between is roomy enough to show the
		// preview inline; button-wrap is narrow on purpose so the third
		// widget forces a wrap to row 2; many-wrap exercises a multi-
		// row wrap with eight existing widgets plus a preview:
		{name: "garnish-dnd-wrap-textinput-between", w: 600, h: 220, make: buildDndWrapTextInputBetween},
		{name: "garnish-dnd-wrap-button-wrap", w: 360, h: 220, make: buildDndWrapButtonWrap},
		{name: "garnish-dnd-wrap-many-wrap", w: 520, h: 260, make: buildDndWrapManyWrap},
		// Spacers — both as existing siblings and as the dropped preview.
		// Both VSpacer-as-preview and HSpacer-as-preview now paint a
		// visible dashed-border placeholder thanks to the dragGhost
		// skipping the solid drop-target ring when the preview is a
		// Spacer (the ring previously hid the dashed pattern at the
		// rect edges):
		{name: "garnish-dnd-horizontal-drop-around-hspacer", w: 660, h: 140, make: buildDndHorizontalDropAroundHSpacer},
		{name: "garnish-dnd-vertical-spacer-as-preview", w: 540, h: 240, make: buildDndVerticalSpacerAsPreview},
		{name: "garnish-dnd-horizontal-hspacer-as-preview", w: 660, h: 140, make: buildDndHorizontalHSpacerAsPreview},
		// Nested-container scenes — drop above-vs-into a row that
		// itself sits inside an outer Vertical container. Demonstrates
		// the edge-escape rule in Canvas.escalateForEdgeDrop:
		{name: "garnish-dnd-alert-above-nested-row", w: 720, h: 200, make: buildDndAlertAboveNestedRow},
		{name: "garnish-dnd-alert-into-nested-row", w: 720, h: 200, make: buildDndAlertIntoNestedRow},
		{name: "garnish-dnd-alert-above-fileexplorer", w: 540, h: 360, make: buildDndAlertAboveFileExplorer},
		{name: "garnish-dnd-alert-above-splitter-page", w: 720, h: 320, make: buildDndAlertAboveSplitterPage},
		{name: "garnish-dnd-stepper-into-container", w: 620, h: 220, make: buildDndStepperIntoContainer},
		{name: "garnish-dnd-into-stepper-step", w: 620, h: 260, make: buildDndButtonIntoStepperStep},
		{name: "garnish-dnd-stepper-into-dialog", w: 620, h: 380, make: buildDndStepperIntoDialog},
		// Cursor-following ghost — the rendered widget trails under
		// the user's hand whenever the cursor leaves a container that
		// would paint an inline preview. Swap with the inline preview
		// is governed by DragEvent.PreviewPainted.
		{name: "garnish-dnd-cursor-ghost-over-empty", w: 540, h: 280, make: buildDndCursorGhostOverEmptyCanvas},
		// Canvas-MOVE commit (not a palette preview): drag an existing sibling
		// container B up into container A and render the AFTER-commit state.
		// B must end nested inside A. Exercises the full DragController + mouse
		// capture + drop path the preview scenes skip.
		{name: "garnish-dnd-move-container-into-container", w: 540, h: 320, make: buildDndMoveContainerIntoContainer},
		// Mid-drag preview of a node-move: the moved widget renders at the drop
		// slot (dashed border), with no stale selection ring at the source.
		{name: "garnish-dnd-move-label-preview", w: 540, h: 260, make: buildDndMoveLabelPreview},
		// ── Connect tab (SignalConnector) ────────────────────────────────
		// Inline arg inputs render inside the method-call signature; each
		// state stages a different param-type combination.
		{name: "garnish-connect-empty", w: 460, h: 160, make: buildConnect("empty")},
		{name: "garnish-connect-noargs", w: 460, h: 200, make: buildConnect("noargs")},
		{name: "garnish-connect-color", w: 460, h: 200, make: buildConnect("color")},
		{name: "garnish-connect-int", w: 460, h: 200, make: buildConnect("int")},
		{name: "garnish-connect-twoargs", w: 460, h: 200, make: buildConnect("twoargs")},
		{name: "garnish-connect-mixed", w: 460, h: 320, make: buildConnect("mixed")},
		{name: "garnish-connect-mixed-hover", w: 460, h: 320, make: buildConnect("mixed-hover")},
		{name: "garnish-connect-multisig", w: 460, h: 320, make: buildConnect("multisig")},
		// 2-arg handler cases: signal payload threaded into one of two
		// slots, plus the all-constant case for comparison.
		{name: "garnish-connect-2arg-int-into-int-bool", w: 540, h: 272, make: buildConnect("2arg-int-into-int-bool")},
		{name: "garnish-connect-2arg-pick-slot0", w: 540, h: 336, make: buildConnect("2arg-pick-slot0")},
		{name: "garnish-connect-2arg-pick-slot1", w: 540, h: 336, make: buildConnect("2arg-pick-slot1")},
		{name: "garnish-connect-2arg-allconst", w: 540, h: 220, make: buildConnect("2arg-allconst")},
		// 2-payload signal cases: a DataGrid.CellEdited(row int, col int)
		// signal routes each payload into a different method slot.
		{name: "garnish-connect-2sig-into-3arg", w: 620, h: 304, make: buildConnect("2sig-into-3arg")},
		{name: "garnish-connect-2sig-swapped", w: 620, h: 304, make: buildConnect("2sig-swapped")},

		// ── Grid layout ───────────────────────────────────────────────────
		// GridLayout fills cells row-major across `cols` columns. The canvas's
		// computeDropIndex treats Grid as vertical, so the drop slot follows
		// the cursor's Y only — its X (which column) is ignored. These scenes
		// capture each combination and the X-ignored limitation (a drop can
		// hit a row start or append, but not an interior column within a row).
		{name: "garnish-dnd-grid-into-empty", w: 660, h: 200, make: buildDndGridIntoEmpty},
		{name: "garnish-dnd-grid-row-start", w: 660, h: 200, make: buildDndGridDropAtRowStart},
		{name: "garnish-dnd-grid-append", w: 660, h: 200, make: buildDndGridAppend},
		{name: "garnish-dnd-grid-second-row", w: 520, h: 240, make: buildDndGridSecondRow},
		{name: "garnish-dnd-grid-into-column", w: 660, h: 200, make: buildDndGridIntoColumn},
	}

	// The wiki client, whole, over the in-memory plugin: each state a person can
	// be in, and the main ones on the dark theme too.
	shots = append(shots,
		shot{name: "wikipage-loading", w: 1180, h: 760, make: wikiScene("loading", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-reader", w: 1180, h: 760, make: wikiScene("reader", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-published", w: 1180, h: 760, make: wikiScene("published", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-site", w: 1180, h: 760, make: wikiScene("site", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-site-dark", w: 1180, h: 760, dark: true, make: wikiScene("site", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-site-phone", w: 390, h: 844, make: wikiScene("site", 390, 844), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-draft", w: 1180, h: 760, make: wikiScene("draft", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-stale", w: 1180, h: 760, make: wikiScene("stale", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-clash", w: 1180, h: 760, make: wikiScene("clash", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-findings", w: 1180, h: 760, make: wikiScene("findings", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-refused", w: 1180, h: 760, make: wikiScene("refused", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-missing", w: 1180, h: 760, make: wikiScene("missing", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-signatures", w: 1180, h: 760, make: wikiScene("signatures", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-compare", w: 1180, h: 760, make: wikiScene("compare", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-compare-dark", w: 1180, h: 760, dark: true, make: wikiScene("compare", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-compare-phone", w: 390, h: 844, make: wikiScene("compare", 390, 844), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-answers", w: 1180, h: 760, make: wikiScene("answers", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-answers-dark", w: 1180, h: 760, dark: true, make: wikiScene("answers", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-answers-phone", w: 390, h: 844, make: wikiScene("answers", 390, 844), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-new-page", w: 1180, h: 760, make: wikiScene("new-page", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-deck", w: 1180, h: 760, make: wikiScene("deck", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-deck-dark", w: 1180, h: 760, dark: true, make: wikiScene("deck", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-deck-phone", w: 390, h: 844, make: wikiScene("deck", 390, 844), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-deck-edited", w: 1180, h: 760, make: wikiScene("deck-edited", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-deck-edited-dark", w: 1180, h: 760, dark: true, make: wikiScene("deck-edited", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-deck-edited-phone", w: 390, h: 844, make: wikiScene("deck-edited", 390, 844), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-deck-source", w: 1180, h: 760, make: wikiScene("deck-source", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-deck-source-dark", w: 1180, h: 760, dark: true, make: wikiScene("deck-source", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-deck-source-phone", w: 390, h: 844, make: wikiScene("deck-source", 390, 844), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-deck-presented", w: 1180, h: 760, make: wikiScene("deck-presented", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-deck-presented-dark", w: 1180, h: 760, dark: true, make: wikiScene("deck-presented", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-deck-presented-phone", w: 390, h: 844, make: wikiScene("deck-presented", 390, 844), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-new-deck", w: 1180, h: 760, make: wikiScene("new-deck", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-edit", w: 1180, h: 760, make: wikiScene("edit", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-links", w: 1180, h: 760, make: wikiScene("links", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-suggesting", w: 1180, h: 760, make: wikiScene("suggesting", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-comments", w: 1180, h: 760, make: wikiScene("comments", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-orphans", w: 1180, h: 760, make: wikiScene("orphans", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-reader-comments", w: 1180, h: 760, make: wikiScene("reader-comments", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-not-stored", w: 1180, h: 760, make: wikiScene("not-stored", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-not-live", w: 1180, h: 760, make: wikiScene("not-live", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-picture", w: 1180, h: 760, make: wikiScene("picture", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-cannot-sign", w: 1180, h: 760, make: wikiScene("cannot-sign", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-signing", w: 1180, h: 760, make: wikiScene("signing", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-draft-narrow", w: 860, h: 640, make: wikiScene("draft", 860, 640), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-findings-phone", w: 390, h: 844, make: wikiScene("findings", 390, 844), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-reader-dark", w: 1180, h: 760, dark: true, make: wikiScene("reader", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-draft-dark", w: 1180, h: 760, dark: true, make: wikiScene("draft", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-suggesting-dark", w: 1180, h: 760, dark: true, make: wikiScene("suggesting", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-comments-dark", w: 1180, h: 760, dark: true, make: wikiScene("comments", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-orphans-dark", w: 1180, h: 760, dark: true, make: wikiScene("orphans", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-stale-dark", w: 1180, h: 760, dark: true, make: wikiScene("stale", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-clash-dark", w: 1180, h: 760, dark: true, make: wikiScene("clash", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-findings-dark", w: 1180, h: 760, dark: true, make: wikiScene("findings", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-signatures-dark", w: 1180, h: 760, dark: true, make: wikiScene("signatures", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-signing-dark", w: 1180, h: 760, dark: true, make: wikiScene("signing", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-language", w: 1180, h: 760, make: wikiScene("language", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-language-dark", w: 1180, h: 760, dark: true, make: wikiScene("language", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-language-phone", w: 390, h: 844, make: wikiScene("language", 390, 844), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-language-phone-dark", w: 390, h: 844, dark: true, make: wikiScene("language", 390, 844), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-guide", w: 1180, h: 760, make: wikiScene("guide", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-guide-dark", w: 1180, h: 760, dark: true, make: wikiScene("guide", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-guide-phone", w: 390, h: 844, make: wikiScene("guide", 390, 844), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-guide-phone-dark", w: 390, h: 844, dark: true, make: wikiScene("guide", 390, 844), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-guide-outline", w: 1180, h: 760, make: wikiScene("guide-outline", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-guide-outline-dark", w: 1180, h: 760, dark: true, make: wikiScene("guide-outline", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-guide-outline-phone", w: 390, h: 844, make: wikiScene("guide-outline", 390, 844), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-guide-outline-phone-dark", w: 390, h: 844, dark: true, make: wikiScene("guide-outline", 390, 844), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-language-menu", w: 1180, h: 760, make: wikiScene("language-menu", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-language-menu-dark", w: 1180, h: 760, dark: true, make: wikiScene("language-menu", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-language-menu-phone", w: 390, h: 844, make: wikiScene("language-menu", 390, 844), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-language-menu-phone-dark", w: 390, h: 844, dark: true, make: wikiScene("language-menu", 390, 844), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-not-translated", w: 1180, h: 760, make: wikiScene("not-translated", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-not-translated-dark", w: 1180, h: 760, dark: true, make: wikiScene("not-translated", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-not-translated-phone", w: 390, h: 844, make: wikiScene("not-translated", 390, 844), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-not-translated-phone-dark", w: 390, h: 844, dark: true, make: wikiScene("not-translated", 390, 844), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-repos", w: 1180, h: 760, make: wikiScene("repos", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-repos-phone", w: 390, h: 844, make: wikiScene("repos", 390, 844), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-history-version", w: 1180, h: 760, make: wikiScene("history-version", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-history-version-dark", w: 1180, h: 760, dark: true, make: wikiScene("history-version", 1180, 760), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-history-version-phone", w: 390, h: 844, make: wikiScene("history-version", 390, 844), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-history-version-phone-dark", w: 390, h: 844, dark: true, make: wikiScene("history-version", 390, 844), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-find-phone", w: 390, h: 844, make: wikiScene("find", 390, 844), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-signatures-phone", w: 390, h: 844, make: wikiScene("signatures", 390, 844), overlay: wikipage.SceneOverlay},
		shot{name: "wikipage-chat-phone", w: 390, h: 844, make: wikiScene("chat", 390, 844), overlay: wikipage.SceneOverlay},
	)

	// Route the drag-and-drop scenes into the DnD wiki section's asset folder
	// (relative to outDir=docs/shots) so the wiki copy is the single source of
	// truth and kbupload pushes them — same idea as cmd/dnd-region-shots.
	const dndAssetsRel = "../kb/designer/drag-and-drop/index.assets"
	for i := range shots {
		if strings.HasPrefix(shots[i].name, "garnish-dnd-") {
			shots[i].dir = dndAssetsRel
		}
	}
	return shots
}
