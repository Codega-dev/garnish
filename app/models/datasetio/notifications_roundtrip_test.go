package datasetio

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// A notification feed's audience clauses must survive the dataset-var round
// trip: the scope constant and the two is-null clauses are ordinary entries
// the dialog re-checks on reopen, so losing one on save would silently widen
// the feed.
func TestEmitParse_NotificationsFilterRoundTrip(t *testing.T) {
	nullOp := models.FilterOp("_is_null")
	want := models.Dataset{
		Name:   "feed",
		Target: "feed",
		Op:     ops.TableQuery{Field: "Notifications"},
		Filter: map[string]models.Ref{
			"scope":        models.RefConstant("group"),
			"dismissed_at": {Kind: models.RefKindConstant, Source: "true", Op: nullOp},
			"read_at":      {Kind: models.RefKindConstant, Source: "true", Op: nullOp},
		},
		Refresh: models.RefreshOnEvent("notificationsEvents"),
	}
	got, err := Parse("roundtrip.go", []byte("package p\n\n"+Emit(want)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("parsed %d datasets, want 1", len(got))
	}
	back := got[0]
	for k, wantRef := range want.Filter {
		gotRef, ok := back.Filter[k]
		if !ok {
			t.Errorf("clause %q missing after round trip: %+v", k, back.Filter)
			continue
		}
		if !gotRef.Equal(wantRef) {
			t.Errorf("clause %q = %+v, want %+v", k, gotRef, wantRef)
		}
	}
	if len(back.Filter) != len(want.Filter) {
		t.Errorf("filter = %+v, want %+v", back.Filter, want.Filter)
	}
	if back.Refresh != want.Refresh {
		t.Errorf("refresh = %+v, want %+v", back.Refresh, want.Refresh)
	}
}

// The is-null audience clauses must emit a real boolean into the binding:
// the engine types _is_null as Boolean, and a quoted "true" would be
// dropped as the wrong type — silently showing dismissed rows.
func TestEmitWire_NullClauseEmitsBool(t *testing.T) {
	ds := models.Dataset{
		Name:   "feed",
		Target: "feed",
		Op:     ops.TableQuery{Field: "Notifications"},
		Filter: map[string]models.Ref{
			"dismissed_at": {Kind: models.RefKindConstant, Source: "true", Op: models.FilterOp("_is_null")},
			"scope":        models.RefConstant("group"),
		},
	}
	got, err := EmitWire(ds, WireContext{Reg: catalog.New(), SourceVar: "feedSrc"})
	if err != nil {
		t.Fatalf("EmitWire: %v", err)
	}
	parseStmts(t, got)
	if !strings.Contains(got, `{Key: "dismissed_at", Const: true, Op: "_is_null"}`) {
		t.Errorf("dismissed clause must carry a bare boolean:\n%s", got)
	}
	if !strings.Contains(got, `{Key: "scope", Const: "group", Op: "_eq"}`) {
		t.Errorf("scope clause must keep its string form:\n%s", got)
	}
}
