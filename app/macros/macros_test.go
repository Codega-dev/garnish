package macros

import (
	"context"
	"testing"

	"example.com/garnish/app/notify"
	"example.com/garnish/app/ticketcmd"
	"github.com/ricochet2200/glimmer/action"
)

func TestStoreVersionsAscend(t *testing.T) {
	st := New()
	v1 := st.Save("logs", "Ask for logs", "Please attach logs.", nil)
	v2 := st.Save("logs", "Ask for logs", "Please attach logs and version.", nil)
	if v1.Version != 1 || v2.Version != 2 {
		t.Fatalf("versions = %d/%d, want 1/2", v1.Version, v2.Version)
	}
	cur, ok := st.Current("logs")
	if !ok || cur.Body != v2.Body {
		t.Fatalf("current = %+v, want v2 body", cur)
	}
	if _, ok := st.Current("missing"); ok {
		t.Fatal("Current(unknown) reported ok")
	}
}

func TestSnapshotRestoreRoundTrip(t *testing.T) {
	st := New()
	st.Save("a", "A", "body-a", nil)
	st.Save("a", "A", "body-a2", nil)
	st.Save("b", "B", "body-b", nil)
	st2 := New()
	st2.Restore(st.Snapshot())
	cur, ok := st2.Current("a")
	if !ok || cur.Version != 2 || cur.Body != "body-a2" {
		t.Fatalf("restored current a = %+v", cur)
	}
	if len(st2.Snapshot()) != 3 {
		t.Fatalf("restored snapshot len = %d, want 3 versions kept", len(st2.Snapshot()))
	}
}

func runMacro(t *testing.T, reg *action.Registry, id string) {
	t.Helper()
	if _, err := reg.Run(context.Background(), nil, id, action.EmptyArgs()); err != nil {
		t.Fatalf("%s did not run: %v", id, err)
	}
}

func TestApplyPostsPinnedVersion(t *testing.T) {
	st := New()
	st.Save("logs", "Ask for logs", "v1 body", nil)
	exec := &ticketcmd.FakeExecutor{}
	var statuses []string
	d := ticketcmd.Deps{
		Exec:    exec,
		Context: func() ticketcmd.Context { return ticketcmd.Context{TicketIDs: []string{"t1", "t2"}} },
		Notify:  notify.Func(func(n notify.Note) { statuses = append(statuses, n.Text) }),
	}
	reg := action.New()
	ap := NewApplies(reg, d)
	ap.Sync(st)
	if _, ok := reg.Resolve(nil, "macro.apply-logs"); !ok {
		t.Fatal("apply entry missing after sync")
	}
	runMacro(t, reg, "macro.apply-logs")
	if len(exec.Comments) != 2 || exec.Comments[0].Body != "v1 body" {
		t.Fatalf("comments = %+v, want v1 body on both", exec.Comments)
	}
	st.Save("logs", "Ask for logs", "v2 body", nil)
	ap.Sync(st)
	runMacro(t, reg, "macro.apply-logs")
	if exec.Comments[2].Body != "v2 body" {
		t.Fatalf("after re-sync body = %q, want v2", exec.Comments[2].Body)
	}
}

func TestSyncAppliesDropsDeleted(t *testing.T) {
	st := New()
	st.Save("gone", "Gone", "x", nil)
	exec := &ticketcmd.FakeExecutor{}
	d := ticketcmd.Deps{
		Exec:    exec,
		Context: func() ticketcmd.Context { return ticketcmd.Context{TicketIDs: []string{"t1"}} },
		Notify:  notify.Func(func(notify.Note) {}),
	}
	reg := action.New()
	ap := NewApplies(reg, d)
	ap.Sync(st)
	st2 := New()
	ap.Sync(st2)
	if _, ok := reg.Resolve(nil, "macro.apply-gone"); ok {
		t.Fatal("deleted macro entry survived re-sync")
	}
}
