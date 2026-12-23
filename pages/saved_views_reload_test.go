package pages

import (
	"strings"
	"testing"

	"example.com/garnish/app/appsettings"
	"github.com/ricochet2200/glimmer/core"
)

// TestSavedViewsReloadsAfterSignIn: a page that first appears with no key
// shows the sign-in line; saving a key loads the list without the page being
// shown again, and a later appearance does not start another load.
func TestSavedViewsReloadsAfterSignIn(t *testing.T) {
	gql := newFakeGQL(t, func(gqlReq) string { return `{"data":{"savedViews":[]}}` })
	seedTestSettings(t, appsettings.Settings{ServerURL: gql.srv.URL + "/query"})
	p := unmountAtEnd(t, NewSavedViewsPage())
	p.endpoint = func() (string, string) {
		return gql.srv.URL, appsettings.Load().DataToken()
	}
	p.async = func(f func()) { f() }
	p.post = func(f func()) { f() }
	p.watch = false

	core.FireAppear(p)
	if p.loaded {
		t.Fatal("a load with no key marked the page loaded")
	}
	if p.empty == nil || !p.empty.Base().IsVisible() || !strings.Contains(p.empty.Text, "Sign in") {
		t.Fatal("no-key appearance did not show the sign-in line")
	}
	if gql.count() != 0 {
		t.Fatalf("no-key appearance fetched %d requests, want 0", gql.count())
	}

	if err := appsettings.Save(appsettings.Settings{
		ServerURL: gql.srv.URL + "/query",
		APIKey:    "viewer-token",
	}); err != nil {
		t.Fatal(err)
	}
	if p.src == nil {
		t.Fatal("saving a key did not load the list without another appearance")
	}
	pageOnceSrc(t, p)
	if _, ok := gql.find("savedViews"); !ok {
		t.Fatal("the post-sign-in load did not query savedViews")
	}

	src := p.src
	n := gql.count()
	core.FireAppear(p)
	if p.src != src {
		t.Error("a later appearance started another load after a successful one")
	}
	if gql.count() != n {
		t.Errorf("a later appearance fetched again: %d requests, want %d", gql.count(), n)
	}
}
