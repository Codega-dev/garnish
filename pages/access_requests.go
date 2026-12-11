package pages

import (
	"context"
	"fmt"
	"strings"

	"example.com/garnish/app/accessrequests"
	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
)

// AccessRequests is the approvals page: one list for both origins (human
// and plugin), scoped by what the caller can see. Each row opens the
// approval card: who, which group, what is asked (the role, or the grants
// list), the request's comments, and the mode choice. It is reachable
// from the tickets page's kind filter and from the plugins page; the
// tickets detail also mounts the same card for kind accessrequests rows.
//
// **invariant:** the list never writes: refresh re-reads through the
// accessrequests client, and every approval/deny round trip runs off the
// UI thread.
type AccessRequests struct {
	*core.BaseWidget

	tree   *inputs.Tree
	origin *inputs.ComboBox
	count  *inputs.Label
	alert  *inputs.NotificationList
	card   *cards.AccessRequestCard
	rows   []accessrequests.Request
	src    *inputs.SliceSource[accessrequests.Request]
}

// bindList binds the approvals list to a slice source from construction
// so the live pages sweep sees the collection bound before any fetch.
func (page *AccessRequests) bindList() {
	page.src = &inputs.SliceSource[accessrequests.Request]{Key: func(r accessrequests.Request) inputs.RowKey { return inputs.RowKey(r.ID) }, Row: func(r accessrequests.Request) inputs.Row {
		return inputs.Row{Key: inputs.RowKey(r.ID), Label: r.Title, Texts: []string{r.Origin, r.State}, Record: map[string]any{"id": r.ID, "title": r.Title, "origin": r.Origin, "state": r.State}}
	}}
	if page.tree != nil {
		page.tree.SetSource(page.src)
	}
}

// AccessRequestsTreeDataset binds the approvals list to the served
// accessRequests view: one list, both origins, scoped by what the caller
// can see. The origin picker filters the delivered rows client-side.
var AccessRequestsTreeDataset = models.Dataset{
	Name:    "requests",
	Target:  "ar-tree",
	Op:      ops.TableQuery{Field: "accessRequests"},
	Columns: []models.ColumnBinding{{Field: "title"}, {Field: "origin"}, {Field: "state"}},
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
		page.fail("not connected: " + err.Error())
		return
	}
	go func() {
		rows, err := client.ListRequests(context.Background(), "")
		if err != nil {
			page.fail("load failed: " + err.Error())
			return
		}
		page.rows = rows
		page.renderList()
	}()
}

// renderList stamps the list rows for the picked origin: All, Human, or
// Plugin. The card keeps showing its request across a re-list.
func (page *AccessRequests) renderList() {
	if page.src == nil {
		return
	}
	want := "All"
	if page.origin != nil {
		if sel := page.origin.Selection(); len(sel) > 0 {
			if opts := page.origin.Options(); sel[0] >= 0 && sel[0] < len(opts) {
				want = opts[sel[0]]
			}
		}
	}
	var shown []accessrequests.Request
	for _, r := range page.rows {
		if want == "Human" && r.Origin != "human" {
			continue
		}
		if want == "Plugin" && r.Origin != "plugin" {
			continue
		}
		shown = append(shown, r)
	}
	page.src.Items = shown
	page.src.Reload()
	if page.count != nil {
		page.count.SetText(accessCountLine(len(shown), len(page.rows)))
	}
}

func accessCountLine(shown, total int) string {
	if shown == total {
		return fmt.Sprintf("%d request(s)", shown)
	}
	return fmt.Sprintf("%d of %d", shown, total)
}

// selectRequest opens the approval card for the picked row: who, which
// group, what is asked, the comments, and the mode choice. The extend
// targets resolve to that group's roles so the picker never offers a
// role the approval could not land on.
func (page *AccessRequests) selectRequest(ev inputs.RowActivated) {
	id := string(ev.Key)
	if ev.Node != nil && ev.Node.Record != nil {
		if v, _ := ev.Node.Record["id"].(string); v != "" {
			id = v
		}
	}
	if strings.TrimSpace(id) == "" || page.card == nil {
		return
	}
	client, err := page.liveClient()
	if err != nil {
		page.fail("not connected: " + err.Error())
		return
	}
	go func() {
		req, err := client.GetRequest(context.Background(), id)
		if err != nil {
			page.fail("load failed: " + err.Error())
			return
		}
		var targets []accessrequests.Role
		if req.Shape() == "grants" && strings.TrimSpace(req.GroupID) != "" {
			roles, err := client.ListRoles(context.Background(), req.GroupID)
			if err == nil {
				for _, r := range roles {
					if r.Exception() {
						continue
					}
					targets = append(targets, r)
				}
			}
		}
		page.card.SetRequest(*req, targets)
	}()
}

func (page *AccessRequests) fail(msg string) {
	if page.alert == nil {
		return
	}
	page.alert.SetBody(msg)
	page.alert.Show()
}

// OpenAccessRequests shows the approvals page in a dialog hosted by the
// caller — how the tickets page's kind filter and the plugins page reach
// the same list and the same approve/deny card.
func OpenAccessRequests(host core.Widget) {
	page := NewAccessRequests()
	dlg := dialogs.NewDialog("access-requests-dialog")
	dlg.Title = "Access requests"
	dlg.SetParent(host)
	dlg.SetContent(page)
	b := host.Bounds()
	dlg.Show(b.W, b.H)
}
