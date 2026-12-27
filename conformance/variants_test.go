package conformance

import "testing"

func TestCheckVariantStyleField_skipsCellTemplateShapedData(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"pages/template.go": "package pages\n\n" +
			"type CellTemplate struct {\n" +
			"\tWidget  string\n" +
			"\tVariant string\n" +
			"\tSet     map[string]string\n" +
			"\tProps   map[string]string\n" +
			"}\n",
		"pages/widget.go": "package pages\n\n" +
			"type Widget struct {\n" +
			"\tVariant string\n" +
			"}\n",
		"pages/otherset.go": "package pages\n\n" +
			"type Other struct {\n" +
			"\tVariant string\n" +
			"\tSet     map[string]int\n" +
			"}\n",
	})

	got := CheckVariantStyleField(cfg)

	if n := len(findingsIn(got, "template.go")); n != 0 {
		t.Errorf("CellTemplate-shaped data struct: want 0 findings, got %d: %+v", n, findingsIn(got, "template.go"))
	}
	for _, name := range []string{"widget.go", "otherset.go"} {
		if n := len(findingsIn(got, name)); n != 1 {
			t.Errorf("%s: want 1 finding, got %d: %+v", name, n, findingsIn(got, name))
		}
	}
}
