package sourcetrip_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
)

// glimmerModuleDir is the directory of the glimmer module garnish builds
// against (its replace directive).
func glimmerModuleDir(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/ricochet2200/glimmer").Output()
	if err != nil {
		t.Fatalf("go list glimmer module: %v", err)
	}
	return strings.TrimSpace(string(out))
}

// nodeNamed finds the node whose id is name or ends in ".name" (the example
// spells its ids "<component id>.<name>").
func nodeNamed(doc *models.Document, name string) *models.NodeJSON {
	var found *models.NodeJSON
	var walk func(n *models.NodeJSON)
	walk = func(n *models.NodeJSON) {
		if n.ID == name || strings.HasSuffix(n.ID, "."+name) {
			found = n
		}
		for i := range n.Children {
			walk(&n.Children[i])
		}
	}
	walk(&doc.Root)
	return found
}

// checkOrderLinesRoundTrip loads the order-lines file at path, checks the model
// holds what the page authors (the four columns with their Editors, the
// customer's Required and ValidationMessage, the hidden discount-code), and
// checks save → load → save is byte-identical.
func checkOrderLinesRoundTrip(t *testing.T, path string) {
	t.Helper()
	reg := catalog.New()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := goread.ParseSource(filepath.Base(path), src, reg)
	if err != nil {
		t.Fatalf("load %s: %v", path, err)
	}

	lines := nodeNamed(doc, "lines")
	if lines == nil {
		t.Fatal("no lines table in the model")
	}
	cols, _ := lines.Props["Columns"].([]interface{})
	if len(cols) != 4 {
		t.Fatalf("lines has %d columns, want 4", len(cols))
	}
	editorKind := func(i int) string {
		m, _ := cols[i].(map[string]interface{})
		em, _ := m["Editor"].(map[string]interface{})
		k, _ := em["Kind"].(string)
		return k
	}
	for i, want := range []string{"Choice", "Number", "", ""} {
		if got := editorKind(i); got != want {
			t.Errorf("column %d editor kind = %q, want %q", i, got, want)
		}
	}
	if m, _ := cols[1].(map[string]interface{}); m != nil {
		em, _ := m["Editor"].(map[string]interface{})
		if em["HasMin"] != true || em["Min"] != float64(1) && em["Min"] != 1 {
			t.Errorf("Qty editor = %v, want Min 1 with HasMin", em)
		}
	}
	cust := nodeNamed(doc, "customer")
	if cust == nil || cust.Props["Required"] != true || cust.Props["ValidationMessage"] != "Customer is required" {
		t.Errorf("customer props = %v, want Required and its ValidationMessage", cust)
	}
	code := nodeNamed(doc, "discount-code")
	if code == nil || code.Props["Visible"] != false {
		t.Errorf("discount-code props = %v, want Visible false", code)
	}

	out1, err := gowrite.Build(filepath.Base(path), doc, reg, "orderlines")
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	doc2, err := goread.ParseSource(filepath.Base(path), out1, reg)
	if err != nil {
		t.Fatalf("reload the saved file: %v\n%s", err, out1)
	}
	out2, err := gowrite.Build(filepath.Base(path), doc2, reg, "orderlines")
	if err != nil {
		t.Fatalf("second save: %v", err)
	}
	if string(out1) != string(out2) {
		t.Errorf("save → load → save is not byte-identical:\n--- first ---\n%s\n--- second ---\n%s", out1, out2)
	}
}

// TestOrderLinesExampleRoundTrips: the glimmer module's own order-lines
// example loads in the designer with its Editors, Required, ValidationMessage
// and hidden discount-code, and saves idempotently.
func TestOrderLinesExampleRoundTrips(t *testing.T) {
	checkOrderLinesRoundTrip(t, filepath.Join(glimmerModuleDir(t), "tests", "orderlines", "order_lines.glimmer.go"))
}

// TestOrderLinesFixtureRoundTrips: the same page as garnish writes it (the
// lossless fixture, with its FieldConditions var and generated bindConditions)
// loads and saves idempotently.
func TestOrderLinesFixtureRoundTrips(t *testing.T) {
	checkOrderLinesRoundTrip(t, filepath.Join("..", "..", "cmd", "glimmer-roundtrip", "testdata", "lossless", "order_lines.glimmer.go"))
}
