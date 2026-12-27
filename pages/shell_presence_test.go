package pages

import (
	"context"
	"example.com/garnish/internal/testwait"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// fakePresenceCheck is the mci stand-in: present flips under test control.
// Atomic so the watcher's probe goroutine and the test never race.
type fakePresenceCheck struct {
	present atomic.Bool
	calls   atomic.Int32
}

func (f *fakePresenceCheck) check(ctx context.Context) bool {
	f.calls.Add(1)
	return f.present.Load()
}

// installFakePresence swaps the shell's probe for f and restores the real
// one when the test ends.
func installFakePresence(t *testing.T, f *fakePresenceCheck) {
	t.Helper()
	prev := shellPresenceCheck
	shellPresenceCheck = f.check
	t.Cleanup(func() { shellPresenceCheck = prev })
}

// fakeHotkey records registrations without touching the OS.
type fakeHotkey struct {
	mu     sync.Mutex
	starts int
	stops  int
	onDown func()
	onUp   func()
}

func (f *fakeHotkey) Start(onDown, onUp func()) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.starts++
	f.onDown, f.onUp = onDown, onUp
	return nil
}

func (f *fakeHotkey) Stop() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stops++
}

func (f *fakeHotkey) ActiveCombo() string { return "Fake+H" }

func (f *fakeHotkey) counts() (starts, stops int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.starts, f.stops
}

// installFakeHotkey makes s register f on the next presence gain. A
// platform with a system hotkey also captures audio, so the fake reports
// capture support too: the controller the hotkey drives is built behind
// the voice.Supported gate.
func installFakeHotkey(s *MainPage, f *fakeHotkey) {
	s.newVoiceHotkey = func() (voiceHotkey, bool) { return f, true }
	s.voiceSeams.Supported = func() bool { return true }
}

// devTabButtons returns the destination buttons of the four mci-only tabs
// (Objectives, Models, GPU, Review), in page order.
func devTabButtons(t *testing.T, s *MainPage) []*inputs.Button {
	t.Helper()
	rail := mainShellOf(t, s)
	var out []*inputs.Button
	for _, match := range []func(core.Widget) bool{
		func(w core.Widget) bool { _, ok := w.(*Objectives); return ok },
		func(w core.Widget) bool { _, ok := w.(*Training); return ok },
		func(w core.Widget) bool { _, ok := w.(*GpuQueue); return ok },
		func(w core.Widget) bool { _, ok := w.(*Models); return ok },
	} {
		i := ShellPageIndex(s.shell, match)
		if i < 0 {
			t.Fatalf("dev tab %T missing from the shell", match(nil))
		}
		btn := shellDestButton(rail, i)
		if btn == nil {
			t.Fatalf("destination button %d missing", i)
		}
		out = append(out, btn)
	}
	return out
}

// applyPresence drains one watcher delivery on the UI goroutine, the way a
// frame would. A background probe (the sign-in Refresh) can record the
// same change first and post it a moment later; then this poll posts
// nothing, so keep draining until the dev tabs show what the watcher
// recorded.
func applyPresence(s *MainPage) {
	s.presence.PollNow()
	s.Update()
	want := s.presence.Present()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if devTabsShown(s) == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
		s.Update()
	}
}

// devTabsShown reports whether the first dev tab's destination button is
// visible.
func devTabsShown(s *MainPage) bool {
	idx := s.devTabIndices()
	if s.shell == nil || len(idx) == 0 {
		return false
	}
	btn := shellDestButton(s.shell, idx[0])
	return btn != nil && btn.IsVisible()
}

// awaitPresence flips presence the way applyPresence does, then pumps the
// shell until delivered reports that the watcher's value has reached the
// shell's subscribers, or 10 seconds pass. The shell's own watcher loop can
// probe the new value first; PollNow then sees no change and posts nothing,
// and that loop's post may land on the UI queue only after the first
// Update, so one Update is not enough. It reports whether delivered held.
func awaitPresence(s *MainPage, delivered func() bool) bool {
	applyPresence(s)
	deadline := time.Now().Add(10 * time.Second)
	for !delivered() {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(2 * time.Millisecond)
		s.Update()
	}
	return true
}

// settlePluginCalls pumps the shell until the fake server's /plugin/*
// hit count stops moving — in-flight loads have landed — and returns it.
func settlePluginCalls(s *MainPage, omni *fakeOmni) int {
	same := 0
	last := -1
	qsame := 0
	qlast := -1
	for i := 0; i < 40 && (same < 3 || qsame < 3); i++ {
		s.Update()
		time.Sleep(50 * time.Millisecond)
		if n := pluginCalls(omni); n == last {
			same++
		} else {
			same, last = 0, n
		}
		if q := omni.hits("/query"); q == qlast {
			qsame++
		} else {
			qsame, qlast = 0, q
		}
	}
	return pluginCalls(omni)
}

