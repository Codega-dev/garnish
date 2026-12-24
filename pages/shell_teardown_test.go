package pages

import (
	"example.com/garnish/internal/testwait"
	"os"
	"runtime"
	"runtime/pprof"
	"testing"
	"time"
	"weak"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// presenceLoopRunning reports whether the shell's presence probe loop is
// still up: Start sets stopCh, Stop nils it.
func presenceLoopRunning(s *MainPage) bool {
	s.presence.mu.Lock()
	defer s.presence.mu.Unlock()
	return s.presence.stopCh != nil
}

// TestShell_UnmountStopsItsBackgroundWork pins the shell's side of teardown:
// the presence probe and the voice hotkey run off the UI goroutine and hold
// the shell, so an unmounted shell that left them running could never be
// freed. Each test that built a shell used to leave one of each behind.
func TestShell_UnmountStopsItsBackgroundWork(t *testing.T) {
	fake := &fakePresenceCheck{}
	fake.present.Store(true)
	installFakePresence(t, fake)

	s := newTestShell(t)
	hk := &fakeHotkey{}
	installFakeHotkey(s, hk)
	applyPresence(s) // mci present: the hotkey registers
	if starts, _ := hk.counts(); starts != 1 {
		t.Fatalf("hotkey starts = %d, want 1 — the test would not show it being stopped", starts)
	}
	if !presenceLoopRunning(s) {
		t.Fatal("the presence loop is not running on a built shell — the test would prove nothing")
	}

	core.FireUnmount(s)

	if presenceLoopRunning(s) {
		t.Error("unmounting the shell left its presence probe loop running")
	}
	if _, stops := hk.counts(); stops != 1 {
		t.Errorf("unmounting the shell stopped the hotkey %d times, want 1", stops)
	}

	// A second unmount (a window closed after its root was already torn
	// down) must be harmless.
	core.FireUnmount(s)
	if _, stops := hk.counts(); stops != 1 {
		t.Errorf("a second unmount stopped the hotkey again (%d stops)", stops)
	}
}

// openedShellRef opens the page with the given rail id in a fresh shell, the
// way the page-open tests do, paints it once, and returns a weak pointer to
// the shell after the subtest (and so its cleanups) has ended. Not inlined, so
// the shell cannot linger in the caller's frame.
//
// With paintSweep it is also the -short stand-in of
// TestPageOpen_PaintsAndLeavesDiskAlone for this page: the one draw feeds the
// paint assertion too, the page must have an area, and the working tree is
// snapshotted immediately before the page opens and diffed after the subtest
// and its cleanups have ended. Without paintSweep it walks no tree.
//
//go:noinline
func openedShellRef(t *testing.T, id string, paintSweep bool) weak.Pointer[MainPage] {
	var ref weak.Pointer[MainPage]
	var before treeSnapshot
	if paintSweep {
		before = snapshotTree(t)
	}
	t.Run(id, func(t *testing.T) {
		f := newFakeOmni(t, smokeDSL)
		useFakeOmni(t, f)
		shell, page, viewport := openPageUntilPainted(t, id)
		if paintSweep {
			requirePageArea(t, id, page.Bounds())
		}
		n := distinctColorsIn(shell, viewport, page.Bounds())
		if paintSweep {
			requirePagePainted(t, id, n)
		}
		if n < 4 {
			t.Fatalf("%q painted only %d distinct colours — the shell under test is blank", id, n)
		}
		ref = weak.Make(shell)
	})
	if paintSweep {
		requireDiskUntouched(t, id, before)
	}
	return ref
}

// settledGoroutines collects and waits until the goroutine count stops
// falling, then returns it.
func settledGoroutines() int {
	n := runtime.NumGoroutine()
	for same := 0; same < 5; {
		runtime.GC()
		time.Sleep(20 * time.Millisecond)
		if m := runtime.NumGoroutine(); m < n {
			n, same = m, 0
		} else {
			same++
		}
	}
	return n
}

// TestShell_IsFreedWhenItsTestEnds is the regression for the pages test
// binary that held 3 GB: no shell a test built was ever freed. Each one left
// goroutines running that held it (data subscriptions, a file watcher, the
// presence probe, one validator per editor), and its window's theme hook held
// it too, so the binary grew by 60 MB per painted shell until two of them
// filled the build machine's memory.
//
// For every page in the nav rail: open it in a fresh shell, paint it, end the
// test that built it, and require the shell to be collectable and its
// goroutines gone. A page that starts something and never stops it fails here
// by name.
//
// Under -short the measured shells also carry the paint sweep
// (TestPageOpen_PaintsAndLeavesDiskAlone is full-tier only): each measured
// page must have an area, paint, and leave the working tree as it was,
// checked against a snapshot taken immediately before that page opens. The
// two unmeasured shells are not snapshotted.
// flushThemeHooks replaces the canceled entries SetTheme's in-place
// compaction leaves in its hook slice's backing array. Those entries keep
// their widgets — and every shell those widgets belong to — reachable even
// though the hooks are canceled; enough live no-op hooks overwrite the stale
// slots (or move the slice to a fresh backing array) before the sweep runs.
func flushThemeHooks() {
	const churn = 1 << 16
	cancels := make([]func(), 0, churn)
	for i := 0; i < churn; i++ {
		cancels = append(cancels, theme.SubscribeThemeChange(func() {}))
	}
	theme.SetTheme(theme.Active())
	for _, cancel := range cancels {
		cancel()
	}
	theme.SetTheme(theme.Active())
}

func TestShell_IsFreedWhenItsTestEnds(t *testing.T) {
	theme.SetTheme(themes.Light())
	ids := railPageIDs(t)

	// One shell first, so goroutines the process starts once (the HTTP
	// transport, font loading) are in the baseline.
	openedShellRef(t, ids[0], false)
	baseline := settledGoroutines()

	refs := map[string]weak.Pointer[MainPage]{}
	for _, id := range ids {
		refs[id] = openedShellRef(t, id, testing.Short())
	}
	// One more shell, not measured. Building a shell points the process-wide
	// "current shell" slots at it (the active command registry, the command
	// resolver, the fence and chat-row builders), and they stay pointed at it
	// after it is unmounted, until the next shell replaces them. That holds
	// one shell, the most recent, however many were built — the same one
	// shell's worth the baseline above already counts — so it is not what
	// this test is about. Every shell before the most recent must be free.
	openedShellRef(t, ids[0], false)

	// Canceled theme hooks are only compacted by SetTheme, and that
	// compaction reuses the hook slice's backing array: canceled entries
	// past the new length still keep every shell's widgets reachable.
	// Overwrite that backlog before the sweep asks the GC.
	flushThemeHooks()

	var held []string
	testwait.UntilDo(t, 5*time.Second, "the shells to be released", func() {
		runtime.GC()
		held = held[:0]
		for _, id := range ids {
			if refs[id].Value() != nil {
				held = append(held, id)
			}
		}
	}, func() bool {
		return len(held) == 0 && runtime.NumGoroutine() <= baseline
	})
	if len(held) > 0 {
		t.Errorf("%d of %d shells are still reachable after their tests ended; pages opened in them: %v",
			len(held), len(ids), held)
	}
	if n := runtime.NumGoroutine(); n > baseline {
		t.Errorf("%d goroutines are still running that were not before these shells were built (%d now, %d before)",
			n-baseline, n, baseline)
		if os.Getenv("SHELL_LEAK_DUMP") != "" {
			_ = pprof.Lookup("goroutine").WriteTo(os.Stderr, 1)
		}
	}
}
