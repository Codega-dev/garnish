package gqlsource

import (
	"testing"

	"github.com/ricochet2200/glimmer/predicate"
)

// TestPushdownSkipsFieldCompare pins that a leaf with ValRef is never
// lowered to a where-clause (it stays for the compiled Program) while an
// eq comparison still filters rows whose fields differ.
func TestPushdownSkipsFieldCompare(t *testing.T) {
	url, _ := ticketsSchemaServer(t, func(gqlRequest) string { return listJSON("tickets", "") })
	s := newTicketsSource(url, nil)
	waitSchema(t, s)
	ts := s.tableSchemaFor()

	leaf := predicate.Node{Op: predicate.OpEq, Ref: "title", ValRef: "kind"}
	if _, ok := s.lowerRule(ts, leaf); ok {
		t.Fatal("ValRef leaf lowered to a where-clause; want refused")
	}
	if s.SupportsRule(0, leaf) {
		t.Fatal("SupportsRule accepted a ValRef leaf")
	}

	prog, err := predicate.Compile(leaf)
	if err != nil {
		t.Fatalf("compile ValRef leaf: %v", err)
	}
	differ := func(ref string) any {
		if ref == "title" {
			return "alpha"
		}
		if ref == "kind" {
			return "beta"
		}
		return nil
	}
	if prog.Match(differ) {
		t.Fatal("eq comparison matched a row whose two fields differ")
	}
	same := func(ref string) any {
		if ref == "title" || ref == "kind" {
			return "alpha"
		}
		return nil
	}
	if !prog.Match(same) {
		t.Fatal("eq comparison rejected a row whose two fields match")
	}
}
