package access

import (
	"reflect"
	"testing"
)

var testGroups = []Group{
	{ID: "sys", Name: "System", Path: "system", Kind: "system"},
	{ID: "acme", Name: "Acme", Path: "system.acme", Kind: "user"},
	{ID: "sales", Name: "Sales", Path: "system.acme.sales", Kind: "user"},
	{ID: "support", Name: "Support", Path: "system.acme.support", Kind: "user"},
	{ID: "top", Name: "Top Org", Path: "toporg", Kind: "user"},
	{ID: "topsales", Name: "Top Sales", Path: "toporg.sales", Kind: "user"},
	{ID: "globex", Name: "Globex", Path: "system.globex", Kind: "user"},
	{ID: "personal", Name: "Ada", Path: "system.acme.ada", Kind: "personal"},
}

func ids(groups []Group) []string {
	if len(groups) == 0 {
		return nil
	}
	out := make([]string, 0, len(groups))
	for _, g := range groups {
		out = append(out, g.ID)
	}
	return out
}

func TestAncestors(t *testing.T) {
	tests := []struct {
		name string
		id   string
		want []string
	}{
		{name: "nested", id: "sales", want: []string{"acme", "sys"}},
		{name: "one level under system", id: "acme", want: []string{"sys"}},
		{name: "top-level tree still reaches system", id: "top", want: []string{"sys"}},
		{name: "top-level child", id: "topsales", want: []string{"top", "sys"}},
		{name: "root itself is empty", id: "sys", want: nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ids(Ancestors(testGroups, tc.id))
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Ancestors(%s) = %v, want %v", tc.id, got, tc.want)
			}
		})
	}
}

func TestDescendants(t *testing.T) {
	tests := []struct {
		name string
		id   string
		want []string
	}{
		{name: "system reaches every other group", id: "sys", want: []string{"acme", "personal", "sales", "support", "globex", "top", "topsales"}},
		{name: "subtree", id: "acme", want: []string{"personal", "sales", "support"}},
		{name: "leaf", id: "sales", want: nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ids(Descendants(testGroups, tc.id))
			if len(got) == 0 && len(tc.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Descendants(%s) = %v, want %v", tc.id, got, tc.want)
			}
		})
	}
}

func TestReachSentence(t *testing.T) {
	tests := []struct {
		name string
		id   string
		want string
	}{
		{
			name: "system",
			id:   "sys",
			want: "A role held here reaches every group on this server.",
		},
		{
			name: "one descendant",
			id:   "acme",
			want: "A role held here reaches Acme and the 3 groups beneath it. It does not reach groups above or beside it.",
		},
		{
			name: "exactly one",
			id:   "top",
			want: "A role held here reaches Top Org and the 1 group beneath it. It does not reach groups above or beside it.",
		},
		{
			name: "leaf",
			id:   "sales",
			want: "A role held here reaches Sales only. It does not reach groups above or beside it.",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ReachSentence(testGroups, tc.id); got != tc.want {
				t.Fatalf("ReachSentence(%s) = %q, want %q", tc.id, got, tc.want)
			}
		})
	}
}

func TestSplit(t *testing.T) {
	members := []Member{
		{MembershipID: "m1", GroupID: "sales", Name: "Zoe", RoleName: "editor"},
		{MembershipID: "m2", GroupID: "acme", Name: "Ada", RoleName: "admin"},
		{MembershipID: "m3", GroupID: "support", Name: "Sam", RoleName: "viewer"},
		{MembershipID: "m4", GroupID: "sales", Name: "Ada", RoleName: "viewer"},
	}
	here, above := Split(members, testGroups, "sales")
	if got, want := idsOfMembers(here), []string{"m4", "m1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("here = %v, want %v", got, want)
	}
	if got, want := idsOfMembers(above), []string{"m2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("above = %v, want %v", got, want)
	}
}

func idsOfMembers(ms []Member) []string {
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		out = append(out, m.MembershipID)
	}
	return out
}

func TestManagedAndSourceWords(t *testing.T) {
	tests := []struct {
		name    string
		origin  string
		managed bool
		words   string
	}{
		{name: "by hand", origin: "", managed: false, words: "Added by hand"},
		{name: "connection sync", origin: "connection:entra", managed: true, words: "entra sync"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := Member{Origin: tc.origin}
			if got := Managed(m); got != tc.managed {
				t.Errorf("Managed(%q) = %v, want %v", tc.origin, got, tc.managed)
			}
			if got := SourceWords(m); got != tc.words {
				t.Errorf("SourceWords(%q) = %q, want %q", tc.origin, got, tc.words)
			}
		})
	}
}
