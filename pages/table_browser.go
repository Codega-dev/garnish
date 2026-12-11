package pages

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/authstate"
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/server/schemaadmin"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// tableSchemaClient is the slice of schemaadmin.Client the browser reads; tests
// substitute a fake.
type tableSchemaClient interface {
	Fragments(ctx context.Context) ([]schemaadmin.FragmentInfo, error)
	Describe(ctx context.Context, dsl string) (schemaadmin.DescribeResponse, error)
}

// browserColumn is one column the Tables tab shows: its camelCase GraphQL key,
// the DSL field it came from, and whether an inline edit may write it.
type browserColumn struct {
	Key      string
	Field    schemaadmin.FieldDesc
	Writable bool
}

// TableBrowser is the Tables tab of the Data destination: a schema picker, a
// table picker, a refresh button, an alert strip and a Tree that binds the
// chosen table with no per-table design work. Layout and the picker wires are
// authored in table_browser.glimmer.go; this file supplies the schema loading,
// the dynamic data binding and (table_browser_edit.go) the write path.
//
// **invariant:** nothing is fetched until the page first appears (OnAppear);
// until then the pickers are empty and the tree has no source.
// **invariant:** the bound tree, src and cols always describe the same chosen
// table — chooseTable replaces all three together and cancels the old watch.
// **invariant:** a refused or failed write never leaves the cell showing the
// rejected value: the alert carries the reason and the source is reloaded.
type TableBrowser struct {
	*core.BaseWidget

	// newSchema builds the schema client from app settings; endpoint reports
	// the GraphQL URL and data token. Tests replace both.
	newSchema func() (tableSchemaClient, error)
	endpoint  func() (url, token string)
	// async runs blocking work off the UI thread; tests run it inline.
	async func(func())
	// rowKey overrides how a tree row maps to its server id; nil asks the tree.
	// Tests set it because rows only get keys once the tree has laid out.
	rowKey func(*inputs.TreeNode) string
	// watch starts the live-update subscription for a freshly bound source.
	watch bool

	alert     *inputs.NotificationList
	fragPick  *inputs.ComboBox
	tablePick *inputs.ComboBox
	tree      *inputs.Tree

	fragOpts  *data.Strings
	tableOpts *data.Strings

	appeared bool
	frags    []schemaadmin.FragmentInfo
	fragKeys map[string]int // picker label → index in frags
	tables   map[string]schemaadmin.TableDesc
	table    schemaadmin.TableDesc
	cols     []browserColumn
	src      *gqlsource.Source
	unbind   []func()
	stop     context.CancelFunc
}

// NewTableBrowser builds the Tables tab and wires its first-appear load.
func NewTableBrowser() *TableBrowser {
	tb := &TableBrowser{
		BaseWidget: core.NewBaseWidget("table-browser"),
		newSchema: func() (tableSchemaClient, error) {
			cfg := appsettings.Load()
			return schemaadmin.New(cfg.ServerURL, cfg.DataToken())
		},
		endpoint: func() (string, string) {
			cfg := appsettings.Load()
			return cfg.ServerURL, cfg.DataToken()
		},
		async: func(f func()) { go f() },
		watch: true,
	}
	tb.Hints.StretchH, tb.Hints.StretchV = 1, 1
	tb.Build()
	tb.Wire()
	return tb
}

// Wire looks up the authored widgets and defers the first load to the first
// time the page is shown. Build() already owns the picker and refresh wires, so
// Wire must not re-subscribe them.
func (tb *TableBrowser) Wire() {
	tb.alert, _ = core.FindByID(tb, "table-browser-alert").(*inputs.NotificationList)
	tb.fragPick, _ = core.FindByID(tb, "table-browser-fragment").(*inputs.ComboBox)
	tb.tablePick, _ = core.FindByID(tb, "table-browser-table").(*inputs.ComboBox)
	tb.fragOpts = data.NewStrings()
	tb.tableOpts = data.NewStrings()
	if tb.fragPick != nil {
		tb.fragPick.SetSource(tb.fragOpts)
	}
	if tb.tablePick != nil {
		tb.tablePick.SetSource(tb.tableOpts)
	}
	tb.tree, _ = core.FindByID(tb, "table-browser-tree").(*inputs.Tree)
	tb.OnAppear = func() {
		if tb.appeared {
			return
		}
		tb.appeared = true
		tb.async(tb.refresh)
	}
}

// say shows msg on the alert strip; an empty msg hides it.
func (tb *TableBrowser) say(msg string, tone inputs.NoticeSeverity) {
	if tb.alert == nil {
		return
	}
	if strings.TrimSpace(msg) == "" {
		tb.alert.Hide()
		return
	}
	tb.alert.SetSeverity(tone)
	tb.alert.SetBody(msg)
	tb.alert.Show()
}

func (tb *TableBrowser) sayError(msg string) { tb.say(msg, inputs.NoticeError) }

// fragmentRank orders fragments group first, then plugin, then core.
func fragmentRank(kind string) int {
	switch kind {
	case "group":
		return 0
	case "plugin":
		return 1
	}
	return 2
}

// browserFragmentLabel is the picker text for a fragment; the kind disambiguates a
// group fragment from a core one of the same name.
func browserFragmentLabel(f schemaadmin.FragmentInfo) string {
	return fmt.Sprintf("%s (%s)", f.Name, f.Kind)
}

