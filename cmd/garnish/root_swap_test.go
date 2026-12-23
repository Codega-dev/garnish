package main

import (
	"sync/atomic"
	"testing"

	"example.com/garnish/app/fontstore"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/mainwindow"
	"github.com/ricochet2200/glimmer/theme"
)

// rootProbe is a root widget that counts its unmount and holds one live
// theme-change subscription, so a leaked old root is visible both through
// OnUnmount and through glimmer's hook registry.
type rootProbe struct {
	*core.BaseWidget
	unmounts atomic.Int32
}

func newRootProbe(id string) *rootProbe {
	r := &rootProbe{BaseWidget: core.NewBaseWidget(id)}
	r.OnUnmount = func() { r.unmounts.Add(1) }
	r.AddUnmountCancel(theme.SubscribeThemeChange(func() {}))
	return r
}

func TestRootSwapUnmountsOldRoot(t *testing.T) {
	mw := mainwindow.NewMainWindow(nil)
	t.Cleanup(mw.Close)
	g := &game{mw: mw}

	first := newRootProbe("root-0")
	g.setRoot(first)
	if got := first.unmounts.Load(); got != 0 {
		t.Fatalf("installing the first root unmounted it %d times", got)
	}
	g.setRoot(first)
	if got := first.unmounts.Load(); got != 0 {
		t.Fatalf("re-installing the current root unmounted it %d times", got)
	}

	baselineHooks := theme.LiveThemeChangeHooks()
	prev := first
	for i := 0; i < 10; i++ {
		next := newRootProbe("root-swap")
		g.setRoot(next)
		if got := prev.unmounts.Load(); got != 1 {
			t.Fatalf("swap %d: old root unmounted %d times, want 1", i, got)
		}
		if mw.Root != next {
			t.Fatalf("swap %d: root was not replaced", i)
		}
		if got := next.unmounts.Load(); got != 0 {
			t.Fatalf("swap %d: new root unmounted %d times on install", i, got)
		}
		if got := theme.LiveThemeChangeHooks(); got != baselineHooks {
			t.Fatalf("swap %d: live theme-change hooks = %d, want %d (old root's hook leaked)",
				i, got, baselineHooks)
		}
		prev = next
	}
}

// fontProbe is a fake shell that records SetFonts calls and the env it was
// handed.
type fontProbe struct {
	*core.BaseWidget
	calls atomic.Int32
	last  atomic.Pointer[fontstore.Env]
}

func newFontProbe(id string) *fontProbe {
	return &fontProbe{BaseWidget: core.NewBaseWidget(id)}
}

func (p *fontProbe) SetFonts(env *fontstore.Env) {
	p.calls.Add(1)
	p.last.Store(env)
}

func TestFontCatalogAppliedOnUIGoroutine(t *testing.T) {
	mw := mainwindow.NewMainWindow(nil)
	t.Cleanup(mw.Close)
	g := &game{mw: mw}

	oldShell := newFontProbe("old")
	g.setRoot(oldShell)

	env1 := &fontstore.Env{}
	done := make(chan struct{})
	go func() {
		g.stageFonts(env1)
		close(done)
	}()
	<-done
	if got := oldShell.calls.Load(); got != 0 {
		t.Fatalf("background callback touched the shell directly: SetFonts called %d times", got)
	}

	// Replace the shell before the UI update drains the staged catalog: the
	// result must apply to the current shell, not the one that was detached.
	current := newFontProbe("current")
	g.setRoot(current)
	g.applyPendingFonts()
	if got := oldShell.calls.Load(); got != 0 {
		t.Fatalf("detached shell received the catalog: SetFonts called %d times", got)
	}
	if got := current.calls.Load(); got != 1 {
		t.Fatalf("current shell SetFonts calls = %d, want 1", got)
	}
	if got := current.last.Load(); got != env1 {
		t.Fatalf("current shell got env %p, want %p", got, env1)
	}

	// A catalog staged after the swap is likewise untouched until Update runs.
	env2 := &fontstore.Env{}
	done = make(chan struct{})
	go func() {
		g.stageFonts(env2)
		close(done)
	}()
	<-done
	if got := current.calls.Load(); got != 1 {
		t.Fatalf("background callback touched the current shell before update: SetFonts calls = %d, want 1", got)
	}
	g.applyPendingFonts()
	if got := current.calls.Load(); got != 2 {
		t.Fatalf("current shell SetFonts calls after update = %d, want 2", got)
	}
	if got := current.last.Load(); got != env2 {
		t.Fatalf("current shell got env %p, want %p", got, env2)
	}
	if got := oldShell.calls.Load(); got != 0 {
		t.Fatalf("detached shell was touched: SetFonts called %d times", got)
	}
}
