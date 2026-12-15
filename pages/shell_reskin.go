package pages

import (
	"fmt"
	"os"
	"path/filepath"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/nodeops"
)

// shell_reskin.go re-skins an opened project's MainWidget root: switching
// the inspector's layout variant rewrites the root chrome to the picked
// variant's template while carrying the current pages across.
//
// Pages are what the user owns; chrome is what the variant owns. The
// transplant keeps every page widget node (IDs included, so the page's own
// wires and bindings survive) and re-titles/re-icons the new chrome's nav
// entries from the old ones. Stack-shell nav buttons are resized to the page count
// and rewired to stack.Select(i); tab shells get their tabLabels/tabIcons
// rewritten. Wires touching the old chrome (senders or receivers that are
// not transplanted pages) are dropped with it — re-skinning resets chrome
// customizations by design, exactly as picking a fresh template would.
//
// **invariant:** after ReskinRootShell returns nil, the root hosts exactly
// the transplanted pages (or the template placeholders when there were
// none), every page is reachable by index, and every stack-shell nav button
// has a matching Select wire.

type shellPage struct {
	Node  models.NodeJSON
	Title string
	Icon  string
	// Badge is the page tab's badge count (TabView shells only) and Rail
	// its old rail index, so a re-skin carries counts across and can
	// re-point TabBadgeCount bindings from old rails to new page order.
	Badge int
	Rail  int
}

// ReskinRootShell rewrites doc's MainWidget root children to the given
// variant's chrome, carrying the current pages across. reg is the
// designer's catalog registry (template parsing needs it, like the
// scaffold tests). The caller owns undo/refresh (clone, Reset,
// RecordSnapshot, FireMutate) — see the inspector's variant switch.
func ReskinRootShell(doc *models.Document, kind ShellKind, reg *catalog.Registry) error {
	if doc == nil {
		return fmt.Errorf("reskin: nil document")
	}
	fresh, err := parseShellTemplate(kind, reg)
	if err != nil {
		return err
	}
	freshHost := findPageHost(&fresh.Root)
	if freshHost == nil {
		return fmt.Errorf("reskin: %q template has no page host", string(kind))
	}
	oldHostID := ""
	if oldHost := findPageHost(&doc.Root); oldHost != nil {
		oldHostID = oldHost.ID
	}
	pages, oldNavIDs, oldChromeIDs := extractShellPages(&doc.Root, doc.Wires)
	if len(pages) == 0 {
		// No pages to carry — adopt the template chrome (and its
		// placeholders) wholesale.
		retargetReskinBadgeBindings(doc, oldHostID, "", false, nil)
		doc.Root.Children = fresh.Root.Children
		carryRootChrome(&doc.Root, &fresh.Root, kind)
		doc.Wires = append(doc.Wires, fresh.Wires...)
		return nil
	}
	nodes := make([]models.NodeJSON, len(pages))
	titles := make([]string, len(pages))
	icons := make([]string, len(pages))
	badges := make([]int, len(pages))
	for i, p := range pages {
		nodes[i] = p.Node
		titles[i] = p.Title
		icons[i] = p.Icon
		badges[i] = p.Badge
	}
	freshHost.Children = nodes
	var newNavIDs []string
	if freshHost.Type == "TabView" {
		if freshHost.Props == nil {
			freshHost.Props = map[string]interface{}{}
		}
		freshHost.Props["tabLabels"] = stringsToIface(titles)
		freshHost.Props["tabIcons"] = stringsToIface(icons)
		nodeops.SetTabBadges(freshHost, badges)
	} else {
		newNavIDs = fitNavButtonsWithIcons(&fresh.Root, freshHost, titles, icons)
	}
	// Wires: drop everything touching the old chrome, keep the template's
	// non-nav wires (e.g. the drawer hamburger toggle), and synthesize
	// canonical nav wires for the new buttons.
	doc.Wires = dropChromeWires(doc.Wires, oldChromeIDs)
	for _, w := range fresh.Wires {
		if !isNavSender(w.SenderID, oldNavIDs) && !isNavSender(w.SenderID, templateNavIDs(&fresh.Root)) {
			doc.Wires = append(doc.Wires, w)
		}
	}
	doc.Wires = append(doc.Wires, navWires(newNavIDs, freshHost.ID)...)
	retargetReskinBadgeBindings(doc, oldHostID, freshHost.ID, freshHost.Type == "TabView", pages)
	doc.Root.Children = fresh.Root.Children
	carryRootChrome(&doc.Root, &fresh.Root, kind)
	return nil
}

