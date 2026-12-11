package pages

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/projectwidgets"
	"github.com/ricochet2200/glimmer/core"
)

// TestConfigureData_DerivedCategorySaveKeepsComment proves the end-to-end
// save path on the real page file: checking in_progress on Tree1's derived
// row and saving through gowrite, the saved file keeps the authored dataset
// comment and the hand-owned divergence note in place, carries the union-scope
// construction and the transitions wiring the wizard's keep-on-regen marks
// protect, drops the superseded hand binding, and still compiles — the pages
// package is built with the saved file in place through go test -overlay.
func TestConfigureData_DerivedCategorySaveKeepsComment(t *testing.T) {
	before, err := os.ReadFile("tickets.glimmer.go")
	if err != nil {
		t.Fatalf("read tickets.glimmer.go: %v", err)
	}
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.Parse("tickets.glimmer.go", reg)
	if err != nil {
		t.Fatalf("goread tickets.glimmer.go: %v", err)
	}
	committed := 0
	cx := testBindingContext(doc, "Tree1", bindRows, &committed)
	cx.columnsFor = func(string) []string { return []string{"stateId", "title", "kind"} }
	ct := NewConfigureData()
	ct.Configure("Tree1", cx)
	row, ok := core.FindByID(ct.clausesHost, "fl-dc-stateId").(*configureDataDerivedRow)
	if !ok {
		t.Fatal("fl-dc-stateId editable derived row missing from the clauses host")
	}
	if got, want := row.checked(), []string{"open"}; !reflect.DeepEqual(got, want) {
		t.Errorf("checked() = %v, want %v", got, want)
	}
	row.toggle(1)
	ds := datasetForTarget(doc, "Tree1")
	if ds == nil {
		t.Fatal("no dataset targets Tree1")
	}
	wantDerived := []models.StatePredicate{{Field: "category", Value: "open"}, {Field: "category", Value: "in_progress"}}
	if got := ds.Filter["stateId"].Derived; !reflect.DeepEqual(got, wantDerived) {
		t.Errorf("persisted Derived = %v, want %v", got, wantDerived)
	}

	tmp := filepath.Join(t.TempDir(), "pages", "tickets.glimmer.go")
	if err := os.MkdirAll(filepath.Dir(tmp), 0o755); err != nil {
		t.Fatalf("mkdir for the seed copy: %v", err)
	}
	if err := os.WriteFile(tmp, before, 0o644); err != nil {
		t.Fatalf("write the seed copy: %v", err)
	}
	if err := gowrite.Save(tmp, doc, reg); err != nil {
		t.Fatalf("gowrite.Save: %v", err)
	}
	out, err := os.ReadFile(tmp)
	if err != nil {
		t.Fatalf("read the saved copy: %v", err)
	}
	o := string(out)

	// The authored dataset comment block rides along verbatim, from the
	// generated header through the var's own name.
	dataStart := strings.Index(string(before), "// Data bindings")
	varStart := strings.Index(string(before), "var TicketsTree1Dataset")
	if dataStart < 0 || varStart < 0 {
		t.Fatalf("tickets.glimmer.go lost its data-section anchors: header=%d var=%d", dataStart, varStart)
	}
	block := string(before)[dataStart : varStart+len("var TicketsTree1Dataset")]
	if !strings.Contains(o, block) {
		t.Error("the '// Data bindings … var TicketsTree1Dataset' block did not survive the save verbatim")
	}

	// The hand-owned divergence note survives exactly once, between the
	// dataset var and the generated bindData.
	const noteEndText = "email fallback the Assignee/Owner pickers list raw ids."
	noteStart := strings.Index(string(before), "// Hand-owned divergence from what the wizard would emit — keep it on")
	noteEnd := strings.Index(string(before), noteEndText)
	if noteStart < 0 || noteEnd < 0 {
		t.Fatalf("tickets.glimmer.go lost its divergence note: start=%d end=%d", noteStart, noteEnd)
	}
	note := string(before)[noteStart : noteEnd+len(noteEndText)]
	if n := strings.Count(o, note); n != 1 {
		t.Errorf("the divergence note appears %d times in the saved file, want exactly once", n)
	}
	vi, ni, bi := strings.Index(o, "var TicketsTree1Dataset"), strings.Index(o, note), strings.Index(o, "func (page *Tickets) bindData()")
	if vi < 0 || bi < 0 || ni <= vi || ni >= bi {
		t.Errorf("note index %d, var index %d, bindData index %d: want var < note < bindData", ni, vi, bi)
	}

	for _, want := range []string{
		`Value: "in_progress"`,
		`Tree1StateIDs := gqlsource.NewWorkflowStateIDsForKinds(cfg.ServerURL, cfg.DataToken(), nil, nil)`,
		`Tree1StateIDs.Matching("category", "open")`,
		`Tree1StateIDs.Matching("category", "in_progress")`,
		"Tree1StateIDs := gqlsource.NewWorkflowStateIDsForKinds(cfg.ServerURL, cfg.DataToken(), nil, nil)\n\tpage.stateIDs = Tree1StateIDs\n",
		"tree1Transitions := gqlsource.NewTransitionOptions(cfg.ServerURL, cfg.DataToken(), nil)\n\t// Shared with the detail column (tickets_detail.go), which reads the same\n\t// cache for the waiting line. Hand-owned divergence from what the wizard\n\t// would emit — keep it on regen.\n\tpage.ticketTransitions = tree1Transitions\n",
		"// Union scope (no kinds): the queue spans every ticket kind plus",
	} {
		if !strings.Contains(o, want) {
			t.Errorf("the saved file is missing %q", want)
		}
	}
	if strings.Contains(o, "stateInclusionRead(Tree1StateIDs)") {
		t.Error("the superseded hand binding survived: stateInclusionRead(Tree1StateIDs) is still wired")
	}

	// Compile the package with the saved file in place: the overlay makes the
	// compiler see the saved copy while the checkout keeps the original.
	goBin, lookErr := exec.LookPath("go")
	if lookErr != nil {
		t.Skip("no go toolchain on PATH; skipping the overlay compile")
	}
	abs, absErr := filepath.Abs("tickets.glimmer.go")
	if absErr != nil {
		t.Fatalf("absolute path of tickets.glimmer.go: %v", absErr)
	}
	overlayPath := filepath.Join(t.TempDir(), "overlay.json")
	overlay, marshalErr := json.Marshal(map[string]any{"Replace": map[string]string{abs: tmp}})
	if marshalErr != nil {
		t.Fatalf("marshal the overlay: %v", marshalErr)
	}
	if writeErr := os.WriteFile(overlayPath, overlay, 0o644); writeErr != nil {
		t.Fatalf("write the overlay: %v", writeErr)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, goBin, "test", "-overlay", overlayPath, "-count=1", "-run", "^TestTicketsDetail_", ".")
	cmd.Dir = "."
	if child, runErr := cmd.CombinedOutput(); runErr != nil {
		t.Fatalf("go test -overlay over the saved file: %v\n%s", runErr, child)
	}

	after, readErr := os.ReadFile("tickets.glimmer.go")
	if readErr != nil {
		t.Fatalf("re-read tickets.glimmer.go: %v", readErr)
	}
	if !bytes.Equal(after, before) {
		t.Error("tickets.glimmer.go changed on disk: the save must only write the temp copy")
	}
}

