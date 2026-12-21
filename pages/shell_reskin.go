package pages

import (
	"fmt"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
)

// shell_reskin.go converts a project whose root is legacy chrome (a
// TabView rail or top-tabs host, a Drawer sidebar/hamburger, or an old
// stack-and-buttons shell) to an AppShell root. Re-skinning in the
// designer is a variant change on that AppShell root
// (catalog.ApplyVariant(shell, "AppShell", <name>)) — this file only
// performs the one-time migration onto it.
//
// Pages are what the user owns; chrome is what the variant owns. The
// migration keeps every page node (IDs included, so the page's own wires
// and bindings survive) and carries titles, icons and badge counts onto
// the AppShell root: title and icon ride the page node (Props
// "pageTitle"/"pageIcon", the shape goread/gowrite read), badges ride
// the root's pageBadges prop, and TabBadgeCount bindings are re-pointed
// onto the AppShell's PageBadgeCount field. Wires touching the old
// chrome (senders or receivers that are not transplanted pages) are
// dropped with it — the new chrome is synthesized by glimmer, exactly as
// picking a fresh variant would.
//
// **invariant:** after MigrateRootShell returns nil, the root hosts an
// inputs.AppShell carrying exactly the transplanted pages, every page is
// reachable by index, and no TabBadgeCount binding survives on the old
// host.

type shellPage struct {
	Node  models.NodeJSON
	Title string
	Icon  string
	// Badge is the page's old badge count (TabView shells only), so the
	// migration carries counts across and re-points TabBadgeCount
	// bindings onto the AppShell's page-indexed badge field.
	Badge int
	Rail  int
}

// ReskinRootShell converts doc's MainWidget root to an AppShell root
// wearing the given variant. The variant is carried as the AppShell
// node's Props["VariantName"] — the field sourcetrip emits as
// catalog.ApplyVariant(shell, "AppShell", <name>) and the open path reads
// back. The caller owns undo/refresh (clone, Reset,
// RecordSnapshot, FireMutate) — see the inspector's variant switch.
func ReskinRootShell(doc *models.Document, variant string, reg *catalog.Registry) error {
	if doc == nil {
		return fmt.Errorf("reskin: nil document")
	}
	variant = models.NormalizeMainWidgetLayout(variant)
	if existing := findAppShell(&doc.Root); existing != nil {
		// Already an AppShell root: re-skinning is a variant change on
		// it. Nothing to carry.
		setShellVariant(existing, variant)
		return nil
	}
	pages, oldHostID, oldChromeIDs := extractShellPages(&doc.Root, doc.Wires)
	pageIDs := map[string]bool{}
	for _, p := range pages {
		pageIDs[p.Node.ID] = true
	}
	// The app's own alert strips (NotificationList) stay above the shell,
	// wherever the old chrome nested them (a permanent sidebar carries its
	// alert inside the side column); page subtrees are left alone.
	var alerts []models.NodeJSON
	var collectAlerts func(n *models.NodeJSON)
	collectAlerts = func(n *models.NodeJSON) {
		for i := range n.Children {
			c := &n.Children[i]
			switch {
			case c.Type == "NotificationList":
				alerts = append(alerts, *c)
			case !pageIDs[c.ID]:
				collectAlerts(c)
			}
		}
	}
	collectAlerts(&doc.Root)
	for _, a := range alerts {
		keptIDs := map[string]bool{}
		shellCollectIDs(&a, keptIDs)
		for id := range keptIDs {
			delete(oldChromeIDs, id)
		}
	}
	shell := appShellNode(variant)
	shell.Children = nil
	for _, p := range pages {
		if p.Node.Props == nil {
			p.Node.Props = map[string]interface{}{}
		}
		if p.Title != "" {
			p.Node.Props["pageTitle"] = p.Title
		}
		if p.Icon != "" {
			p.Node.Props["pageIcon"] = p.Icon
		}
		// The count rides on the page's own node as `pageBadge`, the
		// shape goread reads and gowrite emits as SetPageBadgeCount.
		if p.Badge > 0 {
			p.Node.Props["pageBadge"] = p.Badge
		}
		shell.Children = append(shell.Children, p.Node)
	}
	// Wires touching the old chrome go with it; page-internal wires
	// survive — their endpoints moved with the pages.
	doc.Wires = dropChromeWires(doc.Wires, oldChromeIDs)
	// Badge bindings: old rail r's TabBadgeCount binding feeds page r's
	// PageBadgeCount on the new root; a binding whose page did not
	// survive is dropped (there is no destination to feed).
	oldToNew := map[int]int{}
	for i, p := range pages {
		oldToNew[p.Rail] = i
	}
	migrateBadgeBindings(doc, oldHostID, shell.ID, oldToNew)
	// Root-level alert strips (NotificationList) are the app's own, not
	// the old chrome's: they stay above the shell.
	kept := make([]models.NodeJSON, 0, len(alerts)+1)
	kept = append(kept, alerts...)
	doc.Root.Children = append(kept, shell)
	// The shell and the alert strips stack top to bottom; a legacy root that
	// laid its chrome out side by side must not keep that arrangement.
	if doc.Root.Props["layout"] == "Horizontal" {
		doc.Root.Props["layout"] = "Vertical"
	}
	return nil
}

