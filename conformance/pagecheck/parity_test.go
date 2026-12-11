package pagecheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/cards"
	"example.com/garnish/conformance"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestCheckPreviewParity builds a compiled tree by hand and compares it
// against the equivalent parsed document: a hidden Label with the same text
// reports exactly the visibility difference (naming the Build() fix), a Chip
// whose preview has no text reports exactly the text difference, and nothing
// else reports — neither the identical pair, nor the _tooltip id, nor ids
// present in only one tree.
func TestCheckPreviewParity(t *testing.T) {
	compiled := inputs.NewContainer("root")
	hidden := inputs.NewLabel("a", "Alpha")
	hidden.Base().SetVisible(false)
	compiled.AddChild(hidden)
	compiled.AddChild(inputs.NewChip("chip", "Finance"))
	compiled.AddChild(inputs.NewLabel("same", "Same"))
	compiled.AddChild(inputs.NewLabel("note_tooltip", "X"))
	compiled.AddChild(inputs.NewLabel("ghost", "boo"))

	doc := &models.Document{Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
		{Type: "Label", ID: "a", Props: map[string]interface{}{"text": "Alpha"}},
		{Type: "Chip", ID: "chip", Props: map[string]interface{}{"text": ""}},
		{Type: "Label", ID: "same", Props: map[string]interface{}{"text": "Same"}},
		{Type: "Label", ID: "note_tooltip", Props: map[string]interface{}{"text": "Y"}},
		{Type: "Label", ID: "phantom", Props: map[string]interface{}{"text": "zzz"}},
	}}}

	got := CheckPreviewParity(compiled, doc, catalog.New(), "test")
	if n := countRule(got, conformance.RulePreviewParity); n != 2 {
		t.Fatalf("want exactly the visibility and text findings, got %d: %v", n, got)
	}
	for _, f := range got {
		if f.Severity != conformance.Advisory {
			t.Errorf("preview-parity must stay Advisory, got %v: %+v", f.Severity, f)
		}
		if f.File != "test" {
			t.Errorf("finding must carry the document name in File, got %q", f.File)
		}
	}
	byID := func(id string) *conformance.Finding {
		for i, f := range got {
			if strings.Contains(f.Message, "widget "+id+":") {
				return &got[i]
			}
		}
		return nil
	}
	vis := byID("a")
	if vis == nil {
		t.Fatalf("no finding for the hidden Label a: %v", got)
	}
	if !strings.Contains(vis.Message, "the constructor leaves it hidden but the file declares it shown") {
		t.Errorf("finding for a must name the file fix for a hidden widget, got %q", vis.Message)
	}
	if !strings.Contains(vis.Message, "declare it hidden in Build() with SetVisible(false)") {
		t.Errorf("finding for a must tell the reader to declare it hidden, got %q", vis.Message)
	}
	text := byID("chip")
	if text == nil {
		t.Fatalf("no finding for the text-less Chip: %v", got)
	}
	if !strings.Contains(text.Message, `"Finance"`) {
		t.Errorf("finding for chip must name the compiled text, got %q", text.Message)
	}
	if !strings.Contains(text.Message, "the constructor leaves the text") || !strings.Contains(text.Message, "declare in Build() the text the constructor leaves") {
		t.Errorf("finding for chip must name the file fix for text, got %q", text.Message)
	}
	for _, id := range []string{"same", "note_tooltip", "ghost", "phantom", "root"} {
		if f := byID(id); f != nil {
			t.Errorf("no finding expected for %s, got %q", id, f.Message)
		}
	}
}

// TestCheckPreviewParity_IdenticalPair proves the quiet half of the rule: a
// compiled tree materialized from the same text, visibility and type the
// preview builds reports nothing at all.
func TestCheckPreviewParity_IdenticalPair(t *testing.T) {
	compiled := inputs.NewContainer("root")
	compiled.AddChild(inputs.NewLabel("same", "Same"))
	compiled.AddChild(inputs.NewButton("go", "Go"))
	doc := &models.Document{Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
		{Type: "Label", ID: "same", Props: map[string]interface{}{"text": "Same"}},
		{Type: "Button", ID: "go", Props: map[string]interface{}{"text": "Go"}},
	}}}
	if got := CheckPreviewParity(compiled, doc, catalog.New(), "test"); len(got) != 0 {
		t.Errorf("identical pair must report nothing, got %v", got)
	}
}