// parseShellTemplate parses the scaffold template for kind into a document,
// the same way the scaffold tests do. The temp file keeps the
// main_widget.glimmer.go name because goread derives the Build receiver
// from the filename.
func parseShellTemplate(kind ShellKind, reg *catalog.Registry) (*models.Document, error) {
	dir, err := os.MkdirTemp("", "reskin-mainwidget")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "main_widget.glimmer.go")
	if err := os.WriteFile(path, []byte(shellGlimmerTemplate(kind, nil)), 0o644); err != nil {
		return nil, err
	}
	doc, err := goread.Parse(path, reg)
	if err != nil {
		return nil, fmt.Errorf("reskin: parse %q template: %w", string(kind), err)
	}
	return doc, nil
}

// findPageHost returns the first TabView/StackedWidget in document order —
// the shell's page host. Hosts precede page content structurally, so a
// nested tab strip inside a page never wins over the shell.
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

// extractShellPages pulls the hosted pages out of a MainWidget root with
// their nav titles and icons. It also reports the nav button IDs (for wire
// cleanup) and every non-page chrome ID (old wires touching those go away
// with the chrome).
func extractShellPages(root *models.NodeJSON, wires []models.Wire) (pages []shellPage, navIDs []string, chromeIDs map[string]bool) {
	chromeIDs = map[string]bool{}
	host := findPageHost(root)
	if host == nil {
		shellCollectIDs(root, chromeIDs)
		return nil, nil, chromeIDs
	}
	if host.Type == "TabView" {
		labels := tabLabelStrings(host)
		icons := tabIconStrings(host)
		// Walk destination rails, not children: spacer rails own no
		// child (blind child order misaligns every label past one) and
		// action menu hosts are chrome, not pages (carrying one would
		// duplicate the fresh template's own menu). Labels carry
		// verbatim — even "" — with the child ID only as fallback past
		// the recorded labels, so a re-skin never renames a tab.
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
			pages = append(pages, shellPage{Node: child, Title: title, Icon: icon})
		}
		navIDs = ids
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
	return pages, navIDs, chromeIDs
}

// retargetReskinBadgeBindings re-points TabBadgeCount bindings from the
// transplanted-away host to the fresh one: a binding at old rail r now
// feeds page order index railToPage[r] on newID. On a stack shell (or with
// no pages carried) the old host's badge bindings are dropped — there is
// no tab rail left to feed.
func retargetReskinBadgeBindings(doc *models.Document, oldID, newID string, tabShell bool, pages []shellPage) {
	if doc == nil || oldID == "" {
		return
	}
	railToPage := make(map[int]int, len(pages))
	for i, p := range pages {
		railToPage[p.Rail] = i
	}
	for i := range doc.RecordBindings {
		fields := doc.RecordBindings[i].Fields[:0]
		for _, f := range doc.RecordBindings[i].Fields {
			if f.Target == oldID && f.Field == "TabBadgeCount" {
				page, ok := railToPage[f.TabIndex]
				if !tabShell || !ok {
					continue
				}
				f.Target = newID
				f.TabIndex = page
			}
			fields = append(fields, f)
		}
		doc.RecordBindings[i].Fields = fields
	}
}

// stackNavTitles recovers (title, buttonID) pairs for a StackedWidget
// shell, in page order. Select wires are authoritative: the wire arg is the
// page index, so this survives renamed buttons. Without wires it falls back
// to the nav container's buttons in order (outside the page host subtree,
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

// findNavContainer returns the first Container whose children are all
// Buttons — the page-button row of a stack shell (drawer/sidebar nav,
// top-bar nav). Bars mixing labels and buttons never match. Prefer
// findNavContainerExcluding with the page host when pages are present.
func findNavContainer(root *models.NodeJSON) *models.NodeJSON {
	return findNavContainerExcluding(root, nil)
}

