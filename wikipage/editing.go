package wikipage

import (
	"context"
	"encoding/json"
	"errors"
	"mime"
	"path"
	"strings"
	"time"

	"example.com/garnish/app/wikifs"
	"example.com/garnish/docpage"
	"github.com/ricochet2200/glimmer/clipboard"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

// configureEditor sets up the editor of a page before its text is parsed: its
// settings block, links, checks and images.
func (p *Page) configureEditor(m docpage.MarkdownSetup) {
	file := m.Path
	m.Flavor.FrontMatter = true
	m.Flavor.Links = linker{p, file}
	// conformance:ignore hand-wiring -- the editor belongs to docpage, whose glimmer file cannot name this page
	m.Editor.SubscribeLinkActivated(func(t core.LinkTarget) { p.followLink(file, t) })
	m.Editor.AddValidator(p.checker(file, *m.Flavor))
	m.Editor.OnClipboardImage = clipboard.GetClipboardImage
	m.Editor.OnInsertImage = func(data []byte, ext string) (string, error) { return p.insertImage(file, m.Editor, data, ext) }
	m.Editor.ImageDialogHost = imageHost{p, file}
	if !p.canEdit() {
		return // a reader sees the page, not its settings
	}
	p.metas[file] = m.Meta
	m.Meta.SetTitle("Page settings")
	where := "page"
	if isFolderPage(file) {
		where = "folder"
	}
	m.Meta.SetContext(where)
	m.Meta.SetVisible(true)
	p.setSchema(m.Meta)
}

// loadSchema reads the settings the wiki acts on, once for a server.
func (p *Page) loadSchema() {
	w := p.wiki
	w.MetaSchema(func(raw json.RawMessage, err error) {
		if p.wiki != w || err != nil {
			return // the panel shows the settings as YAML
		}
		schema, err := editors.ParseMetaSchema(raw)
		if err != nil {
			p.opts.Notify.Warning("wiki-schema", "The form for page settings is not available: "+err.Error())
			return
		}
		var use struct {
			Groups []string `json:"groups_in_use"`
		}
		_ = json.Unmarshal(raw, &use) // the same bytes were just read
		p.schema, p.groups = &schema, use.Groups
		for _, m := range p.metas {
			p.setSchema(m)
		}
		p.bar.follow(p.docs.EditorAt(p.active), p.schema)
	})
}

func (p *Page) setSchema(m *editors.MetaPanel) {
	if p.schema == nil {
		return
	}
	m.SetSchema(*p.schema)
	m.SetGroupsInUse(p.groups...)
}

// checker has the server check a page as it is typed. It is off outside a draft
// the person may edit.
func (p *Page) checker(file string, fl editors.MarkdownFlavor) editors.Validator {
	view := p.view
	check := editors.HostValidator(func(ctx context.Context, req editors.HostRequest) ([]editors.HostDiagnostic, error) {
		found, err := view.Validate(ctx, file, req.Source)
		if err != nil {
			return nil, errors.New(plain(err))
		}
		return hostDiagnostics(found), nil
	}, editors.HostValidatorOptions{Flavor: fl, Source: "wiki"})
	return func(ctx context.Context, doc editors.Node) []editors.Diagnostic {
		// A context that cannot end is ValidateNow, on the UI goroutine: it must
		// not wait for a server. The edit it follows is checked on its own.
		if !p.checks.Load() || ctx.Done() == nil {
			return nil
		}
		return check(ctx, doc)
	}
}

// hostDiagnostics puts the plugin's findings in the editor's shape.
func hostDiagnostics(found []wikifs.Finding) []editors.HostDiagnostic {
	out := make([]editors.HostDiagnostic, 0, len(found))
	for _, f := range found {
		d := editors.HostDiagnostic{Message: f.Message, Anchor: editors.HostAnchor{Key: f.Anchor.Key, Target: f.Anchor.Target, Occurrence: f.Anchor.Occurrence}}
		if d.Severity.UnmarshalText([]byte(f.Severity)) != nil {
			d.Severity = editors.SeverityWarning
		}
		if d.Anchor.Kind.UnmarshalText([]byte(f.Anchor.Kind)) != nil {
			d.Anchor.Kind = editors.HostAnchorFile
		}
		for _, x := range f.Fixes {
			d.Fixes = append(d.Fixes, editors.HostFix{Label: x.Label, Replace: x.Replace})
		}
		out = append(out, d)
	}
	return out
}

// errUploading is the editor's answer to an image: it is inserted when the wiki
// has stored it, and not before.
var errUploading = errors.New("the image is being stored, and appears when that is done")

// maxUpload is the largest image the plugin takes.
const maxUpload = 25 << 20

// imageStaging is where the plugin expects uploads, and clears them.
const imageStaging = ".wiki-images/uploads"

// insertImage stores an image that was pasted, dropped or picked, and then
// inserts it with the reference the wiki gave it, after the block the caret was
// in. When storing fails nothing is inserted. An image kept inside the page as
// a data: address becomes the stored one instead.
func (p *Page) insertImage(file string, ed *editors.Editor, data []byte, ext string) (string, error) {
	fail := func(text string) {
		p.opts.Notify.Error("image:"+file, "The image was not added: "+text)
	}
	if !p.canEdit() {
		return "", errors.New("this page is read only")
	}
	if len(data) > maxUpload {
		fail("it is larger than 25 MB")
		return "", errors.New("the image is larger than 25 MB")
	}
	ext = strings.TrimPrefix(strings.ToLower(ext), ".")
	stem := strings.TrimSuffix(path.Base(file), ".md")
	if isFolderPage(file) {
		if stem = path.Base(path.Dir(file)); stem == "/" {
			stem = "home"
		}
	}
	name := stem + "." + ext
	view, store := p.view, p.store
	block := topBlock(ed)
	inline := inlineImage(ed, data)
	p.opts.Notify.Progress("image:"+file, "Storing the image…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		id, err := store.UploadToFolder(ctx, imageStaging, name, mime.TypeByExtension("."+ext), data)
		p.post(func() {
			if p.view != view || p.docs.EditorAt(file) != ed {
				p.opts.Notify.Clear("image:" + file)
				return
			}
			if err != nil {
				fail(err.Error())
				return
			}
			view.StoreImage(file, "images/"+name, id, func(ref string, err error) {
				if p.view != view || p.docs.EditorAt(file) != ed {
					p.opts.Notify.Clear("image:" + file)
					return
				}
				if err != nil {
					fail(imageRefused(err))
					return
				}
				if err := p.docs.CacheImage(file, ref, data); err != nil {
					p.opts.Notify.Warning("image:"+file, "The image is stored, but it cannot be shown here: "+err.Error())
				} else {
					p.opts.Notify.Success("image:"+file, "Added the image")
				}
				if inline != "" && ed.ReplaceImageAddress(inline, ref) > 0 {
					return
				}
				insertAfter(ed, block, ref)
			})
		})
	}()
	return "", errUploading
}

func imageRefused(err error) string {
	var pe *wikifs.PluginError
	if errors.As(err, &pe) && pe.Code == "NOT_FOUND" {
		return "the server stores images only for pages that are already published"
	}
	return plain(err)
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
	for _, leaf := range editors.LeavesInOrder(ed.Doc) {
		if u, _ := leaf.Attr("url").(string); strings.HasPrefix(u, "data:") && dataURL(u) == string(data) {
			return u
		}
	}
	return ""
}

// insertAfter inserts an image after the block it was meant for, and leaves the
// caret where the person has put it since.
func insertAfter(ed *editors.Editor, block, ref string) {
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
	if moved && editors.FindNode(ed.Doc, here.Focus.NodeID) != nil {
		ed.Selection = here
	}
}

// imageHost answers the image dialog of the page at path.
type imageHost struct {
	p    *Page
	path string
}

var _ editors.ImageDialogHost = imageHost{}

// ImageFolders implements editors.ImageDialogHost.
func (h imageHost) ImageFolders() []editors.ImageFolder {
	return []editors.ImageFolder{{Label: "This page", Prefix: "images/"}, {Label: "Shared", Prefix: "/images/"}}
}

// ImageRenamable implements editors.ImageDialogHost: the wiki has stored an
// image by the time it is in the page.
func (h imageHost) ImageRenamable(string) bool { return false }

// ImageMissing implements editors.ImageDialogHost.
func (h imageHost) ImageMissing(url string) bool { return h.p.docs.ImageMissing(h.path, url) }

// openNew asks for the title of a new page in folder.
func (p *Page) openNew(folder, title string, asFolder bool) {
	if !p.canEdit() {
		p.openEdit()
		return
	}
	p.creates = folder
	where := "It goes at the top level."
	if folder != "/" {
		where = "It goes in “" + p.folderTitle(folder) + "”."
	}
	p.label("wiki-new-where", where)
	p.label("wiki-new-error", "")
	in := p.input("wiki-new-title")
	in.SetText(title)
	p.lookup("wiki-new-folder").(*inputs.Checkbox).SetChecked(asFolder)
	p.dialog("wiki-new-dialog").OpenIn(p)
	p.focus(in)
}

func (p *Page) folderTitle(folder string) string {
	if own, ok := p.wiki.FolderPageAt(folder, p.ref); ok {
		return p.PageTitle(own)
	}
	return path.Base(folder)
}

func (p *Page) closeNew() { p.dialog("wiki-new-dialog").Close() }

// createPage writes the new page, with its title, at the path the server gives
// that title, and opens it.
func (p *Page) createPage() {
	title := strings.TrimSpace(p.input("wiki-new-title").Text())
	if title == "" {
		p.label("wiki-new-error", "A page needs a title.")
		return
	}
	asFolder := p.lookup("wiki-new-folder").(*inputs.Checkbox).Checked()
	view, ok := p.view, p.button("wiki-new-ok")
	ok.SetEnabled(false)
	end := func(err error) bool {
		if p.view != view {
			ok.SetEnabled(true)
			return false
		}
		if err != nil {
			ok.SetEnabled(true)
			p.label("wiki-new-error", "The page was not created: "+plain(err))
			return false
		}
		return true
	}
	p.wiki.NewPagePath(p.ref, p.creates, title, asFolder, func(file string, err error) {
		if !end(err) {
			return
		}
		view.WriteFile(file, []byte("---\ntitle: "+yamlText(title)+"\n---\n\n"), func(err error) {
			if !end(err) {
				return
			}
			ok.SetEnabled(true)
			p.savedPages()
			p.closeNew()
			p.openPath(file, "")
		})
	})
}

// yamlText writes s as a YAML value: as it is when nothing in it could mean
// something else, and double-quoted otherwise.
func yamlText(s string) string {
	plain := s != "" && !strings.HasSuffix(s, " ")
	for i, r := range s {
		letter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r > 0x7f && r != 0x85 && r != 0xa0 && r != 0x2028 && r != 0x2029 && r != 0xfeff
		plain = plain && (letter || i > 0 && (r >= '0' && r <= '9' || strings.ContainsRune(" -_,.()/&'", r)))
	}
	switch strings.ToLower(s) {
	case "true", "false", "null", "yes", "no", "on", "off", "y", "n":
		plain = false
	}
	if plain {
		return s
	}
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s) // a string always encodes
	return strings.TrimSpace(b.String())
}