// TestConfigureData_DerivedCategoryUncheckAllOnTree1 proves the uncheck-all
// path on the real page: clearing Tree1's derived row drops the stateId
// clause from the dataset's filter, the row's removal note explains it, and
// the page file itself is never touched — the test does not save.
func TestConfigureData_DerivedCategoryUncheckAllOnTree1(t *testing.T) {
	before, err := os.ReadFile("tickets.glimmer.go")
	if err != nil {
		t.Fatalf("read tickets.glimmer.go: %v", err)
	}
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.Parse("tickets.glimmer.go", reg)
	if err != nil {
		t.Fatalf("goread tickets.glimmer.go: %v", err)
	}
	committed := 0
	cx := testBindingContext(doc, "Tree1", bindRows, &committed)
	cx.columnsFor = func(string) []string { return []string{"stateId", "title", "kind"} }
	ct := NewConfigureData()
	ct.Configure("Tree1", cx)
	row, ok := core.FindByID(ct.clausesHost, "fl-dc-stateId").(*configureDataDerivedRow)
	if !ok {
		t.Fatal("fl-dc-stateId editable derived row missing from the clauses host")
	}
	if got, want := row.checked(), []string{"open"}; !reflect.DeepEqual(got, want) {
		t.Errorf("checked() = %v, want %v", got, want)
	}
	row.toggle(0)
	ds := datasetForTarget(doc, "Tree1")
	if ds == nil {
		t.Fatal("no dataset targets Tree1")
	}
	if _, present := ds.Filter["stateId"]; present {
		t.Errorf("Filter still carries a stateId clause after unchecking every category: %v", ds.Filter["stateId"])
	}
	if !row.note.IsVisible() {
		t.Error("the derived row's removal note is not visible after unchecking every category")
	}
	if got := row.note.Text; got != derivedRemovedNote {
		t.Errorf("note text = %q, want %q", got, derivedRemovedNote)
	}
	after, readErr := os.ReadFile("tickets.glimmer.go")
	if readErr != nil {
		t.Fatalf("re-read tickets.glimmer.go: %v", readErr)
	}
	if !bytes.Equal(after, before) {
		t.Error("tickets.glimmer.go changed on disk: the uncheck-all test must not save")
	}
}
