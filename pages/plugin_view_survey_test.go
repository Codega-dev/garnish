package pages

import (
	"context"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/views"
)

// stubViewRPC replaces the survey's live seams with canned answers,
// resetting the card cache, restoring everything on cleanup. calls counts
// describe invocations per plugin.
func stubViewRPC(t *testing.T, rows []pluginConfigRow, docs map[string][]gql.DescribedView) map[string]int {
	t.Helper()
	prevList, prevDescribe := listViewPlugins, describeOnePlugin
	calls := map[string]int{}
	listViewPlugins = func(context.Context) ([]pluginConfigRow, error) { return rows, nil }
	describeOnePlugin = func(_ context.Context, name string) ([]gql.DescribedView, error) {
		calls[name]++
		return docs[name], nil
	}
	viewDocsCache.Lock()
	prevAt, prevDocs, prevFlight := viewDocsCache.at, viewDocsCache.docs, viewDocsCache.inFlight
	viewDocsCache.at = time.Time{}
	viewDocsCache.docs = map[string][]viewEntry{}
	viewDocsCache.inFlight = false
	viewDocsCache.Unlock()
	t.Cleanup(func() {
		listViewPlugins, describeOnePlugin = prevList, prevDescribe
		viewDocsCache.Lock()
		viewDocsCache.at, viewDocsCache.docs, viewDocsCache.inFlight = prevAt, prevDocs, prevFlight
		viewDocsCache.Unlock()
	})
	return calls
}

func liveRow(name string) pluginConfigRow {
	return pluginConfigRow{Name: name, Connected: true}
}

func staleRow(name string) pluginConfigRow {
	return pluginConfigRow{Name: name, Connected: false, LastSeenAt: "2000-01-01T00:00:00Z"}
}

// rpcViewSource is a minimal valid served Go source whose label ID marks
// its origin, so folder-wins assertions can tell folder from survey.
func rpcViewSource(kind, labelID string) string {
	typeName := viewTypeName(kind)
	recv := strings.ToLower(typeName[:1])
	return `package views

//go:build ignore

import "github.com/ricochet2200/glimmer/inputs"

func (` + recv + ` *` + typeName + `) Build() {
	root := inputs.NewContainer("root")
	msg := inputs.NewLabel("` + labelID + `", "")
	root.AddChild(msg)
	` + recv + `.AddChild(root)
}

const StatusBindings = ` + "`" + `{
  "Records": [
    {"Target": "root", "Fields": [{"Target": "` + labelID + `", "Column": "statusMessage"}]}
  ]
}` + "`" + `
`
}

// The ticket survey covers connected plugins with no configured folder
// and skips the rest: covered plugins (never described), stale ones, and
// unparseable sources. Served views and state variants arrive on the KindDoc.
func TestSurveyTicketViews_CoversUnfolderedPlugins(t *testing.T) {
	viewFixture(t, "mci", "bugs", statusGo("bugs", "folder-msg"))
	calls := stubViewRPC(t,
		[]pluginConfigRow{liveRow("mci"), liveRow("wiki"), staleRow("dead")},
		map[string][]gql.DescribedView{
			"wiki": {{Kind: "drafts", View: "drafts", Source: rpcViewSource("drafts", "rpc-msg"),
				States: []gql.DescribedStateView{{State: "dirty", Source: rpcViewSource("drafts", "rpc-dirty")}}}},
		})

	got, err := surveyTicketViews(context.Background(), map[string]bool{"mci": true})
	if err != nil {
		t.Fatalf("surveyTicketViews: %v", err)
	}
	found := map[string]bool{}
	for _, kd := range got {
		found[kd.Kind] = true
		if kd.Kind == "drafts" {
			if kd.View != "drafts" {
				t.Errorf("drafts view = %q, want drafts", kd.View)
			}
			if len(kd.States) != 1 || kd.States[0].State != "dirty" {
				t.Errorf("drafts states = %+v, want the dirty variant", kd.States)
			}
		}
	}
	if !found["drafts"] {
		t.Errorf("kinds = %v, want drafts from the survey", got)
	}
	if len(calls) != 1 || calls["wiki"] != 1 {
		t.Errorf("describe calls = %v, want exactly one for wiki", calls)
	}
}

// Folder sources win per plugin: the merged cards keep the folder self-view
// where one exists and take the survey's where none does.
func TestMergedCardDocs_FolderWins(t *testing.T) {
	viewFixture(t, "plugA", "plugA", statusGo("plugA", "folder-msg"))
	stubViewRPC(t,
		[]pluginConfigRow{liveRow("plugA"), liveRow("plugB")},
		map[string][]gql.DescribedView{
			"plugA": {{Kind: "plugA", Source: rpcViewSource("plugA", "rpc-msg")}},
			"plugB": {{Kind: "plugB", Source: rpcViewSource("plugB", "rpc-msg")}},
		})
	refreshViewDocsCache()

	cards := mergedCardDocs()
	if len(cards) != 2 {
		t.Fatalf("cards = %v, want plugA plus plugB", cards)
	}
	// Served Go sources parse under a synthetic kind root; the mounted
	// label lives one level down.
	if got := firstLeafID(cards["plugA"]); got != "folder-msg" {
		t.Errorf("plugA label = %q, want the folder source", got)
	}
	if got := firstLeafID(cards["plugB"]); got != "rpc-msg" {
		t.Errorf("plugB label = %q, want the survey source", got)
	}
}

// firstLeafID returns the first leaf widget id under a served card doc.
func firstLeafID(doc *views.Doc) string {
	var walk func(n models.NodeJSON) (string, bool)
	walk = func(n models.NodeJSON) (string, bool) {
		if len(n.Children) == 0 {
			return n.ID, true
		}
		for i := range n.Children {
			if id, ok := walk(n.Children[i]); ok {
				return id, true
			}
		}
		return "", false
	}
	id, _ := walk(doc.Root)
	return id
}

// An invalid served source never reaches the cards: the survey logs it and
// keeps the plugin out.
func TestFetchViewDocs_SkipsInvalid(t *testing.T) {
	stubViewRPC(t,
		[]pluginConfigRow{liveRow("bad")},
		map[string][]gql.DescribedView{
			"bad": {{Kind: "status", Source: "package views\n"}},
		})
	docs, ok := fetchViewDocs()
	if !ok {
		t.Fatal("fetch failed, want ok with the bad source skipped")
	}
	if len(docs) != 0 {
		t.Errorf("docs = %v, want the invalid source skipped", docs)
	}
}
