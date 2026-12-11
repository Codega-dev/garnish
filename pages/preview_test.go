package pages

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/sourcetrip"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestMaterialize_RebuildsTreeFromDoc covers the live-preview path:
// pages.Materialize must produce a non-nil widget for every node in the
// document, with children attached. This is what cmd/garnish-preview
// runs against — if it ever silently dropped a node, the preview would
// disagree with the editor's canvas.
func TestMaterialize_RebuildsTreeFromDoc(t *testing.T) {
	reg := catalog.New()

	doc := models.New() // single Container root
	// Stash a Button child to confirm recursion.
	doc.Root.Children = []models.NodeJSON{{
		Type:  "Button",
		ID:    "btn-go",
		Props: map[string]interface{}{"text": "Go"},
	}}

	w := Materialize(reg, doc)
	if w == nil {
		t.Fatal("Materialize returned nil")
	}
	if got := len(w.Children()); got != 1 {
		t.Errorf("root child count: got %d, want 1", got)
	}
}

// TestMaterialize_NilDocReturnsNil is the defensive case — callers
// passing a nil registry or doc shouldn't crash; the preview binary
// degrades gracefully to a "couldn't load" status.
func TestMaterialize_NilDocReturnsNil(t *testing.T) {
	if Materialize(nil, nil) != nil {
		t.Error("Materialize(nil, nil) should return nil")
	}
	if Materialize(catalog.New(), nil) != nil {
		t.Error("Materialize(reg, nil) should return nil")
	}
}

// TestMaterialize_UnknownTypeReturnsNil exercises the catalog miss
// path — a doc containing a widget the registry doesn't know about
// produces nil rather than panicking. This protects future-proofing:
// a project saved with a newer widget catalog can still be opened in
// an older garnish-preview binary; the preview just shows nothing
// instead of crashing.
func TestMaterialize_UnknownTypeReturnsNil(t *testing.T) {
	reg := catalog.New()
	doc := &models.Document{
		Version: models.CurrentVersion,
		Root: models.NodeJSON{
			Type: "ThisTypeDoesNotExistInTheCatalog",
			ID:   "ghost",
		},
	}
	if Materialize(reg, doc) != nil {
		t.Error("Materialize for unknown type should return nil")
	}
}

// TestMaterialize_OpaqueNodeDrawsLabelledPlaceholder pins that an opaque node
// neither vanishes nor crashes the preview: it draws as a box naming its
// callee, and its sibling still draws.
func TestMaterialize_OpaqueNodeDrawsLabelledPlaceholder(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	doc.Root.Children = []models.NodeJSON{
		{Type: sourcetrip.OpaqueType, ID: "strip", Props: map[string]interface{}{
			sourcetrip.OpaqueCalleeKey: "newAttachmentStrip",
			sourcetrip.OpaqueCallKey:   `newAttachmentStrip("strip")`,
		}},
		{Type: "Button", ID: "btn-go", Props: map[string]interface{}{"text": "Go"}},
	}
	w := Materialize(reg, doc)
	if w == nil {
		t.Fatal("Materialize returned nil")
	}
	if got := len(w.Children()); got != 2 {
		t.Fatalf("root children = %d, want 2 (placeholder + button)", got)
	}
	box := core.FindByID(w, "strip")
	if box == nil || len(box.Children()) != 1 {
		t.Fatalf("placeholder box missing or empty: %v", box)
	}
	if doc.Root.Children[0].Type != sourcetrip.OpaqueType {
		t.Error("Materialize mutated the document")
	}
}

// opaqueDoc is a container root holding one opaque child with the given call
// key, then a Button after it so slot order is observable.
func opaqueDoc(call string) *models.Document {
	doc := models.New()
	doc.Root.Children = []models.NodeJSON{
		{Type: sourcetrip.OpaqueType, ID: "op-1", Props: map[string]interface{}{
			sourcetrip.OpaqueCalleeKey: "newProbe",
			sourcetrip.OpaqueCallKey:   call,
		}},
		{Type: "Button", ID: "btn-after", Props: map[string]interface{}{"text": "Go"}},
	}
	return doc
}

// TestMaterialize_OpaqueKeyInTableBuildsRealWidget: a registered table that
// holds the node's call key replaces the placeholder with the real widget, in
// the same sibling slot.
func TestMaterialize_OpaqueKeyInTableBuildsRealWidget(t *testing.T) {
	sourcetrip.RegisterGlimmerFileBuilders("example.com/test/probe", func() map[string]func(recvID string) core.Widget {
		return map[string]func(recvID string) core.Widget{
			"newProbe(1)": func(recvID string) core.Widget { return inputs.NewLabel("probe-real", "real") },
		}
	})
	w := Materialize(catalog.New(), opaqueDoc("newProbe(1)"))
	if w == nil {
		t.Fatal("Materialize returned nil")
	}
	if core.FindByID(w, "probe-real") == nil {
		t.Fatal("the table's widget is not in the tree")
	}
	if core.FindByID(w, "op-1") != nil {
		t.Error("the placeholder is still in the tree")
	}
	kids := w.Children()
	if len(kids) != 2 || kids[0].ID() != "probe-real" || kids[1].ID() != "btn-after" {
		t.Errorf("children = %v, want the built widget then btn-after", ids(kids))
	}
}