// MigrateRootShell converts a legacy root (TabView rail/tabs, Drawer, or
// stack-and-buttons shell) to an AppShell root once. A root that is
// already an AppShell is a no-op beyond recording its variant. reg is the
// designer's catalog registry, kept for call-site symmetry with the
// scaffold path.
func MigrateRootShell(doc *models.Document, variant string, reg *catalog.Registry) error {
	return ReskinRootShell(doc, variant, reg)
}

// appShellNode builds the fresh AppShell node for variant: the chrome is
// recorded as Props["VariantName"], which sourcetrip emits as
// catalog.ApplyVariant(shell, "AppShell", <name>).
func appShellNode(variant string) models.NodeJSON {
	n := models.NodeJSON{ID: "main-shell", Type: "AppShell"}
	setShellVariant(&n, variant)
	return n
}

// setShellVariant records variant as node's chrome variant.
func setShellVariant(node *models.NodeJSON, variant string) {
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	node.Props["VariantName"] = variant
}

// findAppShell returns the first AppShell node under root, or nil.
func findAppShell(root *models.NodeJSON) *models.NodeJSON {
	if root == nil {
		return nil
	}
	if root.Type == "AppShell" {
		return root
	}
	for i := range root.Children {
		if n := findAppShell(&root.Children[i]); n != nil {
			return n
		}
	}
	return nil
}

// findPageHost returns the first TabView/StackedWidget in document order —
// the legacy shell's page host. Hosts precede page content structurally,
// so a nested tab strip inside a page never wins over the shell.
func findPageHost(root *models.NodeJSON) *models.NodeJSON {
	if root == nil {
		return nil
	}
	if root.Type == "TabView" || root.Type == "StackedWidget" {
		return root
	}
	for i := range root.Children {
		if host := findPageHost(&root.Children[i]); host != nil {
			return host
		}
	}
	return nil
}

// extractShellPages pulls the hosted pages out of a legacy MainWidget root
// with their nav titles, icons and badge counts, and reports the old host
// ID (badge-binding retarget source) and every non-page chrome ID (old
// wires touching those go away with the chrome).
func extractShellPages(root *models.NodeJSON, wires []models.Wire) (pages []shellPage, hostID string, chromeIDs map[string]bool) {
	chromeIDs = map[string]bool{}
	host := findPageHost(root)
	if host == nil {
		shellCollectIDs(root, chromeIDs)
		return nil, "", chromeIDs
	}
	hostID = host.ID
	if host.Type == "TabView" {
		labels := tabLabelStrings(host)
		icons := tabIconStrings(host)
		// Walk destination rails, not children: spacer rails own no
		// child (blind child order misaligns every label past one) and
		// action menu hosts are chrome, not pages (carrying one would
		// duplicate the fresh chrome's own menu). Labels carry
		// verbatim — even "" — with the child ID only as fallback past
		// the recorded labels, so the migration never renames a tab.
		for _, r := range nodeops.TabPageRails(host) {
			cp := nodeops.TabChildPosAt(host, r)
			if cp < 0 || cp >= len(host.Children) {
				continue
			}
			child := host.Children[cp]
			title := child.ID
			if r < len(labels) {
				title = labels[r]
			}
			icon := ""
			if r < len(icons) {
				icon = icons[r]
			}
			pages = append(pages, shellPage{Node: child, Title: title, Icon: icon, Badge: nodeops.TabBadgeAt(host, r), Rail: r})
		}
	} else {
		titles, ids := stackNavTitles(root, host, wires)
		for i, child := range host.Children {
			title := child.ID
			if i < len(titles) {
				title = titles[i]
			}
			icon := ""
			if i < len(ids) {
				if btn := shellFindNode(root, ids[i]); btn != nil {
					icon = buttonIcon(btn)
				}
			}
			pages = append(pages, shellPage{Node: child, Title: title, Icon: icon, Rail: i})
		}
	}
	pageIDs := map[string]bool{}
	for _, p := range pages {
		shellCollectIDs(&p.Node, pageIDs)
	}
	all := map[string]bool{}
	shellCollectIDs(root, all)
	for id := range all {
		if !pageIDs[id] {
			chromeIDs[id] = true
		}
	}
	return pages, hostID, chromeIDs
}

