package wikipage

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"example.com/garnish/app/omnifs"
	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

// errUploading is the editor's answer to an image: it is inserted when the wiki
// has stored it, and not before.
var errUploading = errors.New("the image is being stored, and appears when that is done")

// maxUpload is the largest image the plugin takes.
const maxUpload = 25 << 20

// imageStaging is where a plugin from before image links expects uploads, and
// clears them.
const imageStaging = ".wiki-images/uploads"

// picture is an image somebody pasted, dropped or picked, from then until it is
// in the page.
type picture struct {
	view *wikifs.View
	ed   *editors.Editor
	file string
	kind pictureKind
	data []byte
	// after is the block it goes after. instead, when not empty, is the address of
	// the images it takes the place of.
	after, instead string
	put            func(ref string) // inserts it in place of these, for a deck of slides
	failed         error            // why it could not be stored, until it is tried again
	// address is where a picture of another site is, which the server gets by itself,
	// and imported who waits for it. Such a picture has no data and no kind.
	address  string
	imported func(ref string, err error)
}

// pictureKind is one of the types the wiki takes.
type pictureKind struct{ ext, mediaType string }

var pictureKinds = map[string]pictureKind{
	"image/png":  {"png", "image/png"},
	"image/jpeg": {"jpg", "image/jpeg"},
	"image/gif":  {"gif", "image/gif"},
	"image/webp": {"webp", "image/webp"},
	"image/bmp":  {"bmp", "image/bmp"},
}

// kindOf tells what data is by its content, since a file's name can say anything
// and the server compares the two.
//
// **On an image the wiki does not take:** an error in words for the person.
func kindOf(data []byte, ext string) (pictureKind, error) {
	if len(data) > maxUpload {
		return pictureKind{}, errors.New("it is larger than 25 MB")
	}
	if k, ok := pictureKinds[http.DetectContentType(data)]; ok {
		return k, nil
	}
	if strings.TrimPrefix(strings.ToLower(ext), ".") == "svg" {
		return pictureKind{}, errors.New("the wiki takes no SVG pictures. Save it as a PNG and add that")
	}
	return pictureKind{}, errors.New("the wiki takes PNG, JPEG, GIF, WebP and BMP pictures, and this is none of them")
}

func imageTopic(file string) string { return "image:" + file }

// insertImage takes an image that was pasted, dropped or picked. It is stored
// first and then inserted, with the reference the wiki gave it, after the block
// the caret was in. An image kept inside the page as a data: address, and a
// missing one that is selected, become the stored one instead. What the wiki does
// not take is refused before anything is sent.
func (p *Page) insertImage(file string, ed *editors.Editor, data []byte, ext string) (string, error) {
	return p.takeImage(&picture{ed: ed, file: file, data: data, after: topBlock(ed), instead: p.replaced(file, ed, data)}, ext)
}

// takeImage stores pic, whose name ended in ext.
func (p *Page) takeImage(pic *picture, ext string) (string, error) {
	if !p.canEdit() {
		return "", errors.New("this page is read only")
	}
	kind, err := kindOf(pic.data, ext)
	if err != nil {
		p.opts.Notify.Error(imageTopic(pic.file), "The picture was not added: "+err.Error()+".")
		return "", err
	}
	pic.view, pic.kind = p.view, kind
	p.pictures = append(p.pictures, pic)
	p.sendPictures()
	return "", errUploading
}

// importer has the server store the pictures of other sites that a paste brings.
type importer struct {
	p    *Page
	file string
	ed   *editors.Editor
}

// ImportImage implements editors.ImageImporter. A picture that cannot be had is left
// out of the page: at its own address it shows to whoever may see that site, for as
// long as it is there.
func (i importer) ImportImage(src string, done func(url string, err error)) {
	p := i.p
	if !p.canEdit() {
		done("", errors.New("this page is read only"))
		return
	}
	p.pictures = append(p.pictures, &picture{view: p.view, ed: i.ed, file: i.file, address: src, imported: done})
	p.sendPictures()
}

// pictureImported answers whoever asked for a picture of another site. What was left
// out is told once for all pictures of a paste.
func (p *Page) pictureImported(pic *picture, ref string, err error) {
	p.dropPictures(func(o *picture) bool { return o == pic })
	pic.imported(ref, err)
	if err != nil {
		p.leftOut = append(p.leftOut, leftOut{pic.address, err})
	}
	if slices.ContainsFunc(p.pictures, func(o *picture) bool { return o.address != "" && o.file == pic.file }) {
		return
	}
	topic := imageTopic(pic.file)
	p.opts.Notify.Clear(topic)
	if left := p.leftOut; len(left) > 0 {
		p.leftOut = nil
		p.opts.Notify.Error(topic, leftOutText(left))
	} else {
		p.opts.Notify.Success(topic, "Added the pictures")
	}
	p.sync()
}

