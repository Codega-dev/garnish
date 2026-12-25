package access

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ricochet2200/glimmer/predicate"
)

// CatalogInput is what BuildCatalog needs from the server: the schema's
// tables (with the fragment each comes from), the plugins' handler lists,
// and the declared channels.
type CatalogInput struct {
	Tables   []SchemaTable
	Plugins  []PluginHandlers
	Channels []ChannelDecl
	// ConditionTables maps a lower-cased table name to its condition
	// table (columns), when loaded.
	ConditionTables map[string]ConditionTable
}

// SchemaTable is one table or ticket kind of the server schema.
type SchemaTable struct {
	Name     string
	IsTicket bool
	Fragment string
}

// PluginHandlers is one plugin's reverse-RPC handler names.
type PluginHandlers struct {
	Plugin   string
	Handlers []string
}

// ChannelDecl is one channel declared in a schema fragment. Open channels
// (access open) are not gated by roles and never appear in the catalog.
type ChannelDecl struct {
	Name string
	Open bool
}

// Row is one grid row: a resource and the actions it offers.
type Row struct {
	Resource string
	Label    string
	Group    string
	Actions  []string
}

// Section is one catalog section, in display order.
type Section struct {
	Name string
	Rows []Row
}

// Catalog is the rows the role grid can show, in four sections.
type Catalog struct {
	Sections []Section
	// Tables maps a lower-cased table name to its condition table.
	Tables map[string]ConditionTable
}

// ColumnTitle returns the column title for an action in a section.
func ColumnTitle(section, action string) string {
	switch action {
	case "read":
		return "View"
	case "write":
		if section == "Channels" {
			return "Publish"
		}
		if section == "Special" {
			return "Allow"
		}
		return "Edit"
	case "delete":
		return "Delete"
	case "subscribe":
		if section == "Channels" {
			return "Listen"
		}
		return "Live updates"
	case "invoke":
		return "Run"
	case "transition":
		return "Move"
	case "assign":
		return "Assign"
	case "change_owner":
		return "Owner"
	}
	return action
}

var dataActions = []string{"read", "write", "delete", "subscribe"}
var ticketActions = []string{"read", "write", "delete", "subscribe", "transition", "assign", "change_owner"}

// BuildCatalog builds the catalog in section order: Data, Handlers,
// Channels, Special. A table with no rule anywhere still appears.
func BuildCatalog(in CatalogInput) Catalog {
	var cat Catalog
	// Data, grouped by fragment in first-seen order.
	var dataRows []Row
	seenFrag := map[string]bool{}
	var fragOrder []string
	for _, t := range in.Tables {
		actions := dataActions
		if t.IsTicket {
			actions = ticketActions
		}
		dataRows = append(dataRows, Row{
			Resource: strings.ToLower(t.Name),
			Label:    t.Name,
			Group:    t.Fragment,
			Actions:  append([]string(nil), actions...),
		})
		if !seenFrag[t.Fragment] {
			seenFrag[t.Fragment] = true
			fragOrder = append(fragOrder, t.Fragment)
		}
	}
	_ = fragOrder
	if len(dataRows) > 0 {
		cat.Sections = append(cat.Sections, Section{Name: "Data", Rows: dataRows})
	}
	var handlerRows []Row
	for _, p := range in.Plugins {
		for _, h := range p.Handlers {
			handlerRows = append(handlerRows, Row{
				Resource: "handler:" + strings.ToLower(h),
				Label:    h,
				Group:    p.Plugin,
				Actions:  []string{"invoke"},
			})
		}
	}
	if len(handlerRows) > 0 {
		cat.Sections = append(cat.Sections, Section{Name: "Handlers", Rows: handlerRows})
	}
	var channelRows []Row
	for _, ch := range in.Channels {
		if ch.Open {
			continue
		}
		channelRows = append(channelRows, Row{
			Resource: "channel:" + ch.Name,
			Label:    ch.Name,
			Actions:  []string{"write", "subscribe"},
		})
	}
	if len(channelRows) > 0 {
		cat.Sections = append(cat.Sections, Section{Name: "Channels", Rows: channelRows})
	}
	cat.Sections = append(cat.Sections, Section{Name: "Special", Rows: []Row{
		{Resource: "schema", Label: "schema", Actions: []string{"write"}},
		{Resource: "sharedfilters", Label: "sharedfilters", Actions: []string{"write"}},
	}})
	cat.Tables = in.ConditionTables
	return cat
}

// Rule is one RolePermissions row as the editor sees it.
type Rule struct {
	ID          string
	Resource    string
	Action      string
	Effect      string // "allow" or "deny"
	Conditional bool
	// Condition is the stored predicate, nil for an unconditional rule.
	Condition *predicate.Node
}

// CellState is a grid cell's resolved state.
type CellState int

const (
	CellNone CellState = iota
	CellAllow
	CellDeny
)

