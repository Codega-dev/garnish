package wikipage

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
)

// A draft that nobody touches repaints nothing, whatever the width folds away in
// the toolbar, and with suggestions and comments beside the text.
func TestADraftGoesIdle(t *testing.T) {
	for _, w := range []int{860, 1180, 1600} {
		r := open(t, setup{srv: suggestOnAbout})
		r.w = w
		r.draft("d1")
		r.page("/about.md")
		r.until("the page to be editable", func() bool { return r.ed().Editable() })
		quiet, at := 0, core.FrameGeneration()
		r.until("twenty frames that change nothing", func() bool {
			if g := core.FrameGeneration(); g == at {
				quiet++
			} else {
				quiet, at = 0, g
			}
			return quiet >= 20
		})
	}
}