// TestMaterialize_OpaqueKeyMissingKeepsPlaceholder: an unknown key (stale
// table or unsupported call) keeps the placeholder and does not panic, however
// many times it is materialized.
func TestMaterialize_OpaqueKeyMissingKeepsPlaceholder(t *testing.T) {
	for i := 0; i < 2; i++ {
		w := Materialize(catalog.New(), opaqueDoc("noSuchCtor(2)"))
		if w == nil {
			t.Fatal("Materialize returned nil")
		}
		if core.FindByID(w, "op-1") == nil {
			t.Fatal("the placeholder is missing")
		}
		if got := len(w.Children()); got != 2 {
			t.Errorf("child count = %d, want 2", got)
		}
	}
}

func ids(ws []core.Widget) []string {
	out := make([]string, len(ws))
	for i, w := range ws {
		out[i] = w.ID()
	}
	return out
}

func glimmerInputsFile(t *testing.T, name string) string {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Skipf("getwd: %v", err)
		return ""
	}
	root := filepath.Dir(cwd)
	for _, dir := range []string{
		filepath.Join(root, "..", "glimmer", "inputs"),
		filepath.Join(root, "..", "glimmer-plan-task-cbf74d42-b30", "inputs"),
	} {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	t.Skipf("glimmer checkout not found for %s (root %s)", name, root)
	return ""
}

func previewHasOpaqueLabel(w core.Widget) bool {
	found := false
	var walk func(x core.Widget)
	walk = func(x core.Widget) {
		if x == nil || found {
			return
		}
		if strings.HasSuffix(x.ID(), ".opaque-label") {
			found = true
			return
		}
		for _, c := range x.Children() {
			walk(c)
		}
	}
	walk(w)
	return found
}

// TestMaterialize_ChatOpaqueBuildsRealWidgets opens the real chat file through
// the preview path: the strip and spinner build real widgets with
// root-id-based ids and no placeholders.
func TestMaterialize_ChatOpaqueBuildsRealWidgets(t *testing.T) {
	path := glimmerInputsFile(t, "chat.glimmer.go")
	reg := catalog.New()
	doc, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	if doc.Root.ID != "chat" {
		t.Fatalf("root id = %q, want chat", doc.Root.ID)
	}
	w := Materialize(reg, doc)
	if w == nil {
		t.Fatal("Materialize returned nil")
	}
	if got := core.FindByID(w, "chat.composer.attachments"); got == nil {
		t.Error(`no widget with id "chat.composer.attachments" (receiver-id builder)`)
	} else if ts := fmt.Sprintf("%T", got); !strings.Contains(ts, "chatAttachmentStrip") {
		t.Errorf("strip type = %s, want substring %q", ts, "chatAttachmentStrip")
	}
	if got := core.FindByID(w, "{ID}.composer.busy"); got == nil {
		t.Error(`no widget with id "{ID}.composer.busy" (catalogued spinner)`)
	} else if ts := fmt.Sprintf("%T", got); !strings.Contains(ts, "ProgressBar") {
		t.Errorf("spinner type = %s, want substring %q", ts, "ProgressBar")
	}
	if previewHasOpaqueLabel(w) {
		t.Error("placeholder still in preview for chat opaque nodes")
	}
}

// TestMaterialize_ChatMessageCardOpaqueBuildsRealWidgets opens the real
// message-card file through the preview path.
func TestMaterialize_ChatMessageCardOpaqueBuildsRealWidgets(t *testing.T) {
	path := glimmerInputsFile(t, "chat_message_card.glimmer.go")
	reg := catalog.New()
	doc, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	if doc.Root.ID != "chatMessageCard" {
		t.Fatalf("root id = %q, want chatMessageCard", doc.Root.ID)
	}
	w := Materialize(reg, doc)
	if w == nil {
		t.Fatal("Materialize returned nil")
	}
	for _, tc := range []struct {
		runtimeID string
		typeSub   string
	}{
		{"chatMessageCard.row", "chatBubbleRow"},
		{"chatMessageCard.bubble.attachments", "chatAttachmentStrip"},
	} {
		got := core.FindByID(w, tc.runtimeID)
		if got == nil {
			t.Errorf("no widget with id %q", tc.runtimeID)
			continue
		}
		if ts := fmt.Sprintf("%T", got); !strings.Contains(ts, tc.typeSub) {
			t.Errorf("widget %q type = %s, want substring %q", tc.runtimeID, ts, tc.typeSub)
		}
	}
	if got := core.FindByID(w, "chatMessageCard.view"); got == nil {
		t.Error(`no widget with id "chatMessageCard.view"`)
	} else if ts := fmt.Sprintf("%T", got); !strings.Contains(ts, "MessageView") && !strings.Contains(ts, "Editor") && !strings.Contains(ts, "Label") {
		t.Errorf("view type = %s, want MessageView/Editor/Label", ts)
	}
	if previewHasOpaqueLabel(w) {
		t.Error("placeholder still in preview for message-card opaque nodes")
	}
}
