package pages

import (
	"reflect"
	"testing"

	"github.com/ricochet2200/glimmer/core"
)

// A chat message's wiki page link opens the page through its app URL; a
// non-wiki custom scheme and an app URL send nothing through chatOpenApp.
func TestFollowChatLinkSendsWikiLinksToWikiRoute(t *testing.T) {
	var opened []string
	old := chatOpenApp
	chatOpenApp = func(url string) error {
		opened = append(opened, url)
		return nil
	}
	t.Cleanup(func() { chatOpenApp = old })

	followChatLink(core.ClassifyLink("/setup/install#steps"))
	followChatLink(core.ClassifyLink("git://repo/x"))
	followChatLink(core.ClassifyLink("#/tickets/1"))

	want := []string{"#/wiki/setup/install#steps"}
	if !reflect.DeepEqual(opened, want) {
		t.Fatalf("opened %v, want %v", opened, want)
	}
}
