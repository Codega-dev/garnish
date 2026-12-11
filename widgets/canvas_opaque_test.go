package widgets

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

func ensureGlimmerInputsTable() {
	sourcetrip.RegisterGlimmerFileBuilders("github.com/ricochet2200/glimmer/inputs", inputs.GlimmerFileBuilders)
}

func canvasHasOpaqueLabel(t *testing.T, c *Canvas) bool {
	t.Helper()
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
		for _, ch := range x.Children() {
			walk(ch)
		}
	}
	walk(c)
	return found
}

// TestCanvas_OpaqueNodeIsOnTheCanvas pins the designer half of opaque nodes:
// the live canvas (not only the headless preview) builds a selectable
// CanvasNode for an opaque child, keeps the children the file adds to it,
// and can delete it like any other node.
func TestCanvas_OpaqueNodeIsOnTheCanvas(t *testing.T) {
	doc := models.New()
	doc.Root.Children = []models.NodeJSON{
		{
			Type: sourcetrip.OpaqueType, ID: "strip",
			Props: map[string]interface{}{
				sourcetrip.OpaqueCalleeKey: "newAttachmentStrip",
				sourcetrip.OpaqueCallKey:   `newAttachmentStrip("strip")`,
			},
			Children: []models.NodeJSON{{Type: "Button", ID: "inner", Props: map[string]interface{}{"text": "In"}}},
		},
		{Type: "Button", ID: "after", Props: map[string]interface{}{"text": "Go"}},
	}
	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	c.Reset(doc)

	var strip *CanvasNode
	for _, n := range c.nodes {
		if n.NodeID == "strip" {
			strip = n
		}
	}
	if strip == nil {
		t.Fatal("opaque node has no CanvasNode: it vanished from the canvas")
	}
	if !strip.isContainer {
		t.Error("an opaque node the file adds children to must host them")
	}
	if core.FindByID(strip, "inner") == nil {
		t.Error("the opaque node's child is not on the canvas")
	}
	if core.FindByID(c, "after") == nil {
		t.Error("the sibling after the opaque node is not on the canvas")
	}

	c.SelectNode("strip")
	if c.Selected() != "strip" {
		t.Fatalf("selected = %q, want strip", c.Selected())
	}
	if !c.Delete("strip") {
		t.Fatal("Delete(strip) refused")
	}
	if doc.FindByID("strip") != nil || doc.FindByID("inner") != nil {
		t.Error("Delete left the opaque node or its child in the document")
	}
}

// TestCanvas_ChatOpaqueBuildsRealWidgets opens the real chat file on the live
// canvas: the attachment strip and busy spinner draw as real widgets (not
// placeholders) with root-id-based ids.
func TestCanvas_ChatOpaqueBuildsRealWidgets(t *testing.T) {
	ensureGlimmerInputsTable()
	path := glimmerInputsFile(t, "chat.glimmer.go")
	reg := catalog.New()
	doc, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	if doc.Root.ID != "chat" {
		t.Fatalf("root id = %q, want chat", doc.Root.ID)
	}
	c := NewCanvas(reg, doc, func(string) {}, func() {})
	c.Reset(doc)
	if got := core.FindByID(c, "chat.composer.attachments"); got == nil {
		t.Error(`no live widget with id "chat.composer.attachments"`)
	} else if ts := fmt.Sprintf("%T", got); !strings.Contains(ts, "chatAttachmentStrip") {
		t.Errorf("strip type = %s, want substring %q", ts, "chatAttachmentStrip")
	}
	if got := core.FindByID(c, "{ID}.composer.busy"); got == nil {
		t.Error(`no live widget with id "{ID}.composer.busy"`)
	} else if ts := fmt.Sprintf("%T", got); !strings.Contains(ts, "ProgressBar") {
		t.Errorf("spinner type = %s, want substring %q", ts, "ProgressBar")
	}
	if canvasHasOpaqueLabel(t, c) {
		t.Error("placeholder (.opaque-label) still on canvas for chat opaque nodes")
	}
}

// TestCanvas_ChatMessageCardOpaqueBuildsRealWidgets opens the real message-card
// file on the live canvas: bubble row, strip and message view draw as real
// widgets with root-id-based ids.
func TestCanvas_ChatMessageCardOpaqueBuildsRealWidgets(t *testing.T) {
	ensureGlimmerInputsTable()
	path := glimmerInputsFile(t, "chat_message_card.glimmer.go")
	reg := catalog.New()
	doc, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	if doc.Root.ID != "chatMessageCard" {
		t.Fatalf("root id = %q, want chatMessageCard", doc.Root.ID)
	}
	c := NewCanvas(reg, doc, func(string) {}, func() {})
	c.Reset(doc)
	for _, tc := range []struct {
		runtimeID string
		typeSub   string
	}{
		{"chatMessageCard.row", "chatBubbleRow"},
		{"chatMessageCard.bubble.attachments", "chatAttachmentStrip"},
	} {
		got := core.FindByID(c, tc.runtimeID)
		if got == nil {
			t.Errorf("no live widget with id %q", tc.runtimeID)
			continue
		}
		if ts := fmt.Sprintf("%T", got); !strings.Contains(ts, tc.typeSub) {
			t.Errorf("widget %q type = %s, want substring %q", tc.runtimeID, ts, tc.typeSub)
		}
	}
	if got := core.FindByID(c, "chatMessageCard.view"); got == nil {
		t.Error(`no live widget with id "chatMessageCard.view"`)
	} else if ts := fmt.Sprintf("%T", got); !strings.Contains(ts, "MessageView") && !strings.Contains(ts, "Editor") && !strings.Contains(ts, "Label") {
		t.Errorf("view type = %s, want MessageView/Editor/Label", ts)
	}
	if canvasHasOpaqueLabel(t, c) {
		t.Error("placeholder (.opaque-label) still on canvas for message-card opaque nodes")
	}
}
