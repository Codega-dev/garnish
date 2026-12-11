package pages

import (
	"context"
	"encoding/json"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/catalog"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/tickets"
	"example.com/garnish/app/views"
)

// viewGoReg is the widget registry Go view sources parse against: the
// glimmer builtins plus garnish project widgets plus the served-doc
// staging slots (Evidence, BeforeAfter, LiveWidget) — the same world the
// designer edits in. Parsing never executes the source (go/ast only), but
// it registers the source's root type, so the registry is written: reach
// it only through docFromViewSource.
var viewGoReg = func() *catalog.Registry {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	views.RegisterStagedHosts(reg)
	return reg
}()

// viewGoMu serialises parses on viewGoReg; catalog.Registry is
// single-goroutine by design.
var viewGoMu sync.Mutex

// docFromViewSource parses a Go view source against the shared view
// registry, holding viewGoMu for the whole parse.
func docFromViewSource(filename string, src []byte) (*views.Doc, []string) {
	viewGoMu.Lock()
	defer viewGoMu.Unlock()
	return views.DocFromGoSource(filename, src, viewGoReg)
}

// resolveKindDoc parses a KindDoc's Go source into its doc: parse errors
// log and leave Doc nil, so an unparseable source mounts the base view
// instead of a broken one.
func resolveKindDoc(kd tickets.KindDoc) tickets.KindDoc {
	if kd.Source == "" {
		return kd
	}
	doc, reasons := docFromViewSource(kd.Kind+".glimmer.go", []byte(kd.Source))
	if len(reasons) > 0 {
		log.Printf("views: %s Go source invalid, mounting base view: %s", kd.Kind, strings.Join(reasons, "; "))
		return kd
	}
	kd.Doc = doc
	if kd.View == "" {
		kd.View = recordViewOf(doc)
	}
	return kd
}

// recordViewOf reads the typed view a parsed doc fetches: its fetching
// record scope's table, or "" for push-only views.
func recordViewOf(doc *views.Doc) string {
	for _, rec := range doc.Records {
		if rec.Table != "" {
			return rec.Table
		}
	}
	return ""
}

// resolveDescribed parses a described view's Go source the same way.
// A kind without servable source is skipped.
func resolveDescribed(dp gql.DescribedView) (doc views.Doc, ok bool) {
	if dp.Source == "" {
		return views.Doc{}, false
	}
	parsed, reasons := docFromViewSource(dp.Kind+".glimmer.go", []byte(dp.Source))
	if len(reasons) > 0 {
		log.Printf("plugin served an invalid %q Go source: %s", dp.Kind, strings.Join(reasons, "; "))
		return views.Doc{}, false
	}
	return *parsed, true
}

// Plugin view source: folders first, RPC survey behind. Each configured
// folder is one plugin (its directory name) holding one <kind>.glimmer
// file per ticket kind it renders; where no folder is configured the
// producer asks the live plugin over "<name>.views.describe" instead —
// the path a browser/WASM build, which has no plugin directories, always
// takes. Folder docs win per plugin, so a local edit always overrides
// what the plugin serves; uncovered plugins fall back to the survey.
//
// Rows drive refresh on the card path: every card update checks staleness
// and kicks one background fetch when due, so a plugin that starts
// serving appears without any manual refresh and a dead server costs one
// refused dial per TTL, not one per row. The tickets host loads once per
// mount instead (see ticketViewsFromFiles), not per row.

func init() {
	if PluginViewDocs == nil {
		PluginViewDocs = mergedCardDocs
	}
}

// viewDirs maps plugin names to their view folders. App settings by
// default; tests substitute fixture directories.
var viewDirs = func() map[string]string { return appsettings.Load().ViewDirs }

// pluginDir finds one plugin's folder by name, or "" when no configured
// folder matches.
func pluginDir(name string) string {
	return viewDirs()[name]
}

// viewRejectState remembers the last logged rejection set so a stale
// folder logs once instead of once per card sync.
var viewRejectState = struct {
	sync.Mutex
	last string
}{}

// readViewPlugins loads every configured folder, logging rejections.
// Invalid files never register — the cards stay hidden and the tickets
// host keeps its compiled views instead of rendering wrong.
func readViewPlugins() []tickets.PluginViews {
	plugins, rejected := tickets.LoadDirs(viewDirs())
	logViewRejections(rejected)
	return plugins
}

