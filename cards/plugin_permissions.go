package cards

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"example.com/garnish/app/accessrequests"
	"example.com/garnish/app/appsettings"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// PluginPermissionsCard lists what one plugin declares it needs, each
// permission with its state, and takes the decisions: Approve or Deny on a
// row that waits, Approve on one that was denied, and Approve all for every
// waiting row at once. A click decides; there is no second step, because the
// row already says exactly what it gives.
//
// **invariant:** widgets change on the UI thread only: a load or a decision
// runs in a goroutine and posts its result (q, drained by OnUpdate).
// **invariant:** the rows keep their places while the card shows one plugin,
// so a decision never moves the next row under the pointer. Waiting rows are
// sorted first when the plugin loads.
type PluginPermissionsCard struct {
	*core.BaseWidget

	count   *inputs.Label
	tree    *inputs.Tree
	src     *inputs.SliceSource[accessrequests.Permission]
	note    *inputs.Label
	failure *inputs.Notice
	all     *inputs.Button

	q       uiQueue
	plugin  string
	rows    []accessrequests.Permission
	working map[accessrequests.Grant]string // rows with a decision on its way, and what they say

	decided core.Publisher[struct{}]
	closed  core.Publisher[struct{}]

	client func() (*accessrequests.Client, error) // tests override
}

// NewPluginPermissionsCard constructs the card, empty until SetPlugin.
func NewPluginPermissionsCard() *PluginPermissionsCard {
	card := &PluginPermissionsCard{BaseWidget: core.NewBaseWidget("plugin-permissions-card")}
	card.Build()
	card.OnUpdate = card.q.drain
	card.count, _ = core.FindByID(card, "pp-count").(*inputs.Label)
	card.tree, _ = core.FindByID(card, "pp-tree").(*inputs.Tree)
	card.note, _ = core.FindByID(card, "pp-note").(*inputs.Label)
	card.failure, _ = core.FindByID(card, "pp-error").(*inputs.Notice)
	card.all, _ = core.FindByID(card, "pp-approve-all").(*inputs.Button)
	card.src = &inputs.SliceSource[accessrequests.Permission]{
		Key: func(p accessrequests.Permission) inputs.RowKey { return inputs.RowKey(p.Action + " " + p.Resource) },
		Row: func(p accessrequests.Permission) inputs.Row {
			return inputs.Row{Key: inputs.RowKey(p.Action + " " + p.Resource), Label: p.Resource,
				Texts:  []string{p.Resource, p.Action, card.stateText(p)},
				Record: map[string]any{"permission": p}}
		},
	}
	if card.tree != nil {
		card.tree.CellFor = card.cellFor
		// One height for every row: a decided row loses its buttons, and must
		// not pull the rows below it up.
		card.tree.RowHeightFn = func(*inputs.TreeNode) int { return theme.Active().Tokens.Space(12) }
		card.tree.SetSource(card.src)
	}
	card.render()
	return card
}

// SetPlugin loads one plugin's permissions; "" clears the card.
func (card *PluginPermissionsCard) SetPlugin(name string) {
	card.plugin = strings.TrimSpace(name)
	card.rows = nil
	card.working = map[accessrequests.Grant]string{}
	card.fail("")
	card.render()
	if card.plugin == "" {
		return
	}
	client, err := card.liveClient()
	if err != nil {
		card.fail("Not connected: " + accessrequests.Reason(err))
		return
	}
	if card.count != nil {
		card.count.SetText("Loading…")
	}
	want := card.plugin
	go func() {
		rows, err := client.PluginPermissions(context.Background(), want)
		card.q.post(func() {
			if card.plugin != want {
				return
			}
			if err != nil {
				card.render()
				card.fail("The permissions did not load: " + accessrequests.Reason(err))
				return
			}
			sort.SliceStable(rows, func(i, j int) bool {
				return rows[i].State == accessrequests.Waiting && rows[j].State != accessrequests.Waiting
			})
			card.rows = rows
			card.render()
		})
	}()
}