// pluginCalls counts the fake server's /plugin/* hits — the mci handler
// calls. The watcher's own probe goes through the fake check, never the
// network, so any hit is a page loading against mci.
func pluginCalls(f *fakeOmni) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for path, c := range f.calls {
		if strings.HasPrefix(path, "/plugin/") {
			n += c
		}
	}
	return n
}

// TestPresenceWatcher_DeliversChangesOnPost pins the watcher contract: the
// probe runs on the caller's goroutine, subscribers fire on the UI goroutine
// through post, and only on change.
func TestPresenceWatcher_DeliversChangesOnPost(t *testing.T) {
	fake := &fakePresenceCheck{}
	var mu sync.Mutex
	var delivered []bool
	w := NewPresenceWatcher(fake.check, func(fn func()) { fn() })
	unsub := w.Subscribe(func(present bool) {
		mu.Lock()
		delivered = append(delivered, present)
		mu.Unlock()
	})
	defer unsub()
	if w.Present() {
		t.Fatal("fresh watcher should start absent")
	}
	w.PollNow() // still absent: no delivery
	fake.present.Store(true)
	w.PollNow()
	w.PollNow() // no change: no second delivery
	fake.present.Store(false)
	w.PollNow()
	mu.Lock()
	defer mu.Unlock()
	if len(delivered) != 2 || !delivered[0] || delivered[1] {
		t.Fatalf("deliveries = %v, want [true false]", delivered)
	}
	if w.Present() {
		t.Fatal("Present should be false after the last poll")
	}
	if got := fake.calls.Load(); got != 4 {
		t.Fatalf("probe ran %d times, want 4 (one per PollNow)", got)
	}
}

// TestPresenceWatcher_StaleProbeCannotUndoNewer: two probes overlap. The
// first reads "absent" and is slow to record it; the second starts after
// mci appeared, reads "present" and records it first. The slow result is
// older, so it is dropped: the watcher stays present and delivers once.
// The shell's boot probes (the loop's first poll, Refresh) overlap a later
// poll like this when the machine is loaded.
func TestPresenceWatcher_StaleProbeCannotUndoNewer(t *testing.T) {
	var calls atomic.Int32
	readAbsent := make(chan struct{})
	release := make(chan struct{})
	check := func(context.Context) bool {
		if calls.Add(1) == 1 {
			close(readAbsent)
			<-release
			return false
		}
		return true
	}
	var mu sync.Mutex
	var delivered []bool
	w := NewPresenceWatcher(check, func(fn func()) { fn() })
	w.Subscribe(func(present bool) {
		mu.Lock()
		delivered = append(delivered, present)
		mu.Unlock()
	})
	slow := make(chan struct{})
	go func() {
		w.PollNow()
		close(slow)
	}()
	<-readAbsent
	w.PollNow()
	close(release)
	<-slow
	if !w.Present() {
		t.Fatal("a stale absent probe undid the newer present one")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(delivered) != 1 || !delivered[0] {
		t.Fatalf("deliveries = %v, want [true]", delivered)
	}
}

// TestPresenceWatcher_StartPollsOffUI pins the Start contract: the first
// probe and the ticker both run without the caller, and Stop ends them.
func TestPresenceWatcher_StartPollsOffUI(t *testing.T) {
	fake := &fakePresenceCheck{}
	fake.present.Store(true)
	var mu sync.Mutex
	var delivered []bool
	w := NewPresenceWatcher(fake.check, func(fn func()) { fn() })
	w.interval = 10 * time.Millisecond
	w.Subscribe(func(present bool) {
		mu.Lock()
		delivered = append(delivered, present)
		mu.Unlock()
	})
	w.Start()
	defer w.Stop()
	testwait.Until(t, 2*time.Second, "the start probe", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(delivered) > 0
	})
	mu.Lock()
	defer mu.Unlock()
	if len(delivered) != 1 || !delivered[0] {
		t.Fatalf("deliveries = %v, want exactly [true] from the start probe", delivered)
	}
	// Restarting must not stack tickers: one Stop, one loop.
	w.Start()
}

// TestShellPresence takes one shell through mci being absent at the start, appearing and
// going away.
func TestShellPresence(t *testing.T) {
	fake := &fakePresenceCheck{}
	installFakePresence(t, fake)
	omni := newFakeOmni(t, "")
	signedInSettings(t, omni)
	s := newTestShell(t)
	for _, part := range []struct {
		name string
		test func(*testing.T, *MainPage, *fakePresenceCheck, *fakeOmni)
	}{
		{"AbsentAtStart", absentAtStartHidesDevTabsAndHotkey},
		{"FlipToPresent", flipToPresentShowsTabsAndRegistersHotkey},
		{"FlipBack", flipBackHidesMovesSelectionAndUnregisters},
	} {
		t.Run(part.name, func(t *testing.T) { part.test(t, s, fake, omni) })
		fake.present.Store(false)
		applyPresence(s)
	}
}

