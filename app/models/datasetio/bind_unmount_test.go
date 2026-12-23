package datasetio

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// TestGeneratedBindingCancelsWatchOnUnmount is the regression for a page's
// server subscriptions outliving it. Every data-bound page's generated
// bindData used to declare `ctx := context.Background()` and start
// `go src.Watch(ctx)`; that context can never be cancelled, so each page's
// watch goroutines and their subscriptions survived the page, and every shell
// rebuild (a re-sign-in) added a fresh set on top.
//
// The preamble now declares a cancellable context and registers its cancel on
// the page receiver, which is what FireUnmount (a permanent RemoveChild)
// runs. This checks the three things that matter in the emitted text: the
// cancellable context, the unmount registration under the receiver the
// generator was given, and the absence of the un-cancellable declaration.
func TestGeneratedBindingCancelsWatchOnUnmount(t *testing.T) {
	types := map[string]string{"designs-tree": "Tree"}
	datasets := []models.Dataset{{
		Name: "designs", Target: "designs-tree", Op: ops.TableQuery{Field: "designs"},
		Columns: []models.ColumnBinding{{Field: "name"}, {Field: "updatedAt"}},
	}}
	bc := bindContext(types)
	got, err := EmitBindData(datasets, bc)
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)

	// The watch itself is what needs cancelling.
	if !strings.Contains(got, ".Watch(ctx)") {
		t.Fatalf("this binding shape should start a watch:\n%s", got)
	}
	// A cancellable context, not context.Background() on its own.
	if !strings.Contains(got, "ctx, cancel := context.WithCancel(context.Background())") {
		t.Errorf("the watch context must be cancellable:\n%s", got)
	}
	// The cancel is registered on the page, under the receiver the caller
	// gave the generator — not on a fixed name.
	if !strings.Contains(got, "p.AddUnmountCancel(cancel)") {
		t.Errorf("the cancel must be registered on the page receiver (%q):\n%s", bc.RecvVar, got)
	}
	// The old declaration cannot be cancelled, so it must be gone.
	if strings.Contains(got, "ctx := context.Background()") {
		t.Errorf("the un-cancellable declaration is still emitted:\n%s", got)
	}
}

// TestGeneratedBinding_UnmountCancelRidesEveryDataset checks the same thing
// for the shape that has several datasets in one bindData: they share the one
// context and the one registration, so the preamble is declared once, above
// the first watch, and not per dataset (a second `ctx, cancel :=` in the same
// scope is a redeclaration, and a per-dataset cancel would cancel the shared
// context the other datasets still watch on).
func TestGeneratedBinding_UnmountCancelRidesEveryDataset(t *testing.T) {
	types := map[string]string{"designs-tree": "Tree", "groups-tree": "Tree"}
	datasets := []models.Dataset{
		{
			Name: "designs", Target: "designs-tree", Op: ops.TableQuery{Field: "designs"},
			Columns: []models.ColumnBinding{{Field: "name"}},
		},
		{
			Name: "groups", Target: "groups-tree", Op: ops.TableQuery{Field: "groups"},
			Columns: []models.ColumnBinding{{Field: "name"}},
		},
	}
	got, err := EmitBindData(datasets, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)

	if n := strings.Count(got, "Watch(ctx)"); n != 2 {
		t.Fatalf("want two watches, got %d:\n%s", n, got)
	}
	if n := strings.Count(got, "context.WithCancel(context.Background())"); n != 1 {
		t.Errorf("the two datasets must share one context, got %d declarations:\n%s", n, got)
	}
	if n := strings.Count(got, "p.AddUnmountCancel(cancel)"); n != 1 {
		t.Errorf("want one unmount registration, got %d:\n%s", n, got)
	}
	// The declaration precedes the first watch it feeds.
	decl := strings.Index(got, "ctx, cancel := context.WithCancel(context.Background())")
	firstWatch := strings.Index(got, "Watch(ctx)")
	if decl < 0 || firstWatch < 0 || decl > firstWatch {
		t.Errorf("the context must be declared before the first watch:\n%s", got)
	}
}