type leftOut struct {
	address string
	err     error
}

func leftOutText(left []leftOut) string {
	from := "another site"
	if u, err := url.Parse(left[0].address); err == nil && u.Host != "" {
		from = u.Host
	}
	why := strings.TrimPrefix(plain(left[0].err), "wiki: ")
	if errors.Is(left[0].err, wikifs.ErrNoImageLinks) {
		why = "this wiki does not get pictures from other sites"
	}
	if len(left) == 1 {
		return "A picture from " + from + " was left out: " + why + ". Copy the picture itself and paste it here."
	}
	return itoa(len(left)) + " pictures were left out. The one from " + from + ": " + why + ". Copy each picture itself and paste it here."
}

// replaced is the address of the image that data takes the place of, "" for none.
func (p *Page) replaced(file string, ed *editors.Editor, data []byte) string {
	if u := inlineImage(ed, data); u != "" {
		return u
	}
	if e, ok := editors.FindNode(ed.Doc, ed.SelectedEmbedID()).(*editors.EmbedNode); ok && e.Kind() == "image" {
		if u, _ := e.Attr("url").(string); p.docs.ImageMissing(file, u) {
			return u
		}
	}
	return ""
}

// open reports whether the page the picture is for is still open as it was.
func (pic *picture) open(p *Page) bool {
	return p.view == pic.view && p.docs.EditorAt(pic.file) == pic.ed
}

// sendPictures stores the next picture. They go one at a time, so that several
// dropped at once stand in the page in their order and do not race for a name.
func (p *Page) sendPictures() {
	p.pictures = slices.DeleteFunc(p.pictures, func(pic *picture) bool { return !pic.open(p) })
	if p.sending != nil {
		return
	}
	i := slices.IndexFunc(p.pictures, func(pic *picture) bool { return pic.failed == nil })
	if i < 0 {
		return
	}
	pic, store := p.pictures[i], p.store
	p.sending = pic
	if pic.address != "" {
		p.opts.Notify.Progress(imageTopic(pic.file), "Getting the pictures…")
		pic.view.ImportImage(pic.file, "images/"+pictureName(pic.file), pic.address, func(ref string, err error) {
			if p.sending == pic {
				p.sending = nil
				if pic.open(p) {
					p.pictureImported(pic, ref, imageRefused(err, "the page is not in this draft any more"))
				}
				p.sendPictures()
			}
		})
		return
	}
	p.opts.Notify.Progress(imageTopic(pic.file), "Storing the image…")
	name := "images/" + pictureName(pic.file) + "." + pic.kind.ext
	end := func(ref string, err error) {
		if p.sending == pic { // else the draft or the server changed
			p.sending = nil
			p.pictureSent(pic, ref, err)
			p.sendPictures()
		}
	}
	pic.view.AddImage(pic.file, name, pic.kind.mediaType, pic.data, func(ref string, err error) {
		if !errors.Is(err, wikifs.ErrNoImageLinks) {
			end(ref, imageRefused(err, "the page is not in this draft any more"))
			return
		}
		p.addImageByFiles(pic, store, name, err, end)
	})
}

// addImageByFiles stores a picture as a plugin from before image links has it: as
// a file of the person's own in the Files store, which takes a grant there.
func (p *Page) addImageByFiles(pic *picture, store *omnifs.UploadsFS, name string, noLinks error, end func(string, error)) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		id, err := store.UploadToFolder(ctx, imageStaging, path.Base(name), pic.kind.mediaType, pic.data)
		p.post(func() {
			switch {
			case err != nil && errors.Is(noLinks, wikifs.ErrNotServed):
				end("", noLinks) // the wiki is not there at all
			case err != nil:
				var at *url.Error
				if errors.As(err, &at) {
					err = at.Err // the rest of it is a link to the storage
				}
				end("", err)
			default:
				pic.view.StoreImage(pic.file, name, id, func(ref string, err error) {
					end(ref, imageRefused(err, "the server stores images only for pages that are already published"))
				})
			}
		})
	}()
}

