package wikipage

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"slices"
	"strings"
	"testing"

	"example.com/garnish/app/notify"
	"example.com/garnish/internal/wikifake"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
)

// pngOf is a picture unlike that of any other shade.
func pngOf(t *testing.T, shade uint8) []byte {
	t.Helper()
	m := image.NewRGBA(image.Rect(0, 0, 4, 4))
	m.Set(1, 1, color.RGBA{shade, 0, 0, 255})
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func images(ed *editors.Editor) []string {
	var out []string
	for _, l := range editors.LeavesInOrder(ed.Doc) {
		if e, ok := l.(*editors.EmbedNode); ok && e.Kind() == "image" {
			u, _ := e.Attr("url").(string)
			out = append(out, u)
		}
	}
	return out
}

// about opens the About page of the draft d1.
func about(t *testing.T, srv func(*wikifake.Server)) *rig {
	t.Helper()
	r := open(t, setup{srv: srv})
	r.draft("d1")
	r.page("/about.md")
	return r
}

// A pasted image is sent by link and stored first, and then inserted with the name
// the wiki gave it. The links go without a credential and are told to nobody.
func TestPastingAnImage(t *testing.T) {
	data := pngOf(t, 1)
	r := about(t, func(s *wikifake.Server) { s.Images["images/about.png"] = pngOf(t, 2) })
	ed := r.ed()
	_, _ = ed.OnInsertImage(data, "png")
	if len(images(ed)) != 0 || r.note("image:/about.md").Kind != notify.Progress {
		t.Fatal("inserted before it was stored")
	}
	r.until("the image", func() bool { return len(images(ed)) == 1 })
	if got := images(ed)[0]; got != "images/about_1.png" {
		t.Errorf("reference = %q, want the one the wiki answered", got)
	}
	if r.note("image:/about.md").Kind != notify.Success || r.notice() != "" {
		t.Errorf("note = %+v, notice %q", r.note("image:/about.md"), r.notice())
	}
	if ed.Flavor.(editors.MarkdownFlavor).OnLoadImage("images/about_1.png") == nil {
		t.Error("the new image does not show")
	}
	r.srv.With(func() {
		if !bytes.Equal(r.srv.Images["images/about_1.png"], data) {
			t.Error("the wiki holds other bytes")
		}
	})
	if n := len(r.srv.Requests("query")); n != 0 {
		t.Errorf("%d calls to the Files store, which a wiki role has no grant for", n)
	}
	puts := r.srv.Requests("link.put")
	if len(puts) != 1 || puts[0].Header.Get("Authorization") != "" || puts[0].Header.Get("Cookie") != "" {
		t.Errorf("sent %+v", puts)
	}
}

// What the wiki does not take is refused in words, before anything is sent. What
// the file is called does not matter: it is stored as what it is.
func TestPicturesTheWikiDoesNotTake(t *testing.T) {
	r := about(t, nil)
	b := r.ed().Bounds()
	drop := func(name string, data []byte) {
		r.in.X, r.in.Y = b.X+b.W/2, b.Y+b.H/2
		r.in.Drops = []core.DroppedFile{{Name: name, Data: data}}
		r.frame()
	}
	for name, tc := range map[string]struct {
		data []byte
		want string
	}{
		"plan.svg":  {[]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>1</script></svg>`), "no SVG"},
		"big.png":   {append(pngOf(t, 1), make([]byte, maxUpload)...), "larger than 25 MB"},
		"x.avif":    {[]byte("....ftypavif"), "PNG, JPEG, GIF, WebP and BMP"},
		"text.jpeg": {[]byte("not a picture"), "PNG, JPEG, GIF, WebP and BMP"},
	} {
		r.notes = nil
		drop(name, tc.data)
		if n := r.note("image:/about.md"); n.Kind != notify.Error || !strings.Contains(n.Text, tc.want) {
			t.Errorf("%s: said %+v, want %q", name, n, tc.want)
		}
	}
	if n := len(r.srv.Requests("image.upload")); n != 0 || len(images(r.ed())) != 0 || r.notice() != "" {
		t.Errorf("%d uploads asked for, images %q, notice %q", n, images(r.ed()), r.notice())
	}
	drop("really-a-png.JPG", pngOf(t, 1))
	r.until("the image", func() bool { return slices.Equal(images(r.ed()), []string{"images/about.png"}) })
}

// Several pictures dropped at once stand in the page in their order.
func TestSeveralPictures(t *testing.T) {
	r := about(t, nil)
	var files []core.DroppedFile
	for i := range 3 {
		files = append(files, core.DroppedFile{Name: "p.png", Data: pngOf(t, uint8(i+1))})
	}
	b := r.ed().Bounds()
	r.in.X, r.in.Y, r.in.Drops = b.X+b.W/2, b.Y+b.H/2, files
	r.until("the images", func() bool { return len(images(r.ed())) == 3 })
	for i, ref := range images(r.ed()) {
		r.srv.With(func() {
			if !bytes.Equal(r.srv.Images[ref], files[i].Data) {
				t.Errorf("place %d has %s, which is another picture", i, ref)
			}
		})
	}
}

// A picture that could not be stored is kept, and inserted when it is tried again.
func TestAPictureThatCouldNotBeStored(t *testing.T) {
	r := about(t, nil)
	stop := r.refuse("image.save", http.StatusBadGateway, "", "no room")
	_, _ = r.ed().OnInsertImage(pngOf(t, 1), "png")
	_, _ = r.ed().OnInsertImage(pngOf(t, 2), "png")
	r.until("the word about it", func() bool { return strings.HasPrefix(r.notice(), "2 pictures were not added") })
	contains(t, "notice", r.notice(), "no room", "kept")
	if len(images(r.ed())) != 0 || r.ed().IsDirty() {
		t.Error("something was inserted for a picture that is not stored")
	}
	r.page("/guides/setup.md")
	if n := r.notice(); n != "" {
		t.Errorf("another page says %q", n)
	}
	r.page("/about.md")
	r.action("Try again")
	r.until("the same word", func() bool { return strings.HasPrefix(r.notice(), "2 pictures were not added") })
	stop()
	r.action("Try again")
	r.until("the images", func() bool { return len(images(r.ed())) == 2 && r.notice() == "" })

	defer r.refuse("image.upload", http.StatusBadGateway, "", "no room")()
	_, _ = r.ed().OnInsertImage(pngOf(t, 3), "png")
	r.until("the word about it", func() bool { return strings.HasPrefix(r.notice(), "The picture was not added") })
	r.action("Leave it out")
	if r.notice() != "" || len(r.p.pictures) != 0 {
		t.Errorf("notice %q, %d kept", r.notice(), len(r.p.pictures))
	}
}

// The plugin forgets uploads when it restarts, and a link can be over: the picture
// is sent once more, and not for ever.
func TestAnUploadIsSentOnceMore(t *testing.T) {
	r := about(t, nil)
	forget := 1
	r.srv.With(func() {
		r.srv.Hold = func(op string, _ map[string]any) {
			if op == "image.upload" && forget > 0 {
				forget--
				r.srv.With(func() { r.srv.DeadLinks = 1 })
			}
		}
	})
	_, _ = r.ed().OnInsertImage(pngOf(t, 1), "png")
	r.until("the image", func() bool { return len(images(r.ed())) == 1 })
	if n := len(r.srv.Requests("image.upload")); n != 2 {
		t.Errorf("asked for %d links, want 2", n)
	}
	r.srv.With(func() {
		r.srv.Hold = nil
		r.srv.Answer = func(op string, _ map[string]any) (int, any, bool) {
			return http.StatusBadGateway, map[string]string{"code": "NOT_ALLOWED", "message": "too old"}, op == "image.save"
		}
	})
	_, _ = r.ed().OnInsertImage(pngOf(t, 2), "png")
	r.until("the word about it", func() bool { return strings.Contains(r.notice(), "too old") })
	if n := len(r.srv.Requests("image.upload")); n != 4 {
		t.Errorf("asked for %d links in all, want 4", n)
	}
}

// A plugin from before links: the picture goes through the Files store, and those
// without a grant there are told so.
func TestPicturesOnAnOlderPlugin(t *testing.T) {
	r := about(t, func(s *wikifake.Server) { s.OldImages = true })
	data := pngOf(t, 1)
	for i := range 2 {
		_, _ = r.ed().OnInsertImage(append(slices.Clone(data), byte(i)), "png")
	}
	r.until("the images", func() bool { return len(images(r.ed())) == 2 })
	if len(r.srv.Requests("link.put")) != 0 || r.srv.Requests("image.save")[0].Body["file_id"] == nil {
		t.Error("it did not go the old way")
	}
	// Several share one staging folder.
	made := 0
	for _, q := range r.srv.Requests("query") {
		if s, _ := q.Body["query"].(string); strings.Contains(s, "createFolders") {
			made++
		}
	}
	if made != 2 {
		t.Errorf("%d folders made, want .wiki-images and uploads once", made)
	}
	// The wiki does not run at all: that is what is said, not what Files answers.
	defer r.refuse("image.upload", http.StatusServiceUnavailable, "", "plugin router: no handler registered")()
	r.srv.With(func() { r.srv.OldImages = false })
	_, _ = r.ed().OnInsertImage(pngOf(t, 9), "png")
	r.until("the word about it", func() bool { return strings.Contains(r.notice(), "the wiki is not running on the server") })
}

// An image kept inside the page, and a missing one that is selected, are replaced
// by the stored one, not joined by it.
func TestAPictureInPlaceOfAnother(t *testing.T) {
	data := pngOf(t, 1)
	r := about(t, func(s *wikifake.Server) {
		s.Pages["d1"]["about.md"] = doc("About us", "Who we are.\n\n![Us](images/gone.png)")
	})
	r.until("the image to be found missing", func() bool { return r.p.docs.ImageMissing("/about.md", "images/gone.png") })
	ed := r.ed()
	for _, l := range editors.LeavesInOrder(ed.Doc) {
		if e, ok := l.(*editors.EmbedNode); ok {
			ed.SelectEmbed(e.NodeID()) // as a click on it does
		}
	}
	_, _ = ed.OnInsertImage(data, "png")
	r.until("the missing one to be replaced", func() bool { return slices.Equal(images(ed), []string{"images/about.png"}) })
	ed.InsertImageBlock(dataURLOf(data), "")
	_, _ = ed.OnInsertImage(data, "png")
	r.until("the inline one to be replaced", func() bool { return slices.Equal(images(ed), []string{"images/about.png", "images/about.png"}) })
}

func dataURLOf(b []byte) string { return "data:image/png;base64," + b64(b) }