// migrateBadgeBindings moves the old host's TabBadgeCount bindings onto
// the new AppShell root's PageBadgeCount field: oldToNew maps the old
// page (rail) index to its new page index. A binding whose page did not
// survive the migration is dropped.
func migrateBadgeBindings(doc *models.Document, oldID, newID string, oldToNew map[int]int) {
	if doc == nil || oldID == "" {
		return
	}
	for i := range doc.RecordBindings {
		fields := doc.RecordBindings[i].Fields[:0]
		for _, f := range doc.RecordBindings[i].Fields {
			if f.Target == oldID && f.Field == "TabBadgeCount" {
				newIndex, ok := oldToNew[f.TabIndex]
				if !ok {
					continue
				}
				f.Target = newID
				f.Field = "PageBadgeCount"
				f.TabIndex = newIndex
			}
			fields = append(fields, f)
		}
		doc.RecordBindings[i].Fields = fields
	}
	_ = newID
}

// stackNavTitles recovers (title, buttonID) pairs for a StackedWidget
// shell, in page order. Select wires are authoritative: the wire arg is
// the page index, so this survives renamed buttons. Without wires it falls
// back to the nav container's buttons in order (outside the page host subtree,
// so a page-internal button row never hijacks the shell nav).
func stackNavTitles(root, host *models.NodeJSON, wires []models.Wire) ([]string, []string) {
	byIndex := map[int]models.NodeJSON{}
	best := -1
	for _, w := range wires {
		if w.ReceiverID != host.ID || w.Method != "Select" || len(w.Args) != 1 {
			continue
		}
		n, ok := w.Args[0].Value.(int)
		if !ok {
			continue
		}
		btn := shellFindNode(root, w.SenderID)
		if btn == nil || btn.Type != "Button" {
			continue
		}
		byIndex[n] = *btn
		if n > best {
			best = n
		}
	}
	if best >= 0 {
		titles := make([]string, 0, len(byIndex))
		ids := make([]string, 0, len(byIndex))
		for i := 0; i <= best; i++ {
			btn, ok := byIndex[i]
			if !ok {
				break
			}
			titles = append(titles, buttonText(&btn))
			ids = append(ids, btn.ID)
		}
		if len(titles) > 0 {
			return titles, ids
		}
	}
	nav := findNavContainerExcluding(root, host)
	if nav == nil {
		return nil, nil
	}
	var titles []string
	var ids []string
	for i := range nav.Children {
		titles = append(titles, buttonText(&nav.Children[i]))
		ids = append(ids, nav.Children[i].ID)
	}
	return titles, ids
}

// findNavContainerExcluding returns the first Container whose children are
// all Buttons, skipping the page host subtree — the page-button row of a
// stack shell (drawer/sidebar nav, top-bar nav). Pages may contain their own
// button rows; searching the whole tree unscoped lets a page-internal row
// win over the shell nav when it appears first in document order. Bars
// mixing labels and buttons never match.
func findNavContainerExcluding(root, exclude *models.NodeJSON) *models.NodeJSON {
	if root == nil {
		return nil
	}
	if root == exclude {
		return nil
	}
	if root.Type == "Container" && len(root.Children) > 0 {
		allButtons := true
		for i := range root.Children {
			if root.Children[i].Type != "Button" {
				allButtons = false
				break
			}
		}
		if allButtons {
			return root
		}
	}
	for i := range root.Children {
		if nav := findNavContainerExcluding(&root.Children[i], exclude); nav != nil {
			return nav
		}
	}
	return nil
}

// dropChromeWires removes wires touching replaced chrome (as sender or
// receiver). Page-internal wires survive: their endpoints moved with
// the pages.
func dropChromeWires(wires []models.Wire, chromeIDs map[string]bool) []models.Wire {
	kept := wires[:0]
	for _, w := range wires {
		if chromeIDs[w.SenderID] || chromeIDs[w.ReceiverID] {
			continue
		}
		kept = append(kept, w)
	}
	return kept
}

func buttonText(btn *models.NodeJSON) string {
	if btn == nil || btn.Props == nil {
		return ""
	}
	s, _ := btn.Props["text"].(string)
	return s
}

// buttonIcon reads a nav button's icon (the IconName prop that SetStartIcon
// persists as). "" means no icon — the top-bar template carries none.
func buttonIcon(btn *models.NodeJSON) string {
	if btn == nil || btn.Props == nil {
		return ""
	}
	s, _ := btn.Props["IconName"].(string)
	return s
}

func shellCollectIDs(node *models.NodeJSON, into map[string]bool) {
	if node == nil {
		return
	}
	if node.ID != "" {
		into[node.ID] = true
	}
	for i := range node.Children {
		shellCollectIDs(&node.Children[i], into)
	}
}

func shellFindNode(root *models.NodeJSON, id string) *models.NodeJSON {
	if root == nil {
		return nil
	}
	if root.ID == id {
		return root
	}
	for i := range root.Children {
		if found := shellFindNode(&root.Children[i], id); found != nil {
			return found
		}
	}
	return nil
}