// refresh reloads the fragment list from the server and re-selects the
// previously chosen fragment when it is still there. Every fragment is
// offered: a table the caller may not read shows the server's refusal when
// chosen, rather than a list the client has guessed at.
func (tb *TableBrowser) refresh() {
	_, token := tb.endpoint()
	if strings.TrimSpace(token) == "" {
		tb.say("Sign in to browse tables.", inputs.NoticeInfo)
		return
	}
	client, err := tb.newSchema()
	if err != nil {
		tb.sayError("Schema unavailable: " + err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	frags, err := client.Fragments(ctx)
	if err != nil {
		tb.sayError("Could not list schemas: " + err.Error())
		return
	}
	prev := ""
	if tb.fragPick != nil {
		prev = tb.fragPick.Value()
	}
	sort.SliceStable(frags, func(i, j int) bool { return fragmentRank(frags[i].Kind) < fragmentRank(frags[j].Kind) })
	tb.frags = frags
	tb.fragKeys = map[string]int{}
	labels := make([]string, len(frags))
	for i, f := range frags {
		labels[i] = browserFragmentLabel(f)
		tb.fragKeys[labels[i]] = i
	}
	tb.say("", inputs.NoticeInfo)
	if tb.fragPick == nil {
		return
	}
	tb.fragOpts.SetAll(labels)
	if _, ok := tb.fragKeys[prev]; ok {
		tb.fragPick.SetValue(prev)
		tb.chooseFragment(prev)
	}
}

// chooseFragment describes the fragment's DSL and offers its tables.
func (tb *TableBrowser) chooseFragment(label string) {
	i, ok := tb.fragKeys[label]
	if !ok {
		return
	}
	client, err := tb.newSchema()
	if err != nil {
		tb.sayError("Schema unavailable: " + err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	resp, err := client.Describe(ctx, tb.frags[i].DSL)
	if err != nil {
		tb.sayError("Could not read the schema: " + err.Error())
		return
	}
	tb.say("", inputs.NoticeInfo)
	tb.tables = map[string]schemaadmin.TableDesc{}
	names := make([]string, 0, len(resp.Tables))
	for _, td := range resp.Tables {
		tb.tables[td.Name] = td
		names = append(names, td.Name)
	}
	sort.Strings(names)
	if tb.tablePick != nil {
		tb.tableOpts.SetAll(names)
		tb.tablePick.SetValue("")
	}
}

// declaredColumns returns the camelCase key of each non-hidden field in the
// order the table declares them. bindableColumns sorts by name, which is wrong
// for a page that shows the table as its author laid it out.
func declaredColumns(fields []schemaadmin.FieldDesc) []browserColumn {
	var out []browserColumn
	for _, f := range fields {
		if f.Hidden {
			continue
		}
		out = append(out, browserColumn{Key: camelGQL(f.Name), Field: f, Writable: fieldWritable(f)})
	}
	return out
}

// chooseTable binds the tree to the named table, replacing any earlier binding.
func (tb *TableBrowser) chooseTable(name string) {
	td, ok := tb.tables[name]
	if !ok || tb.tree == nil {
		return
	}
	tb.unbindTree()
	tb.table = td
	tb.cols = declaredColumns(td.Fields)

	treeCols := make([]inputs.TreeColumn, len(tb.cols))
	bindings := make([]models.ColumnBinding, len(tb.cols))
	for i, c := range tb.cols {
		treeCols[i] = inputs.TreeColumn{Title: c.Field.Name, Resizable: true, Sortable: true}
		bindings[i] = models.ColumnBinding{Field: c.Key}
	}
	tb.tree.SetColumns(treeCols)
	ds := models.Dataset{
		Name:    "tableBrowser",
		Target:  "table-browser-tree",
		Op:      ops.TableQuery{Field: lowerFirst(td.Name)},
		Columns: bindings,
	}
	url, token := tb.endpoint()
	src := gqlsource.NewFromDataset(url, token, ds, gqlsource.FieldsFromColumns(tb.tree.Columns(), ds.Fields()))
	src.SetAPIKeyFn(func() string {
		_, t := tb.endpoint()
		return t
	})
	src.SetAuthFailFn(authstate.Fail)
	tb.src = src
	tb.tree.SetSource(src)
	tb.tree.SetVisible(true)
	binding := databinding.Bind(databinding.Config{Source: src})
	tb.unbind = append(tb.unbind, tb.tree.SubscribeReload(binding.Refresh), tb.tree.SubscribeUpdate(binding.Poll))
	tb.configureEditing()
	src.Activate()
	if tb.watch {
		ctx, cancel := context.WithCancel(context.Background())
		tb.stop = cancel
		go src.Watch(ctx)
	}
}

// unbindTree detaches the previous table's subscriptions and watch.
func (tb *TableBrowser) unbindTree() {
	for _, u := range tb.unbind {
		if u != nil {
			u()
		}
	}
	tb.unbind = nil
	if tb.stop != nil {
		tb.stop()
		tb.stop = nil
	}
	if tb.tree != nil {
		tb.setColumnEditors(false)
		tb.tree.Insertable, tb.tree.Deletable = false, false
		tb.tree.Mutator = nil
		tb.tree.SetVisible(false)
	}
}