// Cell is one grid cell's resolved state plus the condition of its rule,
// when exactly one rule backs it.
type Cell struct {
	State       CellState
	Conditional bool
	Condition   *predicate.Node
	// Multi reports more than one stored rule backs this cell.
	Multi bool
}

// CellKey identifies one grid cell by resource and action.
type CellKey struct {
	Resource string
	Action   string
}

// CellKeyFor returns the map key for a resource/action cell.
func CellKeyFor(resource, action string) CellKey { return CellKey{Resource: resource, Action: action} }

// Grid is a catalog's cells resolved from a set of rules, plus the rules
// themselves and the rules outside the catalog.
type Grid struct {
	Catalog  Catalog
	Resolved map[CellKey]Cell
	Rules    []Rule
	Other    []Rule
	// Tables maps a resource (lower-cased table name) to its condition
	// table, when the caller loaded columns. Nil when unknown.
	Tables map[string]ConditionTable
}

// CellFor returns the cell for a resource/action, and whether the catalog
// has that cell at all.
func (g Grid) CellFor(resource, action string) (Cell, bool) {
	if !g.hasCell(resource, action) {
		return Cell{}, false
	}
	if c, ok := g.Resolved[CellKeyFor(resource, action)]; ok {
		return c, true
	}
	return Cell{State: CellNone}, true
}

func (g Grid) hasCell(resource, action string) bool {
	for _, s := range g.Catalog.Sections {
		for _, r := range s.Rows {
			if r.Resource != resource {
				continue
			}
			for _, a := range r.Actions {
				if a == action {
					return true
				}
			}
		}
	}
	return false
}

// GridFromRules resolves rules onto the catalog: deny wins over allow in
// a cell, and a rule outside the catalog goes to the Other rules section.
func GridFromRules(cat Catalog, rules []Rule) Grid {
	g := Grid{Catalog: cat, Resolved: map[CellKey]Cell{}, Rules: append([]Rule(nil), rules...), Tables: cat.Tables}
	counts := map[CellKey]int{}
	for _, r := range rules {
		if !g.hasCell(r.Resource, r.Action) {
			g.Other = append(g.Other, r)
			continue
		}
		k := CellKeyFor(r.Resource, r.Action)
		counts[k]++
		c := g.Resolved[k]
		if r.Conditional || r.Condition != nil {
			c.Conditional = true
		}
		if counts[k] == 1 {
			c.Condition = cloneNode(r.Condition)
		} else {
			c.Multi = true
			c.Condition = nil
		}
		if r.Effect == "deny" {
			c.State = CellDeny
		} else if c.State != CellDeny {
			c.State = CellAllow
		}
		g.Resolved[k] = c
	}
	return g
}

// Change is one write that turns stored rules into an edited grid.
type Change struct {
	Kind     string // "create", "update", "delete"
	RuleID   string
	Resource string
	Action   string
	Effect   string // "allow" or "deny"; empty for delete
	// Condition is the condition to store. HasCondition distinguishes a
	// stored condition from clearing it: with HasCondition false a write
	// stores null.
	Condition    *predicate.Node
	HasCondition bool
}

const (
	ChangeCreate = "create"
	ChangeUpdate = "update"
	ChangeDelete = "delete"
)

// DiffRules returns the writes turning before into after, in catalog
// order. Untouched cells produce no change. A cell whose condition
// changed (only, or with its state) produces an update carrying the new
// condition, or clearing it when emptied; a cell whose state changed but
// whose condition was not edited keeps its stored condition.
func DiffRules(before, after Grid) []Change {
	var out []Change
	for _, s := range before.Catalog.Sections {
		for _, r := range s.Rows {
			for _, a := range r.Actions {
				k := CellKeyFor(r.Resource, a)
				b, bok := before.Resolved[k]
				af, ok := after.Resolved[k]
				if !ok {
					continue
				}
				if b.Conditional && !ConditionsAllowed(s.Name, a) {
					continue
				}
				if !bok && b.State == CellNone && af.State == CellNone && !conditionEqual(b.Condition, af.Condition) {
					// Unreachable in practice; kept for completeness.
				}
				if b.State == af.State && conditionEqual(b.Condition, af.Condition) {
					continue
				}
				var held []Rule
				for _, ru := range before.Rules {
					if ru.Resource == r.Resource && ru.Action == a {
						held = append(held, ru)
					}
				}
				condChanged := !conditionEqual(b.Condition, af.Condition)
				if len(held) == 0 {
					if af.State != CellNone {
						out = append(out, Change{Kind: ChangeCreate, Resource: r.Resource, Action: a, Effect: effectOf(af.State), Condition: cloneNode(af.Condition), HasCondition: af.Condition != nil})
					}
					continue
				}
				if len(held) == 1 && af.State != CellNone {
					ch := Change{Kind: ChangeUpdate, RuleID: held[0].ID, Resource: r.Resource, Action: a, Effect: effectOf(af.State)}
					if condChanged {
						ch.Condition = cloneNode(af.Condition)
						ch.HasCondition = af.Condition != nil
					} else {
						ch.Condition = cloneNode(held[0].Condition)
						ch.HasCondition = held[0].Condition != nil
					}
					out = append(out, ch)
					continue
				}
				for _, ru := range held {
					out = append(out, Change{Kind: ChangeDelete, RuleID: ru.ID, Resource: r.Resource, Action: a})
				}
				if af.State != CellNone {
					out = append(out, Change{Kind: ChangeCreate, Resource: r.Resource, Action: a, Effect: effectOf(af.State), Condition: cloneNode(af.Condition), HasCondition: af.Condition != nil})
				}
			}
		}
	}
	return out
}

