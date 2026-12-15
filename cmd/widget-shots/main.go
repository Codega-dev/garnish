//go:build shots

// widget-shots renders garnish's design-time widgets to PNGs under
// docs/shots/ so they can be audited side-by-side against MUI's reference
// docs. The drag-and-drop (`garnish-dnd-*`) scenes are the exception: they land
// in the DnD wiki section's asset folder
// (docs/kb/designer/drag-and-drop/index.assets/) so the wiki copy is the single
// source of truth and cmd/kbupload pushes them to the server.
// Run as go run -tags shots ./cmd/widget-shots …: the shot fixtures and this
// tool build only under the `shots` tag, so the production build never sees
// them.
// Mirrors the equivalent tool in glimmer/cmd/widget-shots — each shot
// draws straight onto a pure-Go CPU surface (canvas.NewCPUSurface), so no
// window opens and no GPU frame is needed. (The tool still links ebiten
// transitively through garnish's designer widgets/pages packages, so it is not
// yet cgo-free on Linux — that waits on those packages being de-ebitened.)
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/projectwidgets"
	garnishcards "example.com/garnish/cards"
	"example.com/garnish/pages"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
	"github.com/ricochet2200/glimmer/uml"
)

func renderOne(outDir string, s shot) error {
	if s.dark {
		prev := theme.Active()
		theme.SetTheme(themes.Dark())
		defer theme.SetTheme(prev)
	}
	surf := canvas.NewCPUSurface(s.w, s.h)
	bg := theme.Active().Tokens.SurfaceDim
	if bg.A == 0 {
		bg = color.RGBA{R: 0xfe, G: 0xfb, B: 0xff, A: 0xff}
	}
	surf.FillRect(image.Rect(0, 0, s.w, s.h), bg)

	w := s.make()
	inset := 8
	natural := w.Measure(render.Constraints{MaxW: s.w - inset*2, MaxH: s.h - inset*2})
	rw, rh := natural.W, natural.H
	// Widgets that have stretch hints (panels with ScrollArea, etc.) report
	// a small natural size and rely on the parent layout to grow them. For
	// snapshots we want the widget to fill the canvas in those axes.
	if hints := w.Base().Hints; hints.StretchH > 0 || rw < 1 {
		rw = s.w - inset*2
	}
	if hints := w.Base().Hints; hints.StretchV > 0 || rh < 1 {
		rh = s.h - inset*2
	}
	if rw > s.w-inset*2 {
		rw = s.w - inset*2
	}
	if rh > s.h-inset*2 {
		rh = s.h - inset*2
	}
	rx := (s.w - rw) / 2
	ry := (s.h - rh) / 2
	w.Layout(render.Rect{X: rx, Y: ry, W: rw, H: rh})
	w.Draw(surf)
	if s.overlay != nil {
		s.overlay(w, surf)
	}

	if s.layoutOut != "" {
		if err := writeLayoutFile(s.layoutOut, layoutOf(w, s.name)); err != nil {
			return fmt.Errorf("layout: %w", err)
		}
	}

	dstDir := filepath.Join(outDir, s.dir)
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}
	out := filepath.Join(dstDir, s.name+".png")
	f, err := os.Create(out)
	if err != nil {
		return fmt.Errorf("create: %w", err)
	}
	defer f.Close()
	return png.Encode(f, surf.Image())
}

// renderWidget renders one project widget by type name without a table
// entry, for iterating on a widget that has no shot yet. The name accepts
// an optional package qualifier (pages.DataSourcePicker, garnishcards.FontCard);
// lookup is projectwidgets.Builders, the same table the designer
// instantiates drops from, so the render cannot drift from what the app
// builds. Size comes from -w/-h; output defaults to
// docs/shots/oneshot-<name>.png (-o overrides with a full PNG path).
func renderWidget(name string, w, h int, out, layoutOut string) {
	short := name
	if i := strings.LastIndex(short, "."); i >= 0 {
		short = short[i+1:]
	}
	build, ok := projectwidgets.Builders[short]
	if !ok {
		log.Fatalf("no project widget %q (use -list to see shot names; builders are %s)", name, builderNames())
	}
	slug := strings.ToLower(short)
	if out == "" {
		out = filepath.Join("docs", "shots", "oneshot-"+slug+".png")
	}
	if err := renderOne(filepath.Dir(out), shot{name: strings.TrimSuffix(filepath.Base(out), ".png"), w: w, h: h, make: build, layoutOut: layoutOut}); err != nil {
		log.Fatalf("%s: %v", name, err)
	}
	fmt.Printf("ok  %s\n", out)
}

