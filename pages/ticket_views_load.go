package pages

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/tickets"
	"example.com/garnish/app/views"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/core"
)

// TicketViewSource lists the plugin-served views the tickets host should
// mount, replacing the source seam in tests. nil (the default in tests
// that override it) means no views — the host keeps its compiled views
// and base fallback.
var TicketViewSource func(ctx context.Context) ([]tickets.KindDoc, error) = ticketViewsFromFiles

// TicketPluginCall performs one proxied view command against its
// reverse-RPC handler, returning the human line the host shows. Overridden
// in tests; the default carries the user's own bearer and ticket context.
var TicketPluginCall func(ctx context.Context, handler string, args []any, ticketID string) (string, error) = callPluginCommand

// callPluginCommand POSTs a view command to /plugin/<handler> beside the
// GraphQL endpoint. The server vouches the caller's identity from the
// bearer — the plugin never trusts the body — and the reply's message
// field, when present, is what the user reads.
func callPluginCommand(ctx context.Context, handler string, args []any, ticketID string) (string, error) {
	cfg := appsettings.Load()
	client := gql.New(cfg.ServerURL, cfg.DataToken())
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	raw, err := client.PluginCall(ctx, handler, map[string]any{"args": args, "ticketId": ticketID})
	if err != nil {
		return "", err
	}
	var out struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	if strings.TrimSpace(out.Message) == "" {
		return "ok", nil
	}
	return out.Message, nil
}

// viewCommands resolves the application's action registry for a mounted
// view host by walking to the MainPage. Pages built standalone (tests,
// embeds) have no MainPage ancestor and get nil — the view scope then seals
// and binds on a private registry, the standalone shape.
func viewCommands(w core.Widget) *action.Registry {
	for v := w; v != nil; v = v.Parent() {
		if mp, ok := v.(*MainPage); ok && mp != nil && mp.commands != nil {
			return mp.commands
		}
	}
	return nil
}

// configureTicketScope binds one ticket descriptor view's sealed scope:
// the host's selectTicket plus the plugin proxy fallback reporting onto
// the showing descriptor's notice line, with the refresh-after-verdict
// behavior the proxy transport carries.
func (page *ticketDetail) configureTicketScope(s *views.Scope) {
	s.Bind("selectTicket", func(args []any) {
		if len(args) > 0 {
			if id, ok := args[0].(string); ok && id != "" {
				page.selectTicket(id)
			}
		}
	})
	s.Fallback(views.Proxy(views.DottedIDs, func(handler string, args []any) (string, error) {
		line, err := TicketPluginCall(context.Background(), handler, args, page.currentID)
		if err != nil {
			return line, err
		}
		// A recorded verdict may have moved the ticket's workflow state,
		// which reselects the showing descriptor's variant doc: refetch
		// the row whose arrival drives the switch.
		page.enqueue(func() {
			if gv, ok := page.currentView().(*cards.GlimmerView); ok && gv != nil {
				gv.Refresh()
			}
		})
		return line, nil
	}, func(line string) {
		page.enqueue(func() {
			if gv, ok := page.currentView().(*cards.GlimmerView); ok && gv != nil {
				gv.SetNotice(line)
			}
		})
	}))
}

// viewReloadInterval bounds fallback re-reads: often enough that a view
// file saved after mount delivers within a selection or two, rare enough
// that a missing folder costs one background attempt per interval. A
// variable so tests collapse it.
var viewReloadInterval = 30 * time.Second

// loadTicketViews reads the view folders in the background and applies
// them on the UI goroutine. A failed load is silent — compiled views
// already render.
func (page *ticketDetail) loadTicketViews() {
	// Read once, here: the goroutine must call the source that was checked.
	source := TicketViewSource
	if source == nil {
		return
	}
	page.pmu.Lock()
	page.lastViewLoad = time.Now()
	page.pmu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		docs, err := source(ctx)
		if err != nil {
			log.Printf("tickets: view load failed: %v", err)
			return
		}
		if len(docs) == 0 {
			log.Printf("tickets: panel load found no served views (no configured folder serves any)")
			return
		}
		page.enqueue(func() { page.applyTicketViews(docs) })
	}()
}

// maybeReload re-reads after a failed load: a fallback selection long
// after the last attempt re-reads in the background, so a panel file
// saved after page mount still upgrades the showing selection once its
// kind lands (see applyTicketViews).
func (page *ticketDetail) maybeReload() {
	page.pmu.Lock()
	due := time.Since(page.lastViewLoad) >= viewReloadInterval
	if due {
		page.lastViewLoad = time.Now()
	}
	page.pmu.Unlock()
	if due {
		page.loadTicketViews()
	}
}

// applyTicketViews registers served views and re-drives the current
// selection when a new file owns its kind — a row that rendered on base
// while the load was in flight upgrades to its plugin view.
func (page *ticketDetail) applyTicketViews(docs []tickets.KindDoc) {
	for kind, reasons := range tickets.RegisterDescriptors(docs) {
		log.Printf("tickets: rejecting %s view: %s", kind, views.DocIssue(reasons))
	}
	if page.currentID == "" {
		return
	}
	row := page.rowOf(page.currentID)
	if row == nil {
		return
	}
	kind := tickets.NormalizeKind(row)
	spec, _ := tickets.Lookup(kind)
	if spec.Doc != nil && page.viewKind != spec.Kind {
		page.selectTicket(page.currentID)
	}
}

// enqueue schedules fn on the UI goroutine at the next frame; drain runs
// them. The page's own OnUpdate is otherwise free, so this never clobbers
// the tree or detail pumps.
func (page *ticketDetail) enqueue(fn func()) {
	page.pmu.Lock()
	page.pending = append(page.pending, fn)
	page.pmu.Unlock()
}

func (page *ticketDetail) drain() {
	page.pmu.Lock()
	fns := page.pending
	page.pending = nil
	page.pmu.Unlock()
	for _, fn := range fns {
		fn()
	}
	// A State edit moves the ticket's row, and the transitions behind the
	// waiting line load in the background; this frame tick sees both.
	page.refreshDetailHeader()
	if page.ticketChat != nil {
		page.ticketChat.Update()
	}
}
