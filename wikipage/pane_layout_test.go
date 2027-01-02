package wikipage

import "testing"

// A place that covers the documents, such as the list of drafts, leaves them without
// room: they are not wrapped anew in every frame behind it.
func TestCoveredDocumentsRest(t *testing.T) {
	r := open(t, setup{})
	r.p.showDrafts(true)
	r.until("the drafts", func() bool { return r.p.DraftsShown() })
	r.frame()
	if b := r.p.docs.Bounds(); b.W != 0 || b.H != 0 {
		t.Errorf("the documents have %v behind the list", b)
	}
	r.w = 390
	r.frame()
	r.frame()
	if !r.p.docs.Narrow() {
		t.Error("behind the list the page does not know that it is narrow")
	}
}