// fitNavButtonsWithIcons resizes the nav buttons to the titles and additionally carries
// per-page icons onto the buttons' IconName prop (cleared when empty, so a
// cloned icon never leaks onto an iconless page).
func fitNavButtonsWithIcons(freshRoot, host *models.NodeJSON, titles, icons []string) []string {
	nav := findNavContainer(freshRoot)
	if nav == nil || len(nav.Children) == 0 {
		return nil
	}
	for len(nav.Children) < len(titles) {
		clone := cloneNode(nav.Children[len(nav.Children)-1])
		clone.ID = fmt.Sprintf("%s-%d", nav.ID, len(nav.Children))
		nav.Children = append(nav.Children, clone)
	}
	if len(nav.Children) > len(titles) {
		nav.Children = nav.Children[:len(titles)]
	}
	ids := make([]string, len(nav.Children))
	for i := range nav.Children {
		if nav.Children[i].Props == nil {
			nav.Children[i].Props = map[string]interface{}{}
		}
		nav.Children[i].Props["text"] = titles[i]
		if i < len(icons) && icons[i] != "" {
			nav.Children[i].Props["IconName"] = icons[i]
		} else {
			delete(nav.Children[i].Props, "IconName")
		}
		ids[i] = nav.Children[i].ID
	}
	_ = host
	return ids
}

// navWires builds canonical Clicked→Select(i) wires for nav buttons in
// order — the shape decodeWireCall produces for a single-statement
// `btn.SubscribeClicked(func() { stack.Select(i) })` closure.
func navWires(navIDs []string, stackID string) []models.Wire {
	wires := make([]models.Wire, 0, len(navIDs))
	for i, id := range navIDs {
		wires = append(wires, models.Wire{
			SenderID:     id,
			SenderType:   "Button",
			SignalName:   "Clicked",
			ReceiverID:   stackID,
			ReceiverType: "StackedWidget",
			Method:       "Select",
			Args:         []models.Arg{{Value: i}},
		})
	}
	return wires
}

// dropChromeWires removes wires touching replaced chrome (as sender or
// receiver). Page-internal wires survive: their endpoints moved with the
// pages.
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

// templateNavIDs lists button IDs in the fresh template's nav container,
// so stale parsed nav wires can be replaced by synthesized ones.
func templateNavIDs(freshRoot *models.NodeJSON) []string {
	nav := findNavContainer(freshRoot)
	if nav == nil {
		return nil
	}
	ids := make([]string, 0, len(nav.Children))
	for i := range nav.Children {
		ids = append(ids, nav.Children[i].ID)
	}
	return ids
}

func isNavSender(senderID string, navIDs []string) bool {
	for _, id := range navIDs {
		if id == senderID {
			return true
		}
	}
	return false
}

// carryRootChrome moves the template root's own props onto the document
// root (the layout engine the chrome needs) and records the shell choice
// for the inspector's pre-selection. Unknown to the construct/emit paths,
// Props["Shell"] rides the doc inertly — the chrome itself is the source
// of truth on reopen.
func carryRootChrome(docRoot, freshRoot *models.NodeJSON, kind ShellKind) {
	if v, ok := freshRoot.Props["layout"]; ok {
		if docRoot.Props == nil {
			docRoot.Props = map[string]interface{}{}
		}
		docRoot.Props["layout"] = v
	}
	if v, ok := freshRoot.Props["spacing"]; ok {
		if docRoot.Props == nil {
			docRoot.Props = map[string]interface{}{}
		}
		docRoot.Props["spacing"] = v
	}
	if docRoot.Props == nil {
		docRoot.Props = map[string]interface{}{}
	}
	docRoot.Props["Shell"] = string(kind)
}

// detectShellKind reads the shell kind off a MainWidget root's chrome for
// the inspector's pre-selection. It delegates to the shared app/models
// layout table so detection agrees with the picker's own vocabulary.
func detectShellKind(root *models.NodeJSON) ShellKind {
	return ParseShellKind(models.DetectMainWidgetLayout(root))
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

func stringsToIface(in []string) []interface{} {
	out := make([]interface{}, len(in))
	for i, s := range in {
		out[i] = s
	}
	return out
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

func cloneNode(n models.NodeJSON) models.NodeJSON {
	c := n
	if n.Props != nil {
		c.Props = make(map[string]interface{}, len(n.Props))
		for k, v := range n.Props {
			c.Props[k] = v
		}
	}
	if n.Children != nil {
		c.Children = make([]models.NodeJSON, len(n.Children))
		for i := range n.Children {
			c.Children[i] = cloneNode(n.Children[i])
		}
	}
	return c
}
