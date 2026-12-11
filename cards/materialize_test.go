package cards

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/sourcetrip"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// glimmerInputsFile resolves a glimmer inputs .glimmer.go path, trying the
// sibling checkout layouts the plan's gates use. go test runs each package
// with CWD set to that package's dir, so the repo root is its parent.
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

func hasOpaqueLabel(w core.Widget) bool {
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

// TestMaterialize_ChatOpaqueBuildsRealWidgets opens the real chat file: the
// attachment strip and busy spinner opaque nodes build real widgets whose ids
// carry the document root id (what goread resolves <recv>.ID() to), and no
// placeholder is drawn for them.
func TestMaterialize_ChatOpaqueBuildsRealWidgets(t *testing.T) {
	ensureGlimmerInputsTable()
	path := glimmerInputsFile(t, "chat.glimmer.go")
	reg := catalog.New()
	doc, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	if doc.Root.ID != "chat" {
		t.Fatalf("root id = %q, want chat (ReceiverVarName(Chat))", doc.Root.ID)
	}
	w := Materialize(reg, doc)
	if w == nil {
		t.Fatal("Materialize returned nil")
	}
	// The strip is opaque-built with the document root id; the spinner is a
	// catalogued shape ctor (NewCircularProgress -> ProgressBar) built with
	// the id-prefix form goread stores. Both are real widgets, no placeholder.
	if got := core.FindByID(w, "chat.composer.attachments"); got == nil {
		t.Error(`no widget with id "chat.composer.attachments" (receiver-id builder)`)
	} else if ts := fmt.Sprintf("%T", got); !strings.Contains(ts, "chatAttachmentStrip") {
		t.Errorf("strip type = %s, want substring %q", ts, "chatAttachmentStrip")
	}
	if got := core.FindByID(w, "{ID}.composer.busy"); got == nil {
		t.Error(`no widget with id "{ID}.composer.busy" (catalogued spinner)`)
	} else if ts := fmt.Sprintf("%T", got); !strings.Contains(ts, "ProgressBar") {
		t.Errorf("spinner type = %s, want substring %q", ts, "ProgressBar")
	} else if _, ok := got.(*inputs.ProgressBar); !ok {
		t.Errorf("spinner type = %T, want *inputs.ProgressBar", got)
	}
	if hasOpaqueLabel(w) {
		t.Error("placeholder (.opaque-label) still in tree for chat opaque nodes")
	}
}

// TestMaterialize_ChatMessageCardOpaqueBuildsRealWidgets opens the real
// message-card file: bubble row, strip and message view build real widgets
// with root-id-based ids and no placeholders.
func TestMaterialize_ChatMessageCardOpaqueBuildsRealWidgets(t *testing.T) {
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
			t.Errorf("no widget with id %q (receiver-id builder)", tc.runtimeID)
			continue
		}
		if ts := fmt.Sprintf("%T", got); !strings.Contains(ts, tc.typeSub) {
			t.Errorf("widget %q type = %s, want substring %q", tc.runtimeID, ts, tc.typeSub)
		}
	}
	// The view's concrete type depends on the editors registration (editors'
	// Editor when that package is linked, else the fallback label view); the
	// id is what the receiver-id builder guarantees.
	if got := core.FindByID(w, "chatMessageCard.view"); got == nil {
		t.Error(`no widget with id "chatMessageCard.view" (receiver-id builder)`)
	} else if ts := fmt.Sprintf("%T", got); !strings.Contains(ts, "MessageView") && !strings.Contains(ts, "Editor") && !strings.Contains(ts, "Label") {
		t.Errorf("view type = %s, want MessageView/Editor/Label", ts)
	}
	if hasOpaqueLabel(w) {
		t.Error("placeholder (.opaque-label) still in tree for message-card opaque nodes")
	}
}
