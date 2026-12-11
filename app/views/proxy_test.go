package views

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/action"
)

func TestProxy_ForwardsDottedCommands(t *testing.T) {
	root, leaf := scopeChain()
	s := NewScope(action.New(), root)
	var gotHandler string
	var gotArgs []any
	results := make(chan string, 4)
	s.Fallback(Proxy(DottedIDs,
		func(handler string, args []any) (string, error) {
			gotHandler, gotArgs = handler, args
			return "recorded", nil
		},
		func(s string) { results <- s }))
	if _, err := s.Fire(leaf, "mci.decide", []any{"b-1"}); err != nil {
		t.Fatalf("dotted command should proxy: %v", err)
	}
	if _, err := s.Fire(leaf, "selectTicket", []any{"b-1"}); err == nil {
		t.Fatal("bare host command must stay local (unresolved here)")
	}
	select {
	case r := <-results:
		if r != "recorded" {
			t.Fatalf("result = %q, want recorded", r)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("proxy result never reported")
	}
	if gotHandler != "mci.decide" || len(gotArgs) != 1 || gotArgs[0] != "b-1" {
		t.Fatalf("transport got (%q, %v)", gotHandler, gotArgs)
	}
}

func TestProxy_ReportsErrors(t *testing.T) {
	root, leaf := scopeChain()
	s := NewScope(action.New(), root)
	results := make(chan string, 4)
	s.Fallback(Proxy(DottedIDs,
		func(string, []any) (string, error) { return "", errors.New("boom") },
		func(s string) { results <- s }))
	if _, err := s.Fire(leaf, "mci.x", nil); err != nil {
		t.Fatalf("proxy claims matched ids: %v", err)
	}
	select {
	case r := <-results:
		if !strings.Contains(r, "boom") {
			t.Fatalf("result = %q, want the failure", r)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("proxy error never reported")
	}
}

func TestProxy_DeclinesWithoutTransport(t *testing.T) {
	root, leaf := scopeChain()
	s := NewScope(action.New(), root)
	// Nil match, nil call, and non-matching ids all decline.
	s.Fallback(Proxy(nil, nil, nil))
	if _, err := s.Fire(leaf, "mci.x", nil); err == nil {
		t.Fatal("proxy without transport must decline")
	}
	s2 := NewScope(action.New(), root)
	s2.Fallback(Proxy(func(string) bool { return false },
		func(string, []any) (string, error) { return "x", nil }, nil))
	if _, err := s2.Fire(leaf, "mci.x", nil); err == nil {
		t.Fatal("proxy with non-matching match must decline")
	}
}
