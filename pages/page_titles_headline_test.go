package pages

import (
	"strings"
	"testing"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// isolatePageEnv points the settings, config and corpus directories at
// temporary ones, so a page built here reads no stored server and reaches
// nothing on the network.
func isolatePageEnv(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	cfg := appsettings.Load()
	cfg.CorpusDir = t.TempDir()
	if err := appsettings.Save(cfg); err != nil {
		t.Fatal(err)
	}
}

// headlineLineHeight is the pixel line height the Headline role paints at
// under the active theme (27 at the default base of 18). The role token's own
// LineHeight is in FontSize text units, not pixels, so it is not the measure.
func headlineLineHeight() int {
	h, _ := theme.UITextMetrics(theme.UITextStyleHeadline)
	return h
}

// TestPageTitlesAreHeadline pins the page-title role: the topmost heading of
// every shipped page reads Headline and measures at least Headline's line
// height, while dialog titles, section headings, the Designs page's inner view
// headers and the generated-project template keep the roles they had.
func TestPageTitlesAreHeadline(t *testing.T) {
	theme.SetTheme(themes.Light())
	isolatePageEnv(t)

	lineH := headlineLineHeight()
	if base := theme.Active().Tokens.BaseFontSize; base == 18 && lineH < 27 {
		t.Fatalf("Headline line height = %d at base 18, want at least 27", lineH)
	}

	pages := []struct {
		name    string
		titleID string
		build   func(t *testing.T) core.Widget
	}{
		{"Access requests", "ar-title", func(t *testing.T) core.Widget { return unmountAtEnd(t, NewAccessRequests()) }},
		{"Sign in", "auth-title", func(t *testing.T) core.Widget { return unmountAtEnd(t, NewAuthPage(func() {})) }},
		{"Designs", "designs-title", func(t *testing.T) core.Widget { return unmountAtEnd(t, NewDesigns()) }},
		{"GPU queue", "gpu-title", func(t *testing.T) core.Widget { return unmountAtEnd(t, NewGpuQueue()) }},
		{"Training", "page-title", func(t *testing.T) core.Widget { return unmountAtEnd(t, NewTraining()) }},
		{"Variants", "vm-title", func(t *testing.T) core.Widget { return unmountAtEnd(t, NewVariantsMock()) }},
		{"Workflow", "workflow-title", func(t *testing.T) core.Widget { return unmountAtEnd(t, NewWorkflow()) }},
		{"Printing", "ph-title", func(t *testing.T) core.Widget { return unmountAtEnd(t, NewPrintingHelp()) }},
		{"Theme", "theme-page-title", func(t *testing.T) core.Widget { return unmountAtEnd(t, NewThemePage()) }},
		{"Settings", "settings-title", func(t *testing.T) core.Widget { return unmountAtEnd(t, NewSettings()) }},
	}
	for _, pg := range pages {
		t.Run(pg.name, func(t *testing.T) {
			root := pg.build(t)
			title, ok := core.FindByID(root, pg.titleID).(*inputs.Label)
			if !ok || title == nil {
				t.Fatalf("%s: no %s label", pg.name, pg.titleID)
			}
			if title.Typography != theme.UITextStyleHeadline {
				t.Errorf("%s title %s typography = %v, want UITextStyleHeadline", pg.name, pg.titleID, title.Typography)
			}
			sz := title.Measure(render.Constraints{MaxW: 1600, MaxH: 1200})
			if sz.H < lineH {
				t.Errorf("%s title %s measures %d tall, want at least the Headline line height %d", pg.name, pg.titleID, sz.H, lineH)
			}
		})
	}

	t.Run("not page titles", func(t *testing.T) {
		keep := []struct {
			name string
			root core.Widget
			id   string
			want theme.UITextStyleVariant
		}{
			{"New page dialog", unmountAtEnd(t, NewNewPageDialog()), "new-page-title", theme.UITextStyleTitle},
			{"New project dialog", unmountAtEnd(t, NewProjectDialog()), "project-dialog-title", theme.UITextStyleInherit},
			{"Design board view", unmountAtEnd(t, cards.NewDesignBoardView()), "db-title", theme.UITextStyleTitle},
			{"Page design view", unmountAtEnd(t, cards.NewPageDesignView()), "pd-title", theme.UITextStyleTitle},
			{"Theme section heading", unmountAtEnd(t, NewThemePage()), "theme-section-accent-hdr", theme.UITextStyleTitle},
		}
		for _, k := range keep {
			lbl, ok := core.FindByID(k.root, k.id).(*inputs.Label)
			if !ok || lbl == nil {
				t.Errorf("%s: no %s label", k.name, k.id)
				continue
			}
			if lbl.Typography != k.want {
				t.Errorf("%s %s typography = %v, want %v (unchanged)", k.name, k.id, lbl.Typography, k.want)
			}
		}
		for name, src := range map[string]string{
			"rail":     newProjectMainWidgetGlimmerRail,
			"top tabs": newProjectMainWidgetGlimmerTopTabs,
			"drawer":   newProjectMainWidgetGlimmerDrawer,
			"sidebar":  newProjectMainWidgetGlimmerSidebar,
			"search":   newProjectMainWidgetGlimmerSearch,
			"top bar":  newProjectMainWidgetGlimmerTopBar,
		} {
			if strings.Contains(src, "UITextStyleHeadline") {
				t.Errorf("generated-project %s shell template uses Headline; the project template is unchanged", name)
			}
		}
	})
}
