package pages

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"example.com/garnish/app/accessrequests"
	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
)

// AccessRequests is the approvals page: one table for both origins (human
// and plugin), scoped by what the caller can see. A person's open row carries
// its own actions: Approve, and a menu with Deny and Details. All three open
// the one approval card in a dialog, which shows what is asked before
// anything is granted. A plugin's row opens that plugin's permissions, the
// same card its page shows. The plugins page opens this page in a dialog; the
// tickets detail mounts the approval card for kind accessrequests rows.
//
// **invariant:** the table never writes: a decision is a card's, and the
// page reads the list again once one is taken.
// **invariant:** widgets change on the UI thread only: a fetch posts its
// result, and drain (the page's OnUpdate) applies it.
type AccessRequests struct {
	*core.BaseWidget

	tree     *inputs.Tree
	state    *inputs.ComboBox
	count    *inputs.Label
	alert    *inputs.Notice
	decision *dialogs.Dialog
	card     *cards.AccessRequestCard
	rows     []accessrequests.Request

	permissions *dialogs.Dialog // one plugin's permissions, in plugin
	plugin      *cards.PluginPermissionsCard
	src         *inputs.SliceSource[accessrequests.Request]

	mu      sync.Mutex
	pending []func()
}

func (page *AccessRequests) post(fn func()) {
	page.mu.Lock()
	page.pending = append(page.pending, fn)
	page.mu.Unlock()
}

func (page *AccessRequests) drain() {
	page.mu.Lock()
	fns := page.pending
	page.pending = nil
	page.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

// bindList binds the approvals list to a slice source from construction
// so the live pages sweep sees the collection bound before any fetch.
// Texts is indexed by column, the label's column included.
func (page *AccessRequests) bindList() {
	page.src = &inputs.SliceSource[accessrequests.Request]{Key: func(r accessrequests.Request) inputs.RowKey { return inputs.RowKey(r.ID) }, Row: func(r accessrequests.Request) inputs.Row {
		return inputs.Row{Key: inputs.RowKey(r.ID), Label: r.Subject(), Texts: []string{r.Subject(), r.Asks(), r.StateText()}, Record: map[string]any{"id": r.ID, "request": r}}
	}}
	if page.tree != nil {
		page.tree.CellFor = page.cellFor
		page.tree.SetSource(page.src)
	}
}

// AccessRequestsTreeDataset binds the approvals list to the served
// accessRequests view: one list, both origins, scoped by what the caller
// can see. The state picker filters the delivered rows client-side.
var AccessRequestsTreeDataset = models.Dataset{
	Name:    "requests",
	Target:  "ar-tree",
	Op:      ops.TableQuery{Field: "accessRequests"},
	Columns: []models.ColumnBinding{{Field: "title"}, {Field: "grants"}, {Field: "state"}},
}

// liveClient builds the accessrequests client from app settings.
func (page *AccessRequests) liveClient() (*accessrequests.Client, error) {
	cfg := appsettings.Load()
	return accessrequests.New(cfg.ServerURL, cfg.DataToken())
}

// refresh re-reads the visible requests; failures land on the alert and
// keep the last list (a failed refresh never blanks the queue).
func (page *AccessRequests) refresh() {
	client, err := page.liveClient()
	if err != nil {
		page.fail("Not connected: " + err.Error())
		return
	}
	go func() {
		rows, err := client.ListRequests(context.Background(), "")
		page.post(func() {
			if err != nil {
				page.fail("The requests did not load: " + accessrequests.Reason(err))
				return
			}
			page.fail("")
			page.rows = rows
			page.renderList()
		})
	}()
}

// renderList stamps the rows in the picked state; Open until another is
// picked.
func (page *AccessRequests) renderList() {
	if page.src == nil {
		return
	}
	want := "Open"
	if page.state != nil {
		if sel := page.state.Selection(); len(sel) > 0 {
			if opts := page.state.Options(); sel[0] >= 0 && sel[0] < len(opts) {
				want = opts[sel[0]]
			}
		}
	}
	var shown []accessrequests.Request
	for _, r := range page.rows {
		if want == "All" || r.StateText() == want {
			shown = append(shown, r)
		}
	}
	page.src.Items = shown
	page.src.Reload()
	if page.count != nil {
		page.count.SetText(accessCountLine(want, len(shown)))
	}
}

func accessCountLine(state string, n int) string {
	kind := strings.ToLower(state) + " "
	if state == "All" {
		kind = ""
	}
	switch n {
	case 0:
		return "No " + kind + "requests"
	case 1:
		return "1 " + kind + "request"
	}
	return fmt.Sprintf("%d %srequests", n, kind)
}

// ask opens the approval card on one row and one decision.
func (page *AccessRequests) ask(r accessrequests.Request, ask cards.AccessAsk) {
	if page.card == nil || page.decision == nil {
		return
	}
	page.decision.Title = askTitle(r, ask)
	page.card.Ask(r, ask)
	page.decision.Show(pickerBounds(page))
}

// openRow opens the request a row stands for.
func (page *AccessRequests) openRow(id string) {
	for _, r := range page.rows {
		if r.ID == id {
			page.openRequest(r)
			return
		}
	}
}

// openRequest shows a request without choosing a decision: a plugin's
// permissions, or the approval card. A plugin whose name the caller may not
// read is shown on the approval card, which needs only the request.
func (page *AccessRequests) openRequest(r accessrequests.Request) {
	if !r.Plugin() || r.PluginName == "" || page.permissions == nil || page.plugin == nil {
		page.ask(r, cards.AskReview)
		return
	}
	page.permissions.Title = permissionsTitle(r.PluginName)
	page.plugin.SetPlugin(r.PluginName)
	page.permissions.Show(pickerBounds(page))
}

func permissionsTitle(plugin string) string { return "Permissions for " + plugin }

func askTitle(r accessrequests.Request, ask cards.AccessAsk) string {
	switch ask {
	case cards.AskApprove:
		return "Approve access for " + r.Subject() + "?"
	case cards.AskDeny:
		return "Deny access for " + r.Subject() + "?"
	}
	return "Access request for " + r.Subject()
}

// onDecided closes the dialog after the server took the decision and reads
// the list again, so the row leaves the open ones.
func (page *AccessRequests) onDecided() {
	if page.decision != nil {
		page.decision.Close()
	}
	page.refresh()
}

// fail shows what went wrong above the table; "" hides it.
func (page *AccessRequests) fail(msg string) {
	if page.alert == nil {
		return
	}
	page.alert.SetBody(msg)
	page.alert.SetVisible(msg != "")
}
