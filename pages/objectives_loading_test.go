package pages

import (
	"context"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// TestObjectivesShowsLoadingUntilFirstLoadFinishes holds the fake server's
// reply so the first load stays in flight, and checks the declared loading
// state is the only state shown. Releasing a reply hides the loading state:
// a successful reply stamps the cards, an empty one shows the empty state,
// and a failed one shows the error state.
func TestObjectivesShowsLoadingUntilFirstLoadFinishes(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	cases := []struct {
		name      string
		reply     string
		wantCards int
		wantEmpty bool
		wantErr   bool
	}{
		{name: "success", reply: objectivesRows(0, 2), wantCards: 2},
		{name: "empty", reply: objectivesRows(0, 0), wantEmpty: true},
		{name: "failure", reply: `{"errors":[{"message":"boom"}]}`, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			started := make(chan struct{}, 1)
			releaseCh := make(chan struct{})
			var releaseOnce sync.Once
			release := func() { releaseOnce.Do(func() { close(releaseCh) }) }
			gql := newFakeGQL(t, func(gqlReq) string {
				select {
				case started <- struct{}{}:
				default:
				}
				<-releaseCh
				return tc.reply
			})
			t.Cleanup(release)

			seedTestSettings(t, appsettings.Settings{ServerURL: gql.srv.URL + "/query", APIKey: "viewer-token"})
			page := unmountAtEnd(t, NewObjectives())
			page.watch = func(context.Context, *gqlsource.Source) {}

			loading, _ := core.FindByID(page, "ObjectivesLoading").(*inputs.Card)
			empty, _ := core.FindByID(page, "ObjectivesEmpty").(*inputs.Card)
			errBox, _ := core.FindByID(page, "ObjectivesError").(*inputs.Container)
			host := page.cardsHost()
			if loading == nil || empty == nil || errBox == nil || host == nil {
				t.Fatal("loading state, empty state, error state or card host missing from Build")
			}

			requireOnlyLoading := func(stage string) {
				t.Helper()
				if !loading.IsVisible() {
					t.Errorf("%s: loading state hidden", stage)
				}
				if empty.IsVisible() {
					t.Errorf("%s: empty state visible", stage)
				}
				if errBox.IsVisible() {
					t.Errorf("%s: error state visible", stage)
				}
				if host.IsVisible() {
					t.Errorf("%s: card host visible", stage)
				}
			}
			requireOnlyLoading("before the first load")

			core.FireAppear(page)
			deadline := time.Now().Add(10 * time.Second)
			arrived := false
			for !arrived {
				select {
				case <-started:
					arrived = true
				default:
					if time.Now().After(deadline) {
						t.Fatal("the held first load never reached the server")
					}
					host.Update()
					time.Sleep(2 * time.Millisecond)
				}
			}
			requireOnlyLoading("while the first load is held")

			viewport := render.Rect{X: 0, Y: 0, W: 800, H: 600}
			page.Measure(render.Constraints{MaxW: viewport.W, MaxH: viewport.H})
			page.Layout(viewport)
			if page.Bounds().IsEmpty() {
				t.Fatal("page has no area while the first load is held")
			}
			if got := distinctColorsIn(page, viewport, page.Bounds()); got < 4 {
				t.Errorf("page painted only %d distinct colours while loading, want at least 4", got)
			}

			release()
			switch {
			case tc.wantErr:
				objectivesPump(t, page, "the error state", errBox.IsVisible)
				if loading.IsVisible() {
					t.Error("loading state visible after a failed load")
				}
				if empty.IsVisible() {
					t.Error("empty state visible after a failed load")
				}
				if host.IsVisible() {
					t.Error("card host visible after a failed load")
				}
			case tc.wantEmpty:
				objectivesPump(t, page, "the empty state", empty.IsVisible)
				if loading.IsVisible() {
					t.Error("loading state visible after an empty load")
				}
				if errBox.IsVisible() {
					t.Error("error state visible after an empty load")
				}
				if host.IsVisible() {
					t.Error("card host visible after an empty load")
				}
			default:
				objectivesPump(t, page, "two stamped cards", func() bool { return len(host.Children()) == tc.wantCards })
				if loading.IsVisible() {
					t.Error("loading state visible after a successful load")
				}
				if empty.IsVisible() {
					t.Error("empty state visible after a successful load with rows")
				}
				if errBox.IsVisible() {
					t.Error("error state visible after a successful load")
				}
				if !host.IsVisible() {
					t.Error("card host hidden after a successful load")
				}
			}
		})
	}
}
