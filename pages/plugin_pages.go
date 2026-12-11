package pages

import (
	"sort"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/cards"
)

// pageSourceProp marks a page-host child as contributed: the PageRow ID
// it was reconciled from. Hand-built pages carry no marker and are never
// touched by reconcile — only marked nodes move.
const pageSourceProp = "pageSource"

// PageReconcileSummary counts what a reconcile changed. Changed reports
// whether the caller owes a Reset plus an undo snapshot.
type PageReconcileSummary struct {
	Added     int
	Refreshed int
	Dropped   int
	Invalid   int
}

// Changed reports whether the document mutated.
func (s PageReconcileSummary) Changed() bool {
	return s.Added+s.Refreshed+s.Dropped > 0
}

// PageRowFromDescribed maps one describe page entry onto a PageRow for
// pluginName. An empty entry ID derives from the plugin and title so
// every contribution still reconciles by a stable id.
func PageRowFromDescribed(plugin string, p gql.DescribedPage) models.PageRow {
	id := strings.TrimSpace(p.ID)
	if id == "" {
		id = "plugin:" + plugin + "/" + slugifyTitle(p.Title)
	}
	return models.PageRow{
		ID:     id,
		Title:  p.Title,
		Icon:   p.Icon,
		View:   p.View,
		Plugin: plugin,
	}
}

// slugifyTitle turns a nav title into an id fragment ("Hello World" →
// "hello-world"). Empty titles yield "page".
func slugifyTitle(title string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(title)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_':
			b.WriteRune('-')
		}
	}
	if b.Len() == 0 {
		return "page"
	}
	return b.String()
}

// ReconcileShellPages reconciles rows (plugin contributions and query
// rows) against doc's page host, mounting, refreshing, and dropping
// contributed destinations. Hand-built pages (no marker) are never
// touched; user renames and order always win.
//
//   - Present rows refresh title/icon only on change (idempotent: same
//     rows twice mutate nothing).
//   - Missing rows mount at end of destinations, sorted by title among
//     themselves; a registered stub constructor types the node,
//     otherwise a bare Container placeholder carries the marker until
//     the stub exists (retyped on a later pass when bare).
//   - Absent plugin rows ("plugin:" ids) stay put — disable keeps
//     position and user data; uninstall cleanup is an explicit gear
//     Remove. Absent host rows are data and drop with their nav/wires.
//   - mint stamps fresh nodes (nil disables mounting); reg resolves
//     stub constructors (nil skips stub typing).
//
// The caller owns undo/refresh (clone, Reset, RecordSnapshot,
// FireMutate) when Changed — see the inspector's variant switch.
func ReconcileShellPages(doc *models.Document, rows []models.PageRow, mint cards.ChildNodeFactory, reg *catalog.Registry) PageReconcileSummary {
	var out PageReconcileSummary
	if doc == nil {
		return out
	}
	host := findPageHost(&doc.Root)
	if host == nil {
		return out
	}
	var fresh []models.PageRow
	for _, r := range rows {
		if reasons := models.ValidatePageRow(r); len(reasons) > 0 {
			out.Invalid++
			continue
		}
		fresh = append(fresh, r)
	}
	// Index marked children by contribution id.
	byMarker := map[string]int{}
	for i := range host.Children {
		if m, _ := host.Children[i].Props[pageSourceProp].(string); m != "" {
			byMarker[m] = i
		}
	}
	isTab := host.Type == "TabView"
	sp := &cards.ShellPages{Host: host}
	if !isTab {
		sp.Nav = findNavContainerExcluding(&doc.Root, host)
		sp.Wires = &doc.Wires
	}
	coll, ok := cards.ShellCollectionFor(sp)
	if !ok {
		return out
	}
	if m, ok := coll.(cards.Mintable); ok && mint != nil {
		m.SetMint(mint)
	}
	seen := map[string]bool{}
	for _, r := range fresh {
		idx, ok := byMarker[r.ID]
		if !ok {
			continue
		}
		seen[r.ID] = true
		if refreshContributedNode(host, coll, idx, r, reg) {
			out.Refreshed++
		}
	}
	// Drop absent host rows (data semantics), descending so pending
	// indices never shift. Absent plugin rows stay (disable keeps).
	type drop struct{ row int }
	var drops []drop
	for marker, idx := range byMarker {
		if seen[marker] || strings.HasPrefix(marker, "plugin:") {
			continue
		}
		row, ok := contributedRow(host, idx, isTab)
		if !ok {
			continue
		}
		drops = append(drops, drop{row: row})
	}
	sort.Slice(drops, func(i, j int) bool { return drops[i].row > drops[j].row })
	for _, d := range drops {
		coll.Remove(d.row)
		out.Dropped++
	}
	// Mount the missing, sorted by title among themselves at end of
	// destinations.
	var missing []models.PageRow
	for _, r := range fresh {
		if !seen[r.ID] {
			if _, dup := byMarker[r.ID]; !dup {
				missing = append(missing, r)
			}
		}
	}
	sort.Slice(missing, func(i, j int) bool {
		ti, tj := missing[i].Title, missing[j].Title
		if strings.ToLower(ti) != strings.ToLower(tj) {
			return strings.ToLower(ti) < strings.ToLower(tj)
		}
		return missing[i].ID < missing[j].ID
	})
	for _, r := range missing {
		if mountContributedNode(doc, host, coll, r, reg) {
			out.Added++
		}
	}
	return out
}