// TestParitySkipsRootType proves the preview root is a shell by design: the
// concrete type of the document's root id is never compared, so a compiled
// Button root against a Label root declaring the same text reports nothing.
func TestParitySkipsRootType(t *testing.T) {
	compiled := inputs.NewButton("root", "Go")
	doc := &models.Document{Root: models.NodeJSON{Type: "Label", ID: "root", Props: map[string]interface{}{"text": "Go"}}}
	if got := CheckPreviewParity(compiled, doc, catalog.New(), "test"); len(got) != 0 {
		t.Errorf("root type difference must be skipped, got %v", got)
	}
}

// TestParitySkipsTextOfHiddenWidgets proves displayed text is compared only
// when the compiled widget is visible: a hidden Label whose text also
// differs reports exactly the visibility finding, never the text one.
func TestParitySkipsTextOfHiddenWidgets(t *testing.T) {
	compiled := inputs.NewContainer("root")
	hidden := inputs.NewLabel("a", "Alpha")
	hidden.Base().SetVisible(false)
	compiled.AddChild(hidden)
	doc := &models.Document{Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
		{Type: "Label", ID: "a", Props: map[string]interface{}{"text": "Beta"}},
	}}}
	got := CheckPreviewParity(compiled, doc, catalog.New(), "test")
	if len(got) != 1 {
		t.Fatalf("hidden widget with different text must report only the visibility finding, got %v", got)
	}
	if strings.Contains(got[0].Message, "leaves the text") {
		t.Errorf("hidden widget text must be skipped, got %q", got[0].Message)
	}
	if !strings.Contains(got[0].Message, "declare it hidden in Build()") {
		t.Errorf("visibility finding must name the file fix, got %q", got[0].Message)
	}
}

// TestParityReportsCodeHiddenWidget proves the fix message for a compiled
// tree with a hidden label against a document that declares it shown: one
// finding containing declare it hidden in Build().
func TestParityReportsCodeHiddenWidget(t *testing.T) {
	compiled := inputs.NewContainer("root")
	hidden := inputs.NewLabel("a", "Alpha")
	hidden.Base().SetVisible(false)
	compiled.AddChild(hidden)
	doc := &models.Document{Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
		{Type: "Label", ID: "a", Props: map[string]interface{}{"text": "Alpha"}},
	}}}
	got := CheckPreviewParity(compiled, doc, catalog.New(), "test")
	if len(got) != 1 {
		t.Fatalf("want exactly one visibility finding, got %v", got)
	}
	if !strings.Contains(got[0].Message, "declare it hidden in Build()") {
		t.Errorf("finding must tell the reader to declare it hidden in Build(), got %q", got[0].Message)
	}
}

// TestParityComparesNestedProjectCardVisibility pins the one registered card
// whose children are themselves runnable cards: DesignTicketPanel embeds
// PageDesignView and DesignBoardView, which the constructor hides until the
// host shows one and the file declares hidden with SetVisible(false), so the
// real file reports nothing. Their visibility is compared, not skipped: with
// one SetVisible line removed from a temp copy of the file, the preview
// shows that card and the comparison reports exactly one preview-parity
// finding naming its id.
func TestParityComparesNestedProjectCardVisibility(t *testing.T) {
	const file = "../../cards/design_ticket_panel.glimmer.go"
	findings, err := CheckGlimmerFileParity(file, cards.NewDesignTicketPanel())
	if err != nil {
		t.Fatalf("CheckGlimmerFileParity: %v", err)
	}
	if len(findings) != 0 {
		t.Errorf("the file and the constructor must agree on nested project-card visibility, got %v", findings)
	}

	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read %s: %v", file, err)
	}
	const line = "\tpage_design.SetVisible(false)\n"
	trimmed := strings.Replace(string(src), line, "", 1)
	if trimmed == string(src) {
		t.Fatalf("%s declares no %q line to remove", file, line)
	}
	path := filepath.Join(t.TempDir(), "design_ticket_panel.glimmer.go")
	if err := os.WriteFile(path, []byte(trimmed), 0o644); err != nil {
		t.Fatal(err)
	}
	findings, err = CheckGlimmerFileParity(path, cards.NewDesignTicketPanel())
	if err != nil {
		t.Fatalf("CheckGlimmerFileParity(trimmed copy): %v", err)
	}
	if len(findings) != 1 {
		t.Fatalf("the trimmed file must report exactly one finding for page-design, got %d: %v", len(findings), findings)
	}
	f := findings[0]
	if f.Rule != conformance.RulePreviewParity {
		t.Errorf("want a preview-parity finding, got rule %v: %+v", f.Rule, f)
	}
	if !strings.Contains(f.Message, "widget page-design:") {
		t.Errorf("finding must name page-design, got %q", f.Message)
	}
	if !strings.Contains(f.Message, "declare it hidden in Build()") {
		t.Errorf("finding must name the file fix, got %q", f.Message)
	}
}
