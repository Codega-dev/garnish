package cards

import (
	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
	"example.com/garnish/app/sourcetrip"
	"example.com/garnish/app/views"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/graphs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Materialize converts a parsed Document into a live widget tree using reg,
// with no designer chrome attached. The result is the same widget the
// .glimmer.go file's Build() function would produce — suitable for headless
// rendering without the Canvas / inspector / palette plumbing.
//
// Tab rails and steppers are rebuilt with the same functions the canvas uses.
//
// A root that is a registered project widget is built as a shell and filled
// from the document's children (same as the canvas); a node the file declares
// hidden is hidden (unlike the canvas, which keeps it selectable so a hidden
// widget stays selectable).
//
// It lives here rather than in pages because everything it needs (the
// registry, the node model, sourcetrip, and the tab-container seam below) sits
// at or under this layer. Keeping it in pages forced every headless renderer
// to either import the whole designer or clone this function, and made pages a
// dependency of the conformance renderer — which in turn made pages unable to
// depend on anything that renders.
//
// Returns nil when reg has no entry for the document's root type. Style,
// hints, and schema props are applied per node so the output matches the
// canvas's live rendering byte-for-byte.
func Materialize(reg *catalog.Registry, doc *models.Document) core.Widget {
	if reg == nil || doc == nil {
		return nil
	}
	return applyDeclaredVisible(&doc.Root, materializeNode(reg, &doc.Root, doc.Root.ID, true))
}

// MaterializeNode materializes one node (and its subtree) into a live widget.
// Exported so the canvas layer can share the headless path; Materialize is
// the document-level entry point. recvID is the document root's id — what
// goread resolves <recv>.ID() to in this document — so receiver-id opaque
// builders (newX(r.ID()+".a")) build a widget whose id carries the root id
// plus the file's suffix. Callers materializing a bare subtree without a
// document pass "" (literal-only builders still work; receiver-id builders
// build with an empty root).
//
// A root that is a registered project widget is built as a shell and filled
// from the document's children (same as the canvas); a node the file declares
// hidden is hidden (unlike the canvas, which keeps it selectable so a hidden
// widget stays selectable).
func MaterializeNode(reg *catalog.Registry, node *models.NodeJSON, recvID string) core.Widget {
	return applyDeclaredVisible(node, materializeNode(reg, node, recvID, false))
}

// materializeNode builds the live widget for node without applying the node's
// declared visibility. Materialize and MaterializeNode wrap it with
// applyDeclaredVisible; the recursion below keeps calling MaterializeNode so
// every node in the subtree gets its own visibility applied.
func materializeNode(reg *catalog.Registry, node *models.NodeJSON, recvID string, isRoot bool) core.Widget {
	// A LiveWidget node is a staging host, not a catalog widget: the
	// renderer fills it per row from the component the row names (see
	// GlimmerView's live pass). Materializing the empty host keeps the
	// layout slot even where no row ever arrives.
	if node.Type == views.LiveWidgetType {
		host := inputs.NewContainer(node.ID)
		host.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))
		return host
	}
	// A registered staged node is a staging host too: pages registers its
	// finding stager from init, filled per row like the live pass above.
	if stage, ok := stagedNodes[node.Type]; ok && stage != nil {
		return stagedHost(node.ID)
	}
	// An opaque node (a same-package constructor the catalog does not know)
	// builds the real widget where the generated GlimmerFileBuilders tables
	// hold its call key, else draws as a labelled placeholder. Either form
	// still hosts whatever children the file adds to it.
	if node.Type == sourcetrip.OpaqueType {
		host := sourcetrip.ConstructOpaque(node.Props, recvID)
		if host == nil {
			host = OpaquePlaceholder(node)
		}
		applyOpaqueDeclaredVisible(node, host)
		for i := range node.Children {
			if child := MaterializeNode(reg, &node.Children[i], recvID); child != nil {
				host.AddChild(child)
			}
		}
		return host
	}
	entry := reg.Get(node.Type)
	if entry == nil {
		return nil
	}
	constructKey := entry.ConstructKey()
	rootShell := isRoot && sourcetrip.IsProjectWidget(constructKey)
	if rootShell {
		constructKey = catalog.RootRegistryKey
	}
	w := sourcetrip.Construct(constructKey, node.ID, node.Props)
	if w == nil {
		return nil
	}
	// Project widgets arrive with their subtree already built: the
	// constructor runs the same Build() the document was parsed from, so the
	// document's children ARE the constructor's children. Appending them
	// again duplicates every code-built child (two vm-panels, two
	// Splitter2s, two review-cards) and poisons every headless consumer —
	// pagecheck escapes, staged ticket pictures, renders. Opaque atoms take
	// no document children; a constructor that built nothing still falls
	// through to the loop below.
	if !rootShell && !entry.AcceptsChildren && len(w.Children()) > 0 {
		return w
	}
	if _, isGraph := w.(*graphs.Graph); isGraph {
		// A graph's first doc child is its node template: a stamping
		// prototype, never a visible child (same rule as the canvas path).
		return w
	}
	// Tab rails and steppers are rebuilt with the same functions the canvas
	// uses, so icons, spacers, menu actions and authored step labels all
	// match the designer canvas.
	if tc, ok := w.(nodeops.TabContainer); ok {
		contentByID := map[string]core.Widget{}
		for i := range node.Children {
			if child := MaterializeNode(reg, &node.Children[i], recvID); child != nil {
				contentByID[node.Children[i].ID] = child
			}
		}
		nodeops.ApplyTabsInOrder(tc, node, contentByID, nil)
		return w
	}
	if sc, ok := w.(nodeops.StepContainer); ok {
		contentByID := map[string]core.Widget{}
		for i := range node.Children {
			if child := MaterializeNode(reg, &node.Children[i], recvID); child != nil {
				contentByID[node.Children[i].ID] = child
			}
		}
		nodeops.ApplyStepsInOrder(sc, node, contentByID)
		return w
	}
	for i := range node.Children {
		child := MaterializeNode(reg, &node.Children[i], recvID)
		if child == nil {
			continue
		}
		w.AddChild(child)
		// Toolbar fold policy rides on the section child node
		// (Props["toolbarPriority"]/["toolbarCollapse"]) — apply it once
		// the section is parented, mirroring the emitted Build calls.
		if tb, ok := w.(*inputs.Toolbar); ok {
			applyToolbarSectionPolicy(tb, child, node.Children[i].Props)
		}
	}
	return w
}

