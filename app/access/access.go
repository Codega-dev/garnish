package access

import (
	"fmt"
	"sort"
	"strings"
)

// Group is one row of the Groups table: the org hierarchy's ltree path,
// its display name, and its kind ("personal" groups are left out of the
// Access page by the client).
type Group struct {
	ID   string
	Name string
	Path string
	Kind string
}

// Member is one membership resolved across Memberships, Users, GroupRoles
// and Groups. Origin is the membership's origin: empty when a person
// granted it, "connection:<name>" when that connection's sync manages it.
// RoleException is true when the role's own origin is set; RoleDenies is
// true when the role carries at least one deny rule.
type Member struct {
	MembershipID  string
	UserID        string
	Name          string
	Email         string
	Kind          string
	Disabled      bool
	GroupID       string
	GroupName     string
	GroupPath     string
	RoleID        string
	RoleName      string
	RoleException bool
	RoleDenies    bool
	Origin        string
}

// Ancestors returns every group whose path is a strict label prefix of the
// selected group's path, nearest first. For every group other than the
// root "system" it also includes the group whose path is exactly "system"
// (including a top-level tree whose path does not start with "system.").
// It is empty for "system" itself.
func Ancestors(groups []Group, id string) []Group {
	target, ok := findGroup(groups, id)
	if !ok || target.Path == "system" {
		return nil
	}
	seen := map[string]bool{}
	var out []Group
	var system []Group
	for _, g := range groups {
		if g.ID == target.ID || seen[g.ID] {
			continue
		}
		if g.Path == "system" {
			system = append(system, g)
			seen[g.ID] = true
			continue
		}
		if strings.HasPrefix(target.Path, g.Path+".") {
			seen[g.ID] = true
			out = append(out, g)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i].Path) != len(out[j].Path) {
			return len(out[i].Path) > len(out[j].Path)
		}
		return out[i].Path < out[j].Path
	})
	return append(out, system...)
}

// Descendants returns every group strictly beneath the selected group by
// path. For the root "system" it returns every other group.
func Descendants(groups []Group, id string) []Group {
	target, ok := findGroup(groups, id)
	if !ok {
		return nil
	}
	var out []Group
	for _, g := range groups {
		if g.ID == target.ID {
			continue
		}
		if target.Path == "system" || strings.HasPrefix(g.Path, target.Path+".") {
			out = append(out, g)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// ReachSentence describes what a role held in the selected group reaches.
func ReachSentence(groups []Group, id string) string {
	target, ok := findGroup(groups, id)
	if !ok {
		return ""
	}
	if target.Path == "system" {
		return "A role held here reaches every group on this server."
	}
	n := len(Descendants(groups, id))
	if n == 0 {
		return fmt.Sprintf("A role held here reaches %s only. It does not reach groups above or beside it.", target.Name)
	}
	word := "groups"
	if n == 1 {
		word = "group"
	}
	return fmt.Sprintf("A role held here reaches %s and the %d %s beneath it. It does not reach groups above or beside it.", target.Name, n, word)
}

// Split partitions members into those held in the selected group (here)
// and those held in one of its ancestors (above). Members held in sibling
// or descendant groups are left out. Both slices are sorted by name then
// role name.
func Split(members []Member, groups []Group, id string) (here, above []Member) {
	aboveIDs := map[string]bool{}
	for _, g := range Ancestors(groups, id) {
		aboveIDs[g.ID] = true
	}
	for _, m := range members {
		switch {
		case m.GroupID == id:
			here = append(here, m)
		case aboveIDs[m.GroupID]:
			above = append(above, m)
		}
	}
	sortMembers(here)
	sortMembers(above)
	return here, above
}

// Managed reports whether the membership is managed by a connection sync.
func Managed(m Member) bool {
	return strings.HasPrefix(m.Origin, "connection:")
}

// SourceWords describes where a membership came from: "Added by hand"
// when no origin is set, "<name> sync" for connection:<name>.
func SourceWords(m Member) string {
	if m.Origin == "" {
		return "Added by hand"
	}
	if strings.HasPrefix(m.Origin, "connection:") {
		return strings.TrimPrefix(m.Origin, "connection:") + " sync"
	}
	return m.Origin
}

func findGroup(groups []Group, id string) (Group, bool) {
	for _, g := range groups {
		if g.ID == id {
			return g, true
		}
	}
	return Group{}, false
}

func sortMembers(ms []Member) {
	sort.SliceStable(ms, func(i, j int) bool {
		if ms[i].Name != ms[j].Name {
			return ms[i].Name < ms[j].Name
		}
		if ms[i].RoleName != ms[j].RoleName {
			return ms[i].RoleName < ms[j].RoleName
		}
		return ms[i].MembershipID < ms[j].MembershipID
	})
}
