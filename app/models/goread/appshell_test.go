package goread

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/gowrite"
)

const appShellSrc = `package probe

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (page *Page) Build() {
	page.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	shell := inputs.NewAppShell("shell")
	shell.SetNav(inputs.ShellRail)
	brand := inputs.NewButton("brand", "B")
	shell.Brand().AddChild(brand)
	search := inputs.NewTextInput("search")
	shell.Header().AddChild(search)
	avatar := inputs.NewButton("avatar", "A")
	shell.Actions().AddChild(avatar)
	home := inputs.NewContainer("home")
	shell.AddPage("Home", "home", home)
	inbox := inputs.NewContainer("inbox")
	shell.AddPage("", "mail", inbox)
	shell.SetPageBadgeCount(1, 7)
	page.AddChild(shell)
}
`

func parseAppShell(t *testing.T, src string) *models.Document {
	t.Helper()
	doc, err := ParseSource("page.glimmer.go", []byte(src), catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	return doc
}

func emitAppShell(t *testing.T, doc *models.Document) string {
	t.Helper()
	out, err := gowrite.EmitFile(catalog.New(), doc, "probe", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	return string(out)
}

// appShellChild returns the shell's child with id.
func appShellChild(t *testing.T, doc *models.Document, id string) *models.NodeJSON {
	t.Helper()
	shell := findNode(doc, "shell")
	if shell == nil {
		t.Fatal("no shell node")
	}
	for i := range shell.Children {
		if shell.Children[i].ID == id {
			return &shell.Children[i]
		}
	}
	t.Fatalf("%s is not a child of the shell", id)
	return nil
}

func TestParseSource_AppShellAddPage(t *testing.T) {
	doc := parseAppShell(t, appShellSrc)
	home := appShellChild(t, doc, "home")
	if home.Props["pageTitle"] != "Home" || home.Props["pageIcon"] != "home" {
		t.Errorf("home props = %v, want pageTitle Home, pageIcon home", home.Props)
	}
	inbox := appShellChild(t, doc, "inbox")
	if inbox.Props["pageTitle"] != "" || inbox.Props["pageIcon"] != "mail" {
		t.Errorf("inbox props = %v, want an empty pageTitle, pageIcon mail", inbox.Props)
	}
}

func TestParseSource_AppShellAreas(t *testing.T) {
	doc := parseAppShell(t, appShellSrc)
	for id, area := range map[string]string{"brand": "brand", "search": "header", "avatar": "actions"} {
		if got := appShellChild(t, doc, id).Props["shellArea"]; got != area {
			t.Errorf("%s shellArea = %v, want %s", id, got, area)
		}
	}
}

func TestParseSource_AppShellNav(t *testing.T) {
	doc := parseAppShell(t, appShellSrc)
	if got := findNode(doc, "shell").Props["Nav"]; got != "ShellRail" {
		t.Errorf("Nav = %v, want ShellRail", got)
	}
}

// The count rides on page 1, though it is the shell's fifth child: area
// children do not count as pages.
func TestParseSource_AppShellPageBadge(t *testing.T) {
	doc := parseAppShell(t, appShellSrc)
	if got := appShellChild(t, doc, "inbox").Props["pageBadge"]; got != 7 {
		t.Errorf("inbox pageBadge = %v, want 7", got)
	}
	if got, has := appShellChild(t, doc, "home").Props["pageBadge"]; has {
		t.Errorf("home pageBadge = %v, want none", got)
	}
}

// A computed count cannot ride on the page node; it is carried as written.
func TestParseSource_AppShellComputedBadgeIsCarried(t *testing.T) {
	src := strings.Replace(appShellSrc, "shell.SetPageBadgeCount(1, 7)", "shell.SetPageBadgeCount(1, unread())", 1)
	out := emitAppShell(t, parseAppShell(t, src))
	if !strings.Contains(out, "shell.SetPageBadgeCount(1, unread())") {
		t.Errorf("computed badge call dropped:\n%s", out)
	}
}

func TestParseSource_AppShellRoundTripsByteIdentically(t *testing.T) {
	first := emitAppShell(t, parseAppShell(t, appShellSrc))
	_, want, _ := strings.Cut(appShellSrc, "func (page *Page) Build() {")
	_, got, ok := strings.Cut(first, "func (page *Page) Build() {")
	if !ok || got != want {
		t.Errorf("Build changed:\n%s", first)
	}
	if second := emitAppShell(t, parseAppShell(t, first)); second != first {
		t.Errorf("second save differs:\n%s", second)
	}
}