// pictureSent inserts a picture that is stored. One that is not stays with the
// page, whose notice offers to try again; nothing is inserted for it.
func (p *Page) pictureSent(pic *picture, ref string, err error) {
	topic := imageTopic(pic.file)
	p.opts.Notify.Clear(topic)
	if !pic.open(p) {
		return
	}
	if err != nil {
		pic.failed = err
		if p.active != pic.file || p.problems[pic.file] != nil {
			p.opts.Notify.Error(topic, "The picture was not added: "+plain(err)+".")
		}
		p.sync()
		return
	}
	p.dropPictures(func(o *picture) bool { return o == pic })
	if err := p.docs.CacheImage(pic.file, ref, pic.data); err != nil {
		p.opts.Notify.Warning(topic, "The image is stored, but it cannot be shown here: "+err.Error())
	} else {
		p.opts.Notify.Success(topic, "Added the image")
	}
	replace := pic.ed.ReplaceImageAddress
	if strings.HasPrefix(pic.instead, "data:") {
		replace = pic.ed.SettleImageAddress // it came with a paste, and undoing takes it out
	}
	if pic.put != nil {
		pic.put(ref)
	} else if pic.instead == "" || replace(pic.instead, ref) == 0 {
		now := insertAfter(pic.ed, pic.after, ref)
		for _, o := range p.pictures {
			if o.ed == pic.ed && o.after == pic.after {
				o.after = now
			}
		}
	}
	p.sync()
}

func (p *Page) dropPictures(which func(*picture) bool) {
	p.pictures = slices.DeleteFunc(p.pictures, which)
}

// pictureNotice is about the pictures of the page in front that could not be
// stored, nil when there are none.
func (p *Page) pictureNotice() *notice {
	var left []*picture
	for _, pic := range p.pictures {
		if pic.file == p.active && pic.failed != nil && pic.open(p) {
			left = append(left, pic)
		}
	}
	if len(left) == 0 {
		return nil
	}
	text, it, drop := "The picture was not added: ", "It is", "Leave it out"
	if len(left) > 1 {
		text, it, drop = itoa(len(left))+" pictures were not added: ", "They are", "Leave them out"
	}
	return &notice{severity: inputs.NoticeError, text: text + plain(left[0].failed) + ". " + it + " kept while this page is open.",
		actions: []noticeAction{{"Try again", func() {
			for _, pic := range left {
				pic.failed = nil
			}
			p.sendPictures()
			p.sync()
		}}, {drop, func() {
			p.dropPictures(func(pic *picture) bool { return slices.Contains(left, pic) })
			p.sync()
		}}}}
}

// pictureName is what the images of a page are called, without an extension: after
// the page. The plugin numbers a name that is taken.
func pictureName(file string) string {
	if !isFolderPage(file) {
		return strings.TrimSuffix(path.Base(file), wikifs.Ext(file))
	}
	if dir := path.Base(path.Dir(file)); dir != "/" {
		return dir
	}
	return "home"
}

func imageRefused(err error, notFound string) error {
	var pe *wikifs.PluginError
	if errors.As(err, &pe) && pe.Code == "NOT_FOUND" {
		return told{notFound, err}
	}
	return err
}

// topBlock is the block of the document the caret is in, "" when there is none.
func topBlock(ed *editors.Editor) string {
	for _, b := range ed.Doc.Children() {
		if editors.FindNode(b, ed.Selection.Focus.NodeID) != nil {
			return b.NodeID()
		}
	}
	return ""
}

// inlineImage is the data: address of an image of the document that holds
// exactly data, "" when none does.
func inlineImage(ed *editors.Editor, data []byte) string {
	for _, u := range ed.ImageAddresses() {
		if strings.HasPrefix(u, "data:") && dataURL(u) == string(data) {
			return u
		}
	}
	return ""
}

// insertAfter inserts an image after the block it was meant for, and leaves the
// caret where the person has put it since. It answers the image's block.
func insertAfter(ed *editors.Editor, block, ref string) string {
	here := ed.Selection
	moved := topBlock(ed) != block
	if b := editors.FindNode(ed.Doc, block); b != nil && moved {
		at := editors.Position{NodeID: block}
		if leaves := editors.LeavesInOrder(b); len(leaves) > 0 {
			at.NodeID = leaves[0].NodeID()
		}
		ed.Selection = editors.Range{Anchor: at, Focus: at}
	}
	ed.InsertImageBlock(ref, "")
	now := topBlock(ed)
	if moved && editors.FindNode(ed.Doc, here.Focus.NodeID) != nil {
		ed.Selection = here
	}
	return now
}