// absentAtStartHidesDevTabsAndHotkey: with mci absent the
// four dev tabs hide, the voice hotkey stays unregistered, and pumping
// frames starts no mci handler call.
func absentAtStartHidesDevTabsAndHotkey(t *testing.T, s *MainPage, fake *fakePresenceCheck, omni *fakeOmni) {
	hk := &fakeHotkey{}
	installFakeHotkey(s, hk)
	applyPresence(s)

	for i, btn := range devTabButtons(t, s) {
		if btn.IsVisible() {
			t.Errorf("dev tab %d visible while mci is absent", i)
		}
	}
	if s.hotkey != nil {
		t.Error("voice hotkey registered while mci is absent")
	}
	if starts, _ := hk.counts(); starts != 0 {
		t.Errorf("hotkey started %d times while mci is absent, want 0", starts)
	}
	// Let any stray load goroutine fire: none may reach an mci handler.
	if n := settlePluginCalls(s, omni); n != 0 {
		t.Errorf("%d mci handler calls while mci is absent, want 0", n)
	}
}

// flipToPresentShowsTabsAndRegistersHotkey: when mci
// attaches the tabs appear without a restart and the hotkey registers.
func flipToPresentShowsTabsAndRegistersHotkey(t *testing.T, s *MainPage, fake *fakePresenceCheck, omni *fakeOmni) {
	hk := &fakeHotkey{}
	installFakeHotkey(s, hk)
	applyPresence(s)

	// Presence is gained once the hotkey seam is in place: the watcher
	// delivers only on change, and a boot probe can record the value
	// before the seam exists — then no delivery ever reaches the shell.
	fake.present.Store(true)
	applyPresence(s)

	for i, btn := range devTabButtons(t, s) {
		if !btn.IsVisible() {
			t.Errorf("dev tab %d hidden while mci is present", i)
		}
	}
	if s.hotkey == nil {
		t.Fatal("voice hotkey not registered while mci is present")
	}
	if starts, _ := hk.counts(); starts != 1 {
		t.Errorf("hotkey started %d times, want 1", starts)
	}
	// A second delivery without a change registers nothing more.
	applyPresence(s)
	if starts, _ := hk.counts(); starts != 1 {
		t.Errorf("hotkey started %d times after no-change poll, want 1", starts)
	}
}

// flipBackHidesMovesSelectionAndUnregisters: when mci
// goes away the tabs hide, the selection leaves the hidden tab, and the
// hotkey unregisters — with no mci handler call after the flip.
func flipBackHidesMovesSelectionAndUnregisters(t *testing.T, s *MainPage, fake *fakePresenceCheck, omni *fakeOmni) {
	hk := &fakeHotkey{}
	installFakeHotkey(s, hk)
	// Presence is gained once the hotkey seam is in place — see
	// flipToPresentShowsTabsAndRegistersHotkey.
	fake.present.Store(true)
	applyPresence(s)

	training := ShellPageIndex(s.shell, func(w core.Widget) bool {
		_, ok := w.(*Training)
		return ok
	})
	if training < 0 {
		t.Fatal("Training page missing from the shell")
	}
	s.shell.Select(training)
	if s.shell.Active() != training {
		t.Fatalf("setup: active = %d, want the Training page %d", s.shell.Active(), training)
	}

	fake.present.Store(false)
	before := settlePluginCalls(s, omni)
	applyPresence(s)

	for i, btn := range devTabButtons(t, s) {
		if btn.IsVisible() {
			t.Errorf("dev tab %d visible after mci went away", i)
		}
	}
	if s.shell.Active() == training {
		t.Error("selection stayed on the hidden Training tab")
	}
	if got := s.shell.Active(); got != 0 {
		t.Errorf("selection = %d, want the first visible tab (Designer at 0)", got)
	}
	if s.hotkey != nil {
		t.Error("voice hotkey still registered after mci went away")
	}
	if _, stops := hk.counts(); stops != 1 {
		t.Errorf("hotkey stopped %d times, want 1", stops)
	}
	if n := settlePluginCalls(s, omni); n != before {
		t.Errorf("%d new mci handler calls after mci went away, want 0", n-before)
	}
}

// TestShellPresenceCheck_SignedOutCountsAsAbsent: without a data token the
// probe reports absent without touching the network.
func TestShellPresenceCheck_SignedOutCountsAsAbsent(t *testing.T) {
	seedTestSettings(t, appsettings.Settings{})
	if got := shellPresenceCheck(context.Background()); got {
		t.Error("signed out: presence = true, want absent without a token")
	}
}

// signedInSettings points the shell at the fake omni as a signed-in user:
// the presence probe may run, and any page load lands where the test can
// count it.
func signedInSettings(t *testing.T, omni *fakeOmni) {
	t.Helper()
	seedTestSettings(t, appsettings.Settings{
		ServerURL: omni.URL + "/query",
		APIKey:    "user-key",
	})
}