// applyDeclaredVisible hides w when the file declares it hidden
// (props["Visible"] is the bool false, from a declared SetVisible(false)).
// Unlike the canvas — which keeps a hidden widget visible so it stays
// selectable — a headless preview has no selection and shows what Build()
// builds. Returns w unchanged otherwise.
func applyDeclaredVisible(node *models.NodeJSON, w core.Widget) core.Widget {
	if w == nil || node == nil {
		return w
	}
	if v, ok := node.Props["Visible"]; ok {
		if hidden, isBool := v.(bool); isBool && !hidden {
			if base := w.Base(); base != nil {
				base.SetVisible(false)
			}
		}
	}
	return w
}

// applyOpaqueDeclaredVisible hides an opaque node's widget when its Build
// declares it hidden. The reader keeps an opaque node's calls verbatim under
// props["opaqueCalls"] rather than as modelled props, so a declared
// SetVisible(false) never reaches applyDeclaredVisible; the last SetVisible
// call with a literal argument wins, as it does when Build runs.
func applyOpaqueDeclaredVisible(node *models.NodeJSON, w core.Widget) {
	if w == nil || node == nil || w.Base() == nil {
		return
	}
	calls, _ := node.Props["opaqueCalls"].([]interface{})
	hidden := false
	for _, c := range calls {
		switch c {
		case "SetVisible(false)":
			hidden = true
		case "SetVisible(true)":
			hidden = false
		}
	}
	if hidden {
		w.Base().SetVisible(false)
	}
}

// applyToolbarSectionPolicy reads a materialized section child's fold
// policy props into the live bar. Numbers arrive as float64 through JSON,
// so every numeric shape coerces; unknown collapse words are ignored
// (the bar's model-derived default stands).
func applyToolbarSectionPolicy(tb *inputs.Toolbar, child core.Widget, props map[string]interface{}) {
	if p, ok := props["toolbarPriority"]; ok {
		var n int
		var valid bool
		switch v := p.(type) {
		case int:
			n, valid = v, true
		case int64:
			n, valid = int(v), true
		case float64:
			n, valid = int(v), true
		}
		if valid {
			tb.SetSectionPriority(child, n)
		}
	}
	if c, ok := props["toolbarCollapse"].(string); ok {
		// Collapse mode addresses groups only; embedded widgets and
		// dividers never fold, so the mode is meaningless for them.
		g, ok := child.(*inputs.ButtonGroup)
		if !ok {
			return
		}
		switch c {
		case "compact":
			tb.SetSectionCollapse(g, inputs.ToolbarCollapseCompact)
		case "spill":
			tb.SetSectionCollapse(g, inputs.ToolbarCollapseSpill)
		}
	}
}