// SubscribeDecided registers fn to run on the UI thread after the server
// took a decision, so the host reads its own lists again.
func (card *PluginPermissionsCard) SubscribeDecided(fn func()) func() {
	return card.decided.Subscribe(func(struct{}) { fn() })
}

// SubscribeClosed registers fn to run when Close is pressed: the dialog
// belongs to the host.
func (card *PluginPermissionsCard) SubscribeClosed(fn func()) func() {
	return card.closed.Subscribe(func(struct{}) { fn() })
}

func (card *PluginPermissionsCard) close() { card.closed.Publish(struct{}{}) }

// waiting lists the permissions nobody decided, leaving out the ones whose
// decision is on its way.
func (card *PluginPermissionsCard) waiting() []accessrequests.Grant {
	var out []accessrequests.Grant
	for _, p := range card.rows {
		if p.State == accessrequests.Waiting && card.working[p.Grant] == "" {
			out = append(out, p.Grant)
		}
	}
	return out
}

func (card *PluginPermissionsCard) approveAll() {
	if grants := card.waiting(); len(grants) > 0 {
		card.decide(true, grants)
	}
}

// decide sends one decision and shows it on its rows. Other rows stay
// usable meanwhile; a refusal puts the rows back as they were.
func (card *PluginPermissionsCard) decide(approve bool, grants []accessrequests.Grant) {
	client, err := card.liveClient()
	if err != nil {
		card.fail("Not connected: " + accessrequests.Reason(err))
		return
	}
	word, refused, state := "Denying…", "Not denied: ", accessrequests.Denied
	if approve {
		word, refused, state = "Approving…", "Not approved: ", accessrequests.Granted
	}
	for _, g := range grants {
		if card.working[g] != "" {
			return
		}
	}
	for _, g := range grants {
		card.working[g] = word
	}
	card.fail("")
	card.render()
	plugin := card.plugin
	go func() {
		err := client.DecidePermissions(context.Background(), plugin, approve, grants)
		card.q.post(func() {
			if err == nil {
				card.decided.Publish(struct{}{})
			}
			if card.plugin != plugin {
				return
			}
			for _, g := range grants {
				delete(card.working, g)
				for i := range card.rows {
					if err == nil && card.rows[i].Grant == g {
						card.rows[i].State = state
					}
				}
			}
			card.render()
			if err != nil {
				card.fail(refused + accessrequests.Reason(err))
			}
		})
	}()
}

func (card *PluginPermissionsCard) render() {
	card.src.Items = card.rows
	card.src.Reload()
	if card.count != nil {
		card.count.SetText(accessrequests.CountPermissions(card.rows))
	}
	if card.note != nil {
		denied := false
		for _, p := range card.rows {
			denied = denied || p.State == accessrequests.Denied
		}
		card.note.SetVisible(denied)
	}
	if card.all != nil {
		n := len(card.waiting())
		card.all.SetText(fmt.Sprintf("Approve all %d", n))
		card.all.SetVisible(n > 1)
	}
	if card.tree != nil {
		card.tree.SetVisible(len(card.rows) > 0)
	}
}

func (card *PluginPermissionsCard) stateText(p accessrequests.Permission) string {
	if word := card.working[p.Grant]; word != "" {
		return word
	}
	return string(p.State)
}

func (card *PluginPermissionsCard) liveClient() (*accessrequests.Client, error) {
	if card.client != nil {
		return card.client()
	}
	cfg := appsettings.Load()
	return accessrequests.New(cfg.ServerURL, cfg.DataToken())
}

// fail shows what went wrong above the buttons; "" hides it.
func (card *PluginPermissionsCard) fail(msg string) {
	if card.failure == nil {
		return
	}
	card.failure.SetBody(msg)
	card.failure.SetVisible(msg != "")
}
