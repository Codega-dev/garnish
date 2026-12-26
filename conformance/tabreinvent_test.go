package conformance

import "testing"

func TestCheckTabReinvent_flagsButtonsDrivingStack(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"pages/tabs.go": "package pages\n\nimport inputs \"github.com/ricochet2200/glimmer/inputs\"\n\n" +
			"func build() {\n" +
			"\ta := inputs.NewButton(\"a\", \"Queue\")\n" +
			"\tb := inputs.NewButton(\"b\", \"Coverage\")\n" +
			"\tstack := inputs.NewStackedWidget(\"stack\")\n" +
			"\t_, _, _ = a, b, stack\n" +
			"}\n",
		"pages/real.go": "package pages\n\nimport inputs \"github.com/ricochet2200/glimmer/inputs\"\n\n" +
			"func build() {\n" +
			"\ttv := inputs.NewTabView(\"tv\")\n" +
			"\ttv.AddTab(\"A\", nil)\n" +
			"}\n",
		"pages/single.go": "package pages\n\nimport inputs \"github.com/ricochet2200/glimmer/inputs\"\n\n" +
			"func build() {\n" +
			"\ta := inputs.NewButton(\"a\", \"Only\")\n" +
			"\tstack := inputs.NewStackedWidget(\"stack\")\n" +
			"\t_, _ = a, stack\n" +
			"}\n",
		"pages/buttons.go": "package pages\n\nimport inputs \"github.com/ricochet2200/glimmer/inputs\"\n\n" +
			"func build() {\n" +
			"\ta := inputs.NewButton(\"a\", \"One\")\n" +
			"\tb := inputs.NewButton(\"b\", \"Two\")\n" +
			"\t_, _ = a, b\n" +
			"}\n",
	})

	got := CheckTabReinvent(cfg)

	if n := len(findingsIn(got, "tabs.go")); n != 1 {
		t.Errorf("hand-rolled tabs: want 1 finding, got %d: %+v", n, findingsIn(got, "tabs.go"))
	}
	if fs := findingsIn(got, "tabs.go"); len(fs) == 1 && fs[0].Severity != Blocking {
		t.Errorf("tab-reinvent must be Blocking, got %v", fs[0].Severity)
	}
	for _, name := range []string{"real.go", "single.go", "buttons.go"} {
		if n := len(findingsIn(got, name)); n != 0 {
			t.Errorf("%s: want 0 findings, got %d: %+v", name, n, findingsIn(got, name))
		}
	}
}

func TestCheckTabReinvent_skipsDrawerShellIconButtons(t *testing.T) {
	t.Parallel()
	const head = "package pages\n\nimport (\n" +
		"\tcatalog \"github.com/ricochet2200/glimmer/catalog\"\n" +
		"\tinputs \"github.com/ricochet2200/glimmer/inputs\"\n" +
		")\n\n" +
		"func build() {\n" +
		"\tmenu := inputs.NewButton(\"menu\", \"\")\n" +
		"\tcatalog.ApplyVariant(menu, \"Button\", \"Icon\")\n" +
		"\tproject := inputs.NewButton(\"project\", \"\")\n" +
		"\tcatalog.ApplyVariant(project, \"Button\", \"Icon\")\n" +
		"\tstack := inputs.NewStackedWidget(\"stack\")\n"
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"pages/drawershell.go": head +
			"\tdrawer := inputs.NewDrawer(\"drawer\")\n" +
			"\t_, _, _, _ = menu, project, stack, drawer\n" +
			"}\n",
		"pages/iconstrip.go": head +
			"\t_, _, _ = menu, project, stack\n" +
			"}\n",
	})

	got := CheckTabReinvent(cfg)

	if n := len(findingsIn(got, "drawershell.go")); n != 0 {
		t.Errorf("drawer shell: want 0 findings, got %d: %+v", n, findingsIn(got, "drawershell.go"))
	}
	if n := len(findingsIn(got, "iconstrip.go")); n != 1 {
		t.Errorf("icon strip without a drawer: want 1 finding, got %d: %+v", n, findingsIn(got, "iconstrip.go"))
	}
}