// contributedRow maps a host child index onto the collection row the
// gear/remove path addresses. Tab rows are destination-rail positions
// (action menu hosts are chrome and never match); stack rows are child
// indices. False when the child owns no row (action chrome or stale).
func contributedRow(host *models.NodeJSON, child int, isTab bool) (int, bool) {
	if !isTab {
		return child, true
	}
	for i, r := range nodeops.TabPageRails(host) {
		if nodeops.TabChildPosAt(host, r) == child {
			return i, true
		}
	}
	return 0, false
}

// refreshContributedNode writes a row's title/icon onto its node when
// they differ, and retypes a bare placeholder to a newly registered
// stub. True when anything mutated.
func refreshContributedNode(host *models.NodeJSON, coll cards.OptionCollection, child int, r models.PageRow, reg *catalog.Registry) bool {
	mutated := false
	if host.Type == "TabView" {
		rails := nodeops.TabPageRails(host)
		rail := -1
		for _, rl := range rails {
			if nodeops.TabChildPosAt(host, rl) == child {
				rail = rl
				break
			}
		}
		if rail < 0 {
			return false
		}
		labels := nodeops.GetTabLabels(host)
		for len(labels) <= rail {
			labels = append(labels, "")
		}
		if labels[rail] != r.Title {
			labels[rail] = r.Title
			ensureShellProps(host)["tabLabels"] = labels
			mutated = true
		}
		if r.Icon != "" || len(tabIconList(host)) > rail {
			icons := tabIconList(host)
			for len(icons) <= rail {
				icons = append(icons, "")
			}
			if icons[rail] != r.Icon {
				icons[rail] = r.Icon
				ensureShellProps(host)["tabIcons"] = icons
				mutated = true
			}
		}
	} else {
		row, ok := contributedRow(host, child, false)
		if !ok {
			return mutated
		}
		if coll.Label(row) != r.Title {
			coll.SetLabel(row, r.Title)
			mutated = true
		}
	}
	if ensureContributedContent(host, child, r, reg) {
		mutated = true
	}
	return mutated
}

// mountContributedNode appends one row as a new destination: title (or
// ID fallback), icon when set, marker always, stub type when a stub
// constructor is registered (else a bare placeholder). False when the
// collection cannot mint.
func mountContributedNode(doc *models.Document, host *models.NodeJSON, coll cards.OptionCollection, r models.PageRow, reg *catalog.Registry) bool {
	title := r.Title
	if title == "" {
		title = r.ID
	}
	idx := coll.Add(title)
	if idx < 0 || idx >= len(host.Children) {
		return false
	}
	node := &host.Children[idx]
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	node.Props[pageSourceProp] = r.ID
	if stub, ok := contributedStub(reg, r); ok {
		node.Type = stub
		node.Children = nil
	}
	if r.Icon != "" {
		if host.Type == "TabView" {
			rails := nodeops.TabPageRails(host)
			for _, rl := range rails {
				if nodeops.TabChildPosAt(host, rl) == idx {
					icons := tabIconList(host)
					for len(icons) <= rl {
						icons = append(icons, "")
					}
					icons[rl] = r.Icon
					ensureShellProps(host)["tabIcons"] = icons
					break
				}
			}
		} else if nav := contributedNav(doc, host); nav != nil && idx < len(nav.Children) {
			if nav.Children[idx].Props == nil {
				nav.Children[idx].Props = map[string]interface{}{}
			}
			nav.Children[idx].Props["IconName"] = r.Icon
		}
	}
	return true
}

// ensureContributedContent retypes a bare placeholder to a newly
// registered stub constructor. Nodes with children stay put (user
// content wins). True when retyped.
func ensureContributedContent(host *models.NodeJSON, child int, r models.PageRow, reg *catalog.Registry) bool {
	node := &host.Children[child]
	if node.Type != "Container" || len(node.Children) > 0 {
		return false
	}
	stub, ok := contributedStub(reg, r)
	if !ok || stub == node.Type {
		return false
	}
	node.Type = stub
	return true
}

// contributedStub resolves a plugin row's stub constructor when the
// project registers one (the scaffold's Plugin<X>Page). Host rows and
// unregistered plugins report false (bare placeholder).
func contributedStub(reg *catalog.Registry, r models.PageRow) (string, bool) {
	if reg == nil || r.Plugin == "" {
		return "", false
	}
	stub := pluginType(r.Plugin)
	if reg.Get(stub) == nil {
		return "", false
	}
	return stub, true
}

// contributedNav finds the stack shell's nav container for icon writes.
func contributedNav(doc *models.Document, host *models.NodeJSON) *models.NodeJSON {
	return findNavContainerExcluding(&doc.Root, host)
}

// tabIconList reads a host's tabIcons with the parser's shape tolerance.
func tabIconList(host *models.NodeJSON) []string {
	switch v := host.Props["tabIcons"].(type) {
	case []string:
		return append([]string(nil), v...)
	case []interface{}:
		out := make([]string, 0, len(v))
		for _, e := range v {
			if s, ok := e.(string); ok {
				out = append(out, s)
			} else {
				out = append(out, "")
			}
		}
		return out
	default:
		return nil
	}
}

// ensureShellProps returns the host's Props map, creating it on demand.
func ensureShellProps(node *models.NodeJSON) map[string]interface{} {
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	return node.Props
}