// builderNames lists the registered project-widget type names for the
// -widget not-found hint. Sorted so the hint is stable.
func builderNames() string {
	names := make([]string, 0, len(projectwidgets.Builders))
	for n := range projectwidgets.Builders {
		names = append(names, n)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

type shot struct {
	name string
	w, h int
	make func() core.Widget
	// dir, when set, is a subdirectory (relative to outDir) the shot writes
	// into instead of outDir itself. The drag-and-drop scenes use it to land
	// in the DnD wiki section's index.assets/ folder rather than docs/shots/.
	dir string
	// overlay, when set, paints on top of the laid-out widget. The seam for a
	// subject no widget's Draw reaches: the drag ghost lives on the
	// dispatcher's drag layer, so a plain tree render can never show it.
	overlay func(w core.Widget, surf canvas.Surface)
	// layoutOut, when set, is a path the laid-out widget's id-to-rectangle
	// map is written to ([{id,x,y,w,h,type}], as page-render -layout does).
	layoutOut string
	// dark, when set, renders the shot on the dark theme whatever the run's
	// theme, and the previous theme is restored afterwards.
	dark bool
}

// drawOpenDropdown opens a ComboBox and paints its dropdown on top. The list
// lives on the dispatcher's popup layer, which a plain widget Draw never
// reaches, so without this a picker shot shows nothing but its closed trigger.
func drawOpenDropdown(w core.Widget, surf canvas.Surface) {
	var cb *inputs.ComboBox
	var find func(core.Widget)
	find = func(n core.Widget) {
		if c, ok := n.(*inputs.ComboBox); ok && cb == nil {
			cb = c
			return
		}
		for _, ch := range n.Children() {
			find(ch)
		}
	}
	find(w)
	if cb == nil {
		return
	}
	b := cb.Bounds()
	cb.OnMouseDown(&core.MouseEvent{
		Button: core.MouseButtonLeft,
		Pos:    render.Point{X: b.X + 8, Y: b.Y + b.H/2},
	})
	cb.DrawOverlay(surf)
}

// drawRowDragGhost paints the preview a drag of the tree's row would carry,
// offset from that row the way it trails a cursor mid-drag, at the same half
// alpha the dnd overlay uses. Makes the ghost reviewable in a still.
func drawRowDragGhost(find func(core.Widget) *inputs.Tree, row int) func(core.Widget, canvas.Surface) {
	return func(w core.Widget, surf canvas.Surface) {
		tree := find(w)
		if tree == nil {
			return
		}
		nodes := tree.VisibleNodes()
		if row < 0 || row >= len(nodes) {
			return
		}
		ghost := tree.RowDragGhost(nodes[row : row+1])
		if ghost == nil {
			return
		}
		y, ok := tree.RowCenterY(row)
		if !ok {
			y = tree.Bounds().Y
		}
		// Carried out of the pane toward the Columns table — where a real drag
		// takes it, and clear of the rows so the ghost itself is readable.
		b := tree.Bounds()
		surf.DrawSurfaceAlpha(ghost, image.Pt(b.X+b.W-b.W/4, y+b.H/2), 0.5)
	}
}

// buildPalette returns a populated palette with two sections expanded so
// the screenshot captures the row chrome.
func buildPalette() core.Widget {
	p := garnishcards.NewPalette()
	body := core.FindByID(p, "palette-body")
	if body == nil {
		return p
	}
	// Two representative groups with a handful of entries each. Mirrors
	// what populatePalette generates from GlimmerSections — using
	// hand-picked names keeps the snapshot deterministic.
	inputsSec := pages.PaletteSection{
		Title: "Inputs",
		Entries: []pages.PaletteEntry{
			{Type: "Button", Label: "Button"},
			{Type: "Checkbox", Label: "Checkbox"},
			{Type: "ButtonGroup", Label: "ButtonGroup"},
			{Type: "TextInput", Label: "TextInput"},
			{Type: "Slider", Label: "Slider"},
		},
	}
	displaySec := pages.PaletteSection{
		Title: "Display",
		Entries: []pages.PaletteEntry{
			{Type: "Avatar", Label: "Avatar"},
			{Type: "Badge", Label: "Badge"},
			{Type: "NotificationList", Label: "Notification list"},
		},
	}
	containersSec := pages.PaletteSection{
		Title: "Containers",
		Entries: []pages.PaletteEntry{
			{Type: "Container", Label: "Container"},
			{Type: "TabView", Label: "TabView"},
		},
	}
	for i, sec := range []pages.PaletteSection{inputsSec, displaySec, containersSec} {
		grp := pages.BuildPaletteGroup(sec.Title, sec.Entries, nil)
		// Expand the first two so the screenshot shows item rows in addition
		// to section headers.
		if i < 2 {
			if acc, ok := grp.(*inputs.Accordion); ok {
				acc.SetExpanded(true)
			}
		}
		body.AddChild(grp)
	}
	return p
}

// buildPaletteItem renders a single draggable row at the size the
// palette uses. Useful for a tight visual diff against MUI list-items.
func buildPaletteItem() core.Widget {
	return pages.NewPaletteItem("Button", "Button", nil)
}

// buildInspector renders the inspector chrome populated with a handful
// of mock field rows so the styling of the label/control combos can be
// audited. Field rows mirror the production fieldStackedRow shape —
// layout-only BaseWidgets, not carded Containers — so this snapshot
// reflects how the real inspector reads.
func buildInspector() core.Widget {
	insp := garnishcards.NewInspector()
	body, _ := core.FindByID(insp, "inspector-body").(*inputs.Container)
	if body == nil {
		return insp
	}
	tok := theme.Active().Tokens
	// Match the spacing populateInspector applies in production.
	body.SetLayout(layout.NewVerticalLayout(tok.Space(3)))

	stacked := func(id, label string, control core.Widget) core.Widget {
		box := core.NewBaseWidget(id)
		box.SetLayout(layout.NewVerticalLayout(2))
		box.AddChild(inputs.NewLabel(id+"-lbl", label))
		box.AddChild(control)
		return box
	}
	inline := func(id, label string, control core.Widget) core.Widget {
		// A label beside its control with a 64dp label gutter.
		row := core.NewBaseWidget(id)
		row.SetLayout(layout.NewHorizontalLayout(8))
		lbl := inputs.NewLabel(id+"-lbl", label)
		lbl.SetMinSize(64, 0)
		row.AddChild(lbl)
		row.AddChild(control)
		return row
	}

	body.AddChild(inputs.NewLabel("ip-header", "Button"))

	idIn := inputs.NewTextInput("ip-id-in")
	idIn.SetText("submitButton")
	body.AddChild(stacked("ip-id", "ID", idIn))

	textIn := inputs.NewTextInput("ip-text-in")
	textIn.SetText("Submit")
	body.AddChild(stacked("ip-text", "Text", textIn))

	cb := inputs.NewCheckbox("ip-bool-cb", []string{""})
	cb.Selected[0] = true
	body.AddChild(inline("ip-bool", "Enabled", cb))

	enumCb := inputs.NewComboBox("ip-enum-cb", []string{"Filled", "Outlined", "Text"})
	enumCb.Selected = 0
	body.AddChild(stacked("ip-variant", "Variant", enumCb))

	num := inputs.NewNumberInput("ip-num-in")
	num.SetValue(8)
	num.Decimals = 0
	num.Step = 1
	num.SetMaxSize(4*tok.Space(4), 0)
	body.AddChild(inline("ip-spacing", "Spacing", num))

	return insp
}

// buildUMLTableCard builds a representative Table card without dragging
// in the full project package — uml.Card builds its own widget tree from
// pure data. Row primitives use core.BaseWidget for layout, mirroring
// the production fieldRowEditor / subscriberRowEditor shape so the
// snapshot reflects how real cards read.
func buildUMLTableCard() core.Widget {
	row := func(id, name, typ string) core.Widget {
		r := core.NewBaseWidget("row_" + id)
		r.SetLayout(layout.NewHorizontalLayout(8))
		r.AddChild(inputs.NewLabel("ln_"+id, name))
		typLbl := inputs.NewLabel("lt_"+id, ": "+typ)
		typLbl.SetMinSize(120, 0)
		r.AddChild(typLbl)
		return r
	}
	return uml.Card{
		NodeID:  "tbl_user",
		Header:  "User",
		Tooltip: "Table",
		Accent:  uml.CardPrimary,
		Sections: []uml.Section{
			{Title: "fields", Rows: []core.Widget{
				row("id", "id", "uuid"),
				row("email", "email", "string"),
				row("createdAt", "createdAt", "time"),
			}},
			{Title: "functions", Rows: []core.Widget{
				row("verify", "verify", "fn()"),
				row("avatar", "avatarURL", "fn() string"),
			}},
		},
	}.Build()
}

func buildUMLFileCard() core.Widget {
	row := func(id, name, typ string) core.Widget {
		r := core.NewBaseWidget("row_" + id)
		r.SetLayout(layout.NewHorizontalLayout(8))
		r.AddChild(inputs.NewLabel("ln_"+id, name))
		r.AddChild(inputs.NewLabel("lt_"+id, ": "+typ))
		return r
	}
	return uml.Card{
		NodeID:  "file_avatar",
		Header:  "AvatarImage",
		Tooltip: "File",
		Sections: []uml.Section{
			{Title: "fields", Rows: []core.Widget{
				row("path", "path", "string"),
				row("size", "sizeBytes", "int"),
			}},
		},
	}.Build()
}

// buildFileExplorer renders the file explorer rooted at a virtual
// directory tree fed by a stubbed ReadDir. Avoids depending on the
// host filesystem so the snapshot is reproducible.
func buildFileExplorer() core.Widget {
	fe := files.NewFileExplorer("fe")
	fe.SuppressHeader = true
	tree := map[string][]files.FileEntry{
		"/proj": {
			{Path: "/proj/cmd", Name: "cmd", IsDir: true},
			{Path: "/proj/pages", Name: "pages", IsDir: true},
			{Path: "/proj/widgets", Name: "widgets", IsDir: true},
			{Path: "/proj/go.mod", Name: "go.mod"},
			{Path: "/proj/README.md", Name: "README.md"},
		},
		"/proj/pages": {
			{Path: "/proj/pages/designer.glimmer.go", Name: "designer.glimmer.go"},
			{Path: "/proj/pages/files.glimmer.go", Name: "files.glimmer.go"},
			{Path: "/proj/pages/inspector.go", Name: "inspector.go"},
		},
	}
	fe.ReadDir = func(p string) ([]files.FileEntry, error) {
		return tree[p], nil
	}
	fe.SetRoot("/proj")
	return fe
}

// buildFileDialog renders an OpenFileDialog with demo content.
// DesignMode is set explicitly: renderOne draws straight, bypassing the
// canvas path that would apply it, and a closed dialog draws nothing.
func buildFileDialog() core.Widget {
	fd := newDemoFileDialog()
	fd.SetDesignMode(true)
	return fd
}

// buildConfirmBody assembles the dialog body widgets that
// dialogs.ShowConfirm adds to a glimmer.Dialog — a body label + two action
// buttons styled to match the production widget (Text-variant Cancel,
// Text-variant Delete tinted Error). The actual modal scrim/dialog
// chrome is owned by dialogs.Dialog and only renders attached to a
// host; replicating the inner content lets us audit the styling.
func buildConfirmBody() core.Widget {
	box := core.NewBaseWidget("confirm")
	box.SetLayout(layout.NewVerticalLayout(16))
	box.AddChild(inputs.NewLabel("confirm-title", "Delete"))
	msg := inputs.NewLabel("confirm-msg", "Delete table \"User\"?\nThis cannot be undone.")
	msg.SetMinSize(280, 0)
	box.AddChild(msg)

	actions := core.NewBaseWidget("confirm-actions")
	actions.SetLayout(layout.NewHorizontalLayout(8))
	cancel := inputs.NewButton("confirm-cancel", "Cancel")
	cancel.SetVariant(theme.ButtonText)
	errFG := theme.Active().Tokens.Error
	confirm := inputs.NewButton("confirm-confirm", "Delete")
	confirm.NormalStyle = &render.Style{TextColor: &errFG}
	confirm.SetVariant(theme.ButtonText)
	actions.AddChild(cancel)
	actions.AddChild(confirm)
	box.AddChild(actions)
	return box
}

// buildConnect returns a SignalConnector pre-populated for the given state
// so each shot captures one rendering scenario (no args, color arg, int arg,
// two args, mixed wires, multi-signal source). Page handlers are synthesized
// here rather than scanned so the snapshot doesn't depend on any sibling
// .go files.
func buildConnect(state string) func() core.Widget {
	return func() core.Widget {
		reg := catalog.New()
		doc := &models.Document{
			Root: models.NodeJSON{
				ID: "designer", Type: "Designer",
				Children: []models.NodeJSON{
					{Type: "Button", ID: "btn1"},
					{Type: "Chip", ID: "chip1"},
					{Type: "Label", ID: "lbl1"},
				},
			},
		}

		sc := garnishcards.NewSignalConnector("connect", reg, doc)
		sc.SetPageHandlers([]catalog.MethodEntry{
			{Name: "HandleClick", ParamTypes: nil},
			{Name: "SetColor", ParamTypes: []string{"color.RGBA"}},
			{Name: "SetErrorCount", ParamTypes: []string{"int"}},
			{Name: "TwoArgs", ParamTypes: []string{"int", "bool"}},
			// Page handlers used by the 2-arg "from signal" shots: a
			// signal(bool) wires into HandleStateAt's bool slot while
			// the int slot stays a constant; HandleBoolPair has TWO bool
			// slots so the user can pick which one receives the payload.
			{Name: "HandleStateAt", ParamTypes: []string{"int", "bool"}},
			{Name: "HandleBoolPair", ParamTypes: []string{"bool", "bool"}},
			// Page handlers used by the 2-payload-signal shot: a signal
			// carrying (row int, col int) routes into HandleCellEdit
			// with a label string the user supplies as a constant.
			{Name: "HandleCellEdit", ParamTypes: []string{"int", "int", "string"}},
			{Name: "ScrollToCell", ParamTypes: []string{"int", "int"}},
		})

		// Add a switch-group rail so the "Changed(int)" signal scenarios
		// have a sender with a typed payload.
		doc.Root.Children = append(doc.Root.Children, models.NodeJSON{Type: "ButtonGroup", ID: "sw1"})

		// Register a synthetic "DataGrid" widget with a multi-payload
		// signal — CellEdited(row int, col int) — so the connector has
		// something realistic to demo for the 2-payload scenarios. The
		// glimmer catalog has no multi-payload signals today; this
		// overlay entry is what those widgets would look like once they
		// land. The connector only reads Signals/Methods/Type, so we
		// leave construction-time fields zero.
		reg.Register(&catalog.Entry{
			Type:        "DataGrid",
			Constructor: "NewDataGrid",
			Qualifier:   "inputs",
			Signals: []catalog.SignalEntry{
				{Name: "CellEdited", ParamTypes: []string{"int", "int"}},
				{Name: "Selected", ParamTypes: []string{"int", "int"}},
			},
		})
		doc.Root.Children = append(doc.Root.Children, models.NodeJSON{Type: "DataGrid", ID: "grid1"})

		sourceID, sourceType := "btn1", "Button"
		mkWire := func(sigName, method string, args ...models.Arg) models.Wire {
			return models.Wire{
				SenderID: sourceID, SenderType: sourceType,
				SignalName: sigName,
				ReceiverID: "designer", ReceiverType: "Designer",
				Method: method, Args: args,
			}
		}
		switch state {
		case "empty":
			// no wires — shows just the "Add handler…" dropdown
		case "noargs":
			doc.Wires = []models.Wire{mkWire("Clicked", "HandleClick")}
		case "color":
			doc.Wires = []models.Wire{mkWire("Clicked", "SetColor",
				models.Arg{Type: "color.RGBA", Value: "#3b82f6ff"})}
		case "int":
			doc.Wires = []models.Wire{mkWire("Clicked", "SetErrorCount",
				models.Arg{Value: 5})}
		case "twoargs":
			doc.Wires = []models.Wire{mkWire("Clicked", "TwoArgs",
				models.Arg{Value: 7}, models.Arg{Value: true})}
		case "mixed", "mixed-hover":
			doc.Wires = []models.Wire{
				mkWire("Clicked", "HandleClick"),
				mkWire("Clicked", "SetColor",
					models.Arg{Type: "color.RGBA", Value: "#10b981ff"}),
				mkWire("Clicked", "TwoArgs",
					models.Arg{Value: 42}, models.Arg{Value: false}),
			}
		case "multisig":
			sourceID, sourceType = "chip1", "Chip"
			doc.Wires = []models.Wire{
				{SenderID: "chip1", SenderType: "Chip", SignalName: "Clicked",
					ReceiverID: "designer", ReceiverType: "Designer", Method: "HandleClick"},
				{SenderID: "chip1", SenderType: "Chip", SignalName: "Deleted",
					ReceiverID: "designer", ReceiverType: "Designer", Method: "SetErrorCount",
					Args: []models.Arg{{Value: 1}}},
			}
		case "2arg-int-into-int-bool":
			// ButtonGroup.Changed(int) → HandleStateAt(int, bool). The int
			// payload threads into slot 0; slot 1 stays a constant bool.
			sourceID, sourceType = "sw1", "ButtonGroup"
			doc.Wires = []models.Wire{
				{SenderID: "sw1", SenderType: "ButtonGroup", SignalName: "Changed", SignalParamType: "int",
					ReceiverID: "designer", ReceiverType: "Designer", Method: "HandleStateAt",
					Args: []models.Arg{
						{Type: "int", FromSignal: true},
						{Value: true},
					}},
			}
		case "2arg-pick-slot0":
			// HandleCellEdit has TWO int slots, so the from-signal
			// toggle has somewhere to move. This shot has the payload
			// in slot 0; the slot-0 toggle is filled, slot 1's toggle
			// is flat (constant number visible).
			sourceID, sourceType = "sw1", "ButtonGroup"
			doc.Wires = []models.Wire{
				{SenderID: "sw1", SenderType: "ButtonGroup", SignalName: "Changed", SignalParamType: "int",
					ReceiverID: "designer", ReceiverType: "Designer", Method: "HandleCellEdit",
					Args: []models.Arg{
						{Type: "int", FromSignal: true},
						{Value: 0},
						{Value: "edited"},
					}},
			}
		case "2arg-pick-slot1":
			// Same wire but the user clicked the slot-1 toggle so the
			// payload moved to the second slot. Slot 0 reverted to a
			// constant number.
			sourceID, sourceType = "sw1", "ButtonGroup"
			doc.Wires = []models.Wire{
				{SenderID: "sw1", SenderType: "ButtonGroup", SignalName: "Changed", SignalParamType: "int",
					ReceiverID: "designer", ReceiverType: "Designer", Method: "HandleCellEdit",
					Args: []models.Arg{
						{Value: 3},
						{Type: "int", FromSignal: true},
						{Value: "edited"},
					}},
			}
		case "2sig-into-3arg":
			// DataGrid.CellEdited(row int, col int) → HandleCellEdit(int, int, string).
			// Both signal payloads thread into the two int slots — row to
			// arg 0 (v0), col to arg 1 (v1). The string slot stays a
			// constant "label". Demonstrates the multi-payload routing UI:
			// each FromSignal chip is tagged "v0:int" / "v1:int" so the
			// user can tell which signal arg feeds which slot.
			sourceID, sourceType = "grid1", "DataGrid"
			doc.Wires = []models.Wire{
				{SenderID: "grid1", SenderType: "DataGrid", SignalName: "CellEdited",
					SignalParamTypes: []string{"int", "int"},
					ReceiverID:       "designer", ReceiverType: "Designer", Method: "HandleCellEdit",
					Args: []models.Arg{
						{Type: "int", FromSignal: true, FromSignalIdx: 0},
						{Type: "int", FromSignal: true, FromSignalIdx: 1},
						{Value: "edited"},
					}},
			}
		case "2sig-swapped":
			// Same handler, but the user clicked the toggles to swap
			// which signal arg feeds which slot: arg 0 now reads v1
			// (col), arg 1 reads v0 (row). The string is still constant.
			// Visualises that the FromSignalIdx chip travels with the
			// chosen payload index, not the slot position.
			sourceID, sourceType = "grid1", "DataGrid"
			doc.Wires = []models.Wire{
				{SenderID: "grid1", SenderType: "DataGrid", SignalName: "CellEdited",
					SignalParamTypes: []string{"int", "int"},
					ReceiverID:       "designer", ReceiverType: "Designer", Method: "HandleCellEdit",
					Args: []models.Arg{
						{Type: "int", FromSignal: true, FromSignalIdx: 1},
						{Type: "int", FromSignal: true, FromSignalIdx: 0},
						{Value: "edited"},
					}},
			}
		case "2arg-allconst":
			// Button.Clicked (nullary signal) → HandleStateAt(int, bool).
			// No signal payload to thread, so both slots are constants
			// and no toggles render — verifies the from-signal affordance
			// only shows up when it would do something useful.
			doc.Wires = []models.Wire{
				mkWire("Clicked", "HandleStateAt",
					models.Arg{Value: 7}, models.Arg{Value: true}),
			}
		}

		sc.SetSource(sourceID, sourceType)

		// "mixed-hover" forces a handler row's hover state via
		// Tree.SetHot on the Connections grid's inner tree so the snapshot
		// shows the hovered row's wash; delete is the row's always-visible
		// trailing action now, not a hover-revealed ✕.
		if state == "mixed-hover" {
			if tree, ok := core.FindByID(sc, "Connections-tree").(*inputs.Tree); ok {
				// visible: [Clicked, HandleClick, SetColor, TwoArgs, Add…].
				// Index 2 is the SetColor row — a constant-args handler.
				vis := tree.VisibleNodes()
				if len(vis) > 2 {
					tree.SetHot(vis[2])
				}
			}
		}
		return sc
	}
}

func main() {
	// Rendering all shots takes a while, which makes it a poor fit for
	// iterating on one widget. -filter narrows the run to the shots whose
	// name contains a substring.
	filter := flag.String("filter", "", "only render shots whose name contains this substring")
	list := flag.Bool("list", false, "print every shot name and exit without rendering")
	oneWidget := flag.String("widget", "", "render one project widget by type name (DataSourcePicker, pages.DataSourcePicker, garnishcards.FontCard) without a table entry, for iterating")
	oneW := flag.Int("w", 960, "canvas width for -widget")
	oneH := flag.Int("h", 900, "canvas height for -widget")
	oneOut := flag.String("o", "", "output PNG path for -widget (default docs/shots/oneshot-<name>.png)")
	oneLayout := flag.String("layout", "", "also write the -widget layout map (JSON [{id,x,y,w,h,type}]) to this path")
	dark := flag.Bool("dark", false, "render on the dark theme (default light)")
	flag.Parse()

	if *dark {
		theme.SetTheme(themes.Dark())
	} else {
		theme.SetTheme(themes.Light())
	}

	if *oneWidget != "" {
		renderWidget(*oneWidget, *oneW, *oneH, *oneOut, *oneLayout)
		return
	}

	outDir := filepath.Join("docs", "shots")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		log.Fatalf("mkdir %s: %v", outDir, err)
	}

	shots := shotTable()

	seen := map[string]bool{}
	for _, s := range shots {
		key := s.dir + "\x00" + s.name
		if seen[key] {
			log.Fatalf("duplicate shot (dir=%q, name=%q)", s.dir, s.name)
		}
		seen[key] = true
	}

	if *list {
		for _, s := range shots {
			fmt.Println(s.name)
		}
		return
	}

	if *filter != "" {
		var kept []shot
		for _, s := range shots {
			if strings.Contains(strings.ToLower(s.name), strings.ToLower(*filter)) {
				kept = append(kept, s)
			}
		}
		if len(kept) == 0 {
			log.Fatalf("no shot name contains %q (use -list to see them)", *filter)
		}
		fmt.Printf("filter %q: rendering %d of %d shots\n", *filter, len(kept), len(shots))
		shots = kept
	}

	for _, s := range shots {
		if err := renderOne(outDir, s); err != nil {
			log.Printf("%s: %v", s.name, err)
			continue
		}
		fmt.Printf("ok  %s.png\n", s.name)
	}
}