// logViewRejections logs each rejection once per distinct set: card syncs
// call on the UI goroutine while ticket loads call from the background,
// so repeats of the same missing folder would otherwise spam every frame.
func logViewRejections(rejected map[string][]string) {
	keys := make([]string, 0, len(rejected))
	for key := range rejected {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var fp strings.Builder
	for _, key := range keys {
		for _, reason := range rejected[key] {
			fp.WriteString(key)
			fp.WriteString("\x00")
			fp.WriteString(reason)
			fp.WriteString("\n")
		}
	}
	fingerprint := fp.String()
	viewRejectState.Lock()
	same := fingerprint == viewRejectState.last
	if !same {
		viewRejectState.last = fingerprint
	}
	viewRejectState.Unlock()
	if same {
		return
	}
	for _, key := range keys {
		for _, reason := range rejected[key] {
			log.Printf("views: rejecting %s: %s", key, reason)
		}
	}
}

// cardDocsFromFiles supplies one doc per plugin name for the card views:
// the kind named after the plugin when it renders one, nothing otherwise.
// Served ticket kinds stay on the tickets page — the card shows a plugin's
// self-view, never a data view.
func cardDocsFromFiles() map[string]*views.Doc {
	out := map[string]*views.Doc{}
	for _, p := range readViewPlugins() {
		for _, k := range p.Kinds {
			if k.Kind != p.Plugin {
				continue
			}
			kd := resolveKindDoc(k)
			if kd.Doc != nil {
				out[p.Plugin] = kd.Doc
				break
			}
		}
	}
	return out
}

// mergedCardDocs overlays the survey on the folder cards: folders win per
// plugin, the survey covers the rest.
func mergedCardDocs() map[string]*views.Doc {
	out := surveyCardDocs()
	for name, doc := range cardDocsFromFiles() {
		out[name] = doc
	}
	return out
}

// ticketViewsFromFiles lists the views the tickets host should mount:
// folder docs first, then the describe survey for connected plugins with
// no configured folder. It is the default behind the TicketViewSource
// seam. Reads hit the disk on every call — a handful of small files, no
// cache to go stale — so saving a file upgrades the next listing with no
// refresh step; uncovered plugins cost one roster plus one describe each.
func ticketViewsFromFiles(ctx context.Context) ([]tickets.KindDoc, error) {
	var out []tickets.KindDoc
	covered := map[string]bool{}
	for _, p := range readViewPlugins() {
		covered[p.Plugin] = true
		for _, k := range p.Kinds {
			out = append(out, resolveKindDoc(k))
		}
	}
	surveyed, err := surveyTicketViews(ctx, covered)
	if err != nil {
		log.Printf("tickets: view survey failed: %v", err)
		return out, nil
	}
	return append(out, surveyed...), nil
}

// surveyTicketViews asks every connected plugin with no configured
// folder for the view sources it serves. Offline plugins and unparseable
// sources are skipped — the host keeps working on what it has. Docs are
// validated at registration, not here.
func surveyTicketViews(ctx context.Context, covered map[string]bool) ([]tickets.KindDoc, error) {
	names, err := liveUncoveredPlugins(ctx, covered)
	if err != nil {
		return nil, err
	}
	var out []tickets.KindDoc
	for _, name := range names {
		described, err := describeOnePlugin(ctx, name)
		if err != nil {
			continue
		}
		for _, dp := range described {
			doc, ok := resolveDescribed(dp)
			if !ok {
				continue
			}
			docCopy := doc
			kd := tickets.KindDoc{Kind: dp.Kind, View: dp.View, Doc: &docCopy}
			for _, state := range dp.States {
				var variant views.Doc
				if state.Source == "" {
					continue
				}
				if parsed, reasons := docFromViewSource(dp.Kind+".glimmer.go", []byte(state.Source)); len(reasons) == 0 {
					variant = *parsed
				} else {
					continue
				}
				kd.States = append(kd.States, views.StateDoc{State: state.State, Doc: variant})
			}
			out = append(out, kd)
		}
	}
	return out, nil
}

// liveUncoveredPlugins names the connected plugins with no configured
// folder, sorted. Liveness is effective, not the raw flag:
// heartbeat-fresh plugins count even when the server's socket flag lags
// behind them.
func liveUncoveredPlugins(ctx context.Context, covered map[string]bool) ([]string, error) {
	rows, err := listViewPlugins(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	seen := map[string]bool{}
	var names []string
	for _, row := range rows {
		if row.Name == "" || seen[row.Name] || covered[row.Name] {
			continue
		}
		seen[row.Name] = true
		row.Connected = pluginLive(row, now)
		if !row.Connected {
			continue
		}
		names = append(names, row.Name)
	}
	sort.Strings(names)
	return names, nil
}

// viewDocsTTL bounds survey traffic: at most one fetch per minute no
// matter how many rows deliver, and a dead server stays a background
// murmur rather than per-row dial storms.
const viewDocsTTL = 60 * time.Second

// viewEntry is one decoded served view: its kind plus the doc.
type viewEntry struct {
	Kind string
	Doc  *views.Doc
}

var viewDocsCache = struct {
	sync.Mutex
	at       time.Time
	inFlight bool
	docs     map[string][]viewEntry
}{docs: map[string][]viewEntry{}}

// listViewPlugins and describeOnePlugin are the survey's seams: list the
// registration rows, describe one plugin. Overridden in tests; the
// defaults hit the live server.
var listViewPlugins = func(ctx context.Context) ([]pluginConfigRow, error) {
	cfg := appsettings.Load()
	client := gql.New(cfg.ServerURL, cfg.DataToken())
	raw, err := client.Execute(ctx,
		`query{ plugins(limit:100){ name connected status statusMessage lastSeenAt } }`, nil)
	if err != nil {
		return nil, err
	}
	var resp struct {
		PluginRegistrations []pluginConfigRow `json:"plugins"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}
	return resp.PluginRegistrations, nil
}

var describeOnePlugin = func(ctx context.Context, name string) ([]gql.DescribedView, error) {
	cfg := appsettings.Load()
	client := gql.New(cfg.ServerURL, cfg.DataToken())
	return client.DescribeViews(ctx, name)
}

// surveyCardDocs supplies one doc per folderless plugin name for the card
// views: the kind named after the plugin when it serves one, nothing
// otherwise.
func surveyCardDocs() map[string]*views.Doc {
	kickViewDocsRefresh()
	out := map[string]*views.Doc{}
	for name, entries := range viewDocsSnapshot() {
		for _, e := range entries {
			if e.Kind == name && e.Doc != nil {
				out[name] = e.Doc
				break
			}
		}
	}
	return out
}

func viewDocsSnapshot() map[string][]viewEntry {
	viewDocsCache.Lock()
	defer viewDocsCache.Unlock()
	out := make(map[string][]viewEntry, len(viewDocsCache.docs))
	for name, entries := range viewDocsCache.docs {
		out[name] = append([]viewEntry(nil), entries...)
	}
	return out
}

// kickViewDocsRefresh starts one background survey when the cache is
// stale and none is in flight. Never blocks the caller — card updates
// and explorer listings both run on the UI goroutine.
func kickViewDocsRefresh() {
	viewDocsCache.Lock()
	stale := time.Since(viewDocsCache.at) >= viewDocsTTL
	launch := stale && !viewDocsCache.inFlight
	if launch {
		viewDocsCache.inFlight = true
	}
	viewDocsCache.Unlock()
	if launch {
		go refreshViewDocsCache()
	}
}

// refreshViewDocsCache fetches, decodes, validates, and swaps the cache.
// A failed survey keeps the previous cache (with a fresh timestamp, so a
// dead server backs off to one attempt per TTL). Invalid docs are skipped
// with a log line — the plugin author needs the reason, and the card must
// never mount what the renderer would degrade.
func refreshViewDocsCache() {
	docs, ok := fetchViewDocs()
	viewDocsCache.Lock()
	defer viewDocsCache.Unlock()
	viewDocsCache.inFlight = false
	viewDocsCache.at = time.Now()
	if ok {
		viewDocsCache.docs = docs
	}
}

func fetchViewDocs() (map[string][]viewEntry, bool) {
	covered := map[string]bool{}
	for name := range viewDirs() {
		covered[name] = true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	names, err := liveUncoveredPlugins(ctx, covered)
	if err != nil {
		return nil, false
	}
	out := make(map[string][]viewEntry, len(names))
	for _, name := range names {
		described, err := describeOnePlugin(ctx, name)
		if err != nil {
			continue
		}
		for _, d := range described {
			if d.Kind == "" {
				continue
			}
			doc, ok := resolveDescribed(d)
			if !ok {
				log.Printf("plugin %s served an unparseable %q source", name, d.Kind)
				continue
			}
			if reasons := views.ValidateDoc(&doc); len(reasons) > 0 {
				log.Printf("plugin %s served an invalid %q doc: %s", name, d.Kind, strings.Join(reasons, "; "))
				continue
			}
			docCopy := doc
			out[name] = append(out[name], viewEntry{Kind: d.Kind, Doc: &docCopy})
		}
	}
	return out, true
}
