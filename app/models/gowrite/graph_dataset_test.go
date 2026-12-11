package gowrite

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
)

// graphDoc builds a page with a function-bound graph: a "flow" Graph whose
// first child is the node template, plus the dataset stamping it. No table
// query anywhere — this is the shape that must still import gqlsource (for
// LiveGraph) while leaving ops out.
func graphDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Graph", ID: "flow", Children: []models.NodeJSON{
		{Type: "Label", ID: "flow-card"},
	}})
	doc.Datasets = []models.Dataset{{
		Name:       "flow",
		Target:     "flow",
		SourceFunc: &models.FuncSource{Name: "FlowRows"},
		ItemBindings: []models.RecordFieldBinding{
			{Target: "flow-card", Column: "title", Field: "Text"},
		},
		Edge: &models.EdgeSource{FromField: "parent", ToField: "id"},
	}}
	return doc
}

// TestEmitFile_GraphDataset checks the nodes-plus-edges emission: the
// dataset var carries ItemBindings and the edge source, bindData stamps
// nodes through the template closure, connects self-edges, and arranges.
func TestEmitFile_GraphDataset(t *testing.T) {
	src, err := EmitFile(catalog.New(), graphDoc(), "pages", "Flow")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	for _, want := range []string{
		"var FlowFlowDataset = models.Dataset{",
		`Edge: &models.EdgeSource{FromField: "parent", ToField: "id"}`,
		"buildGraphNode := func(r data.Row) *graphs.GraphNode {",
		`gqlsource.LiveGraph(flow, flowSrc, nil, buildGraphNode, edgeFields, nil, "", "")`,
		`"example.com/garnish/app/server/gqlsource"`,
		`"github.com/ricochet2200/glimmer/graphs"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("emitted file missing %q", want)
		}
	}
	if t.Failed() {
		t.Logf("emitted file:\n%s", got)
	}
}

// TestEnsureImports_FuncGraphAddsGqlsourceNotOps pins the splice-path import
// rule for a function-backed graph: the body names LiveGraph but no ops
// symbol, so gqlsource arrives and ops stays out. (Fresh files import
// wholesale and let goimports trim; splices must be exact.)
func TestEnsureImports_FuncGraphAddsGqlsourceNotOps(t *testing.T) {
	src := "package pages\nfunc (p *Flow) bindData() {\n" +
		"\tgqlsource.LiveGraph(flow, flowSrc, nil, buildGraphNode, edgeFields, nil)\n" +
		"\tflow.OnUpdate = func() { gqlsource.PollGraph(flowSrc, nil) }\n}\n"
	out, err := ensureImports("bind.go", []byte(src), importsFor(catalog.New(), "pages", strings.TrimPrefix(src, "package pages\n")))
	if err != nil {
		t.Fatalf("ensureImports: %v", err)
	}
	got := string(out)
	if !strings.Contains(got, `"example.com/garnish/app/server/gqlsource"`) {
		t.Errorf("splice missing gqlsource import:\n%s", got)
	}
	if strings.Contains(got, `"example.com/garnish/app/ops"`) {
		t.Errorf("splice must not import ops for a function-backed graph:\n%s", got)
	}
}