func effectOf(s CellState) string {
	if s == CellDeny {
		return "deny"
	}
	return "allow"
}

// verbFor returns the summary verb phrase for a section/action pair.
func verbFor(section, action string) string {
	switch action {
	case "read":
		return "view"
	case "write":
		if section == "Channels" {
			return "publish to"
		}
		return "edit"
	case "delete":
		return "delete"
	case "subscribe":
		if section == "Channels" {
			return "listen to"
		}
		return "get live updates for"
	case "invoke":
		return "run"
	case "transition":
		return "move"
	case "assign":
		return "assign"
	case "change_owner":
		return "change the owner of"
	}
	return action
}

func displayResource(r Row) string {
	if strings.HasPrefix(r.Resource, "handler:") {
		return strings.TrimPrefix(r.Resource, "handler:")
	}
	return r.Resource
}

// Summary renders one sentence per action with an allow (resources in
// catalog order), then one per deny, then the empty-grid line. A cell
// with a condition gets its own sentence restating the condition after
// "when"; a legacy conditional cell without a stored node keeps
// "(with a condition)".
func Summary(g Grid) []string {
	var allows []string
	var denies []string
	for _, s := range g.Catalog.Sections {
		actions := []string{}
		seen := map[string]bool{}
		for _, r := range s.Rows {
			for _, a := range r.Actions {
				if !seen[a] {
					seen[a] = true
					actions = append(actions, a)
				}
			}
		}
		for _, a := range actions {
			var res []string
			for _, r := range s.Rows {
				c, ok := g.CellFor(r.Resource, a)
				if !ok || c.State != CellAllow {
					continue
				}
				if c.Condition != nil {
					allows = append(allows, fmt.Sprintf("Can %s %s when %s.", verbFor(s.Name, a), displayResource(r), summarizeCondition(c.Condition, conditionSchemaFor(g, r.Resource))))
					continue
				}
				name := displayResource(r)
				if c.Conditional {
					name += " (with a condition)"
				}
				res = append(res, name)
			}
			if len(res) > 0 {
				allows = append(allows, fmt.Sprintf("Can %s %s.", verbFor(s.Name, a), strings.Join(res, ", ")))
			}
		}
		for _, r := range s.Rows {
			for _, a := range r.Actions {
				c, ok := g.CellFor(r.Resource, a)
				if !ok || c.State != CellDeny {
					continue
				}
				line := fmt.Sprintf("Can never %s %s", verbFor(s.Name, a), displayResource(r))
				if c.Condition != nil {
					line += " when " + summarizeCondition(c.Condition, conditionSchemaFor(g, r.Resource))
				}
				denies = append(denies, line+", whatever other roles say.")
			}
		}
	}
	if len(allows) == 0 && len(denies) == 0 {
		return []string{"This role allows nothing."}
	}
	return append(allows, denies...)
}

func conditionSchemaFor(g Grid, resource string) predicate.Schema {
	if g.Tables == nil {
		return nil
	}
	if t, ok := g.Tables[resource]; ok {
		return ConditionSchema(t)
	}
	return nil
}

// RoleSummary is one GroupRoles row with its member count and deny flag.
type RoleSummary struct {
	ID          string
	GroupID     string
	Name        string
	Template    string
	Origin      string
	MemberCount int
	HasDeny     bool
}

// Exception reports whether the role is an exception role (origin set).
func (r RoleSummary) Exception() bool { return r.Origin != "" }

// Managed reports whether omni manages the role (plugin: or request: name).
func (r RoleSummary) Managed() bool {
	return strings.HasPrefix(r.Name, "plugin:") || strings.HasPrefix(r.Name, "request:")
}

// RoleDetail is one role with its rules loaded.
type RoleDetail struct {
	ID          string
	GroupID     string
	Name        string
	Template    string
	Origin      string
	MemberCount int
	Rules       []Rule
}

// SortRows sorts catalog rows by resource for stable display where needed.
func SortRows(rows []Row) {
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Resource < rows[j].Resource })
}
