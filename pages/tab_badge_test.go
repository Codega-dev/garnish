package pages

import (
	"reflect"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestTabHeaderSection_BadgeCountRow: a tab's page shows the Badge count
// row after Icon; typing 12 writes tabBadges [12] and the live badge, and
// blank deletes both.
func TestTabHeaderSection_BadgeCountRow(t *testing.T) {
	parent := &models.NodeJSON{
		Type:     "TabView",
		ID:       "tv",
		Props:    map[string]interface{}{"tabLabels": []interface{}{"Inbox"}},
		Children: []models.NodeJSON{{Type: "Container", ID: "tab0"}},
	}
	live := inputs.NewTabView("tv")
	live.AddTab("Inbox", core.NewBaseWidget("a"))

	content := &models.NodeJSON{Type: "Container", ID: "tab0"}
	sec := buildTabHeaderSection(content, parent, live, func() {})
	if sec == nil {
		t.Fatal("expected a tab-header section for the tab page")
	}
	ti, ok := core.FindByID(sec, "ed_tabhdr_badge-cell-static").(*inputs.TextInput)
	if !ok {
		t.Fatalf("section missing the Badge count editor (ed_tabhdr_badge-cell-static): %T", core.FindByID(sec, "ed_tabhdr_badge-cell-static"))
	}
	if ti.Text() != "" {
		t.Errorf("badge prefill = %q, want blank (0 means no badge)", ti.Text())
	}

	ti.SetText("12")
	if got, want := nodeops.GetTabBadges(parent), []int{12}; !reflect.DeepEqual(got, want) {
		t.Errorf("tabBadges = %v, want %v", got, want)
	}
	if got := live.TabBadgeCount(0); got != 12 {
		t.Errorf("live TabBadgeCount(0) = %d, want 12", got)
	}

	ti.SetText("")
	if _, has := parent.Props["tabBadges"]; has {
		t.Errorf("blank left tabBadges prop %v, want deleted", parent.Props["tabBadges"])
	}
	if got := live.TabBadgeCount(0); got != 0 {
		t.Errorf("after blank TabBadgeCount(0) = %d, want 0", got)
	}
}

// TestTabHeaderInspector_NoBadgeRowForSpacer: a spacer rail entry has no
// badge, so its inspector shows no Badge count row — and neither does an
// action.
func TestTabHeaderInspector_NoBadgeRowForSpacer(t *testing.T) {
	parent := &models.NodeJSON{
		Type: "TabView",
		ID:   "tv",
		Props: map[string]interface{}{
			"tabKinds": []interface{}{"spacer"},
		},
	}
	body := RenderTabHeaderInspectorBody(parent, 0, nil, func() {}, nil, nil)
	if core.FindByID(body, "ed_tabhdr_badge") != nil {
		t.Error("spacer entry must not show a Badge count row")
	}

	actionParent := &models.NodeJSON{
		Type: "TabView",
		ID:   "tv",
		Props: map[string]interface{}{
			"tabKinds":  []interface{}{"action"},
			"tabLabels": []interface{}{"Menu"},
		},
		Children: []models.NodeJSON{{Type: "Container", ID: "menu"}},
	}
	body = RenderTabHeaderInspectorBody(actionParent, 0, nil, func() {}, nil, nil)
	if core.FindByID(body, "ed_tabhdr_badge") != nil {
		t.Error("action entry must not show a Badge count row")
	}
}

// TestTabHeaderSection_BadgeCountBinds: inside a record scope the Badge
// count row is the number bind cell; picking the int column unread writes
// the TabBadgeCount binding for that rail slot.
func TestTabHeaderSection_BadgeCountBinds(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "card"})
	tv := models.NodeJSON{
		Type: "TabView",
		ID:   "tv",
		Props: map[string]interface{}{
			"tabLabels": []interface{}{"Inbox", "Spam"},
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "tab0"},
			{Type: "Container", ID: "tab1"},
		},
	}
	doc.AddChild("card", tv)
	setRecordSource(doc, "card", "tickets")
	parent := doc.FindByID("tv")
	if parent == nil {
		t.Fatal("TabView missing from doc")
	}
	colsFor := func(table string) []schemaColumn {
		return []schemaColumn{
			{Name: "unread", Base: "int"},
			{Name: "title", Base: "text"},
		}
	}
	live := inputs.NewTabView("tv")
	live.AddTab("Inbox", core.NewBaseWidget("a"))
	live.AddTab("Spam", core.NewBaseWidget("b"))

	// The second tab's page: rail index 1.
	content := doc.FindByID("tab1")
	sec := buildTabHeaderSectionCtx(doc, colsFor, content, parent, live, func() {})
	if sec == nil {
		t.Fatal("expected a tab-header section for the tab page")
	}
	if core.FindByID(sec, "ed_tabhdr_badge-cell-static") == nil {
		t.Fatal("scoped Badge count row missing its static number editor")
	}
	pick, ok := core.FindByID(sec, "ed_tabhdr_badge-cell-bind").(*inputs.ComboBox)
	if !ok {
		t.Fatalf("scoped Badge count row missing its column picker: %T", core.FindByID(sec, "ed_tabhdr_badge-cell-bind"))
	}
	sawUnread, sawTitle := false, false
	for _, o := range pick.Options() {
		sawUnread = sawUnread || o == "unread"
		sawTitle = sawTitle || o == "title"
	}
	if !sawUnread {
		t.Errorf("Badge count picker offers %v, want int column unread", pick.Options())
	}
	if sawTitle {
		t.Errorf("Badge count picker offers text column title: %v", pick.Options())
	}

	pick.Trigger().SetText("unread")
	pick.CommitPendingText()

	scope := recordForTarget(doc, "card")
	if scope == nil {
		t.Fatal("record scope missing")
	}
	var binding *models.RecordFieldBinding
	for i := range scope.Fields {
		f := &scope.Fields[i]
		if f.Target == "tv" && f.Field == "TabBadgeCount" {
			binding = f
		}
	}
	if binding == nil {
		t.Fatalf("picking unread wrote no TabBadgeCount binding: %+v", scope.Fields)
	}
	if binding.TabIndex != 1 || binding.Column != "unread" {
		t.Errorf("binding = %+v, want TabIndex 1 bound to unread", binding)
	}
}
