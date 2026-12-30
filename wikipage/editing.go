package wikipage

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"strings"

	"example.com/garnish/app/wikifs"
	"example.com/garnish/docpage"
	"github.com/ricochet2200/glimmer/clipboard"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

// configureEditor sets up the editor of a page before its text is parsed: its
// settings block, links, checks and images.
func (p *Page) configureEditor(m docpage.MarkdownSetup) {
	file := m.Path
	m.Flavor.FrontMatter = true
	m.Flavor.Links = linker{p, file}
	m.Editor.AddValidator(p.checker(file, *m.Flavor))
	m.Editor.OnClipboardImage = clipboard.GetClipboardImage
	m.Editor.OnInsertImage = func(data []byte, ext string) (string, error) { return p.insertImage(file, m.Editor, data, ext) }
	m.Editor.ImageDialogHost = imageHost{p, file}
	m.Editor.ImageImporter = importer{p, file, m.Editor}
	m.Editor.Drop = editors.DropSource{Types: []string{files.DragPayloadType}, Source: func(payload any) string {
		rows, _ := payload.([]files.FileEntry)
		return p.linksTo(file, rows)
	}}
	if p.opts.ConfigureMarkdown != nil {
		defer p.opts.ConfigureMarkdown(m) // last, with the settings below too
	}
	if !p.canEdit() {
		return // a reader sees the page, not its settings
	}
	p.metas[file] = m.Meta
	p.helpWriting(m)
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
func (p *Page) checker(file string, fl editors.Flavor) editors.Validator {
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

// editorsOwn are the findings the editor makes itself as a page is typed, and marks
// at the very word. The plugin has them for files that no editor has open.
var editorsOwn = map[string]bool{"hidden_html": true, "stray_backslash": true}

// hostDiagnostics puts the plugin's findings in the editor's shape, but for those
// the editor makes itself.
func hostDiagnostics(found []wikifs.Finding) []editors.HostDiagnostic {
	out := make([]editors.HostDiagnostic, 0, len(found))
	for _, f := range found {
		if editorsOwn[f.Code] {
			continue
		}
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
	folder = p.wiki.RowFolder(folder, p.ref)
	p.creates = folder
	where := "It goes at the top level."
	if folder != p.wiki.HomeFolder() {
		where = "It goes in “" + p.folderTitle(folder) + "”."
	}
	if p.wiki.HasGuides(p.ref) {
		where += " Until a guide has it, readers find it only by search and by links."
	}
	p.newDeck = false
	p.nameNew("New page", true)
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
		p.label("wiki-new-error", "It needs a title.")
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
			p.label("wiki-new-error", "It was not created: "+plain(err))
			return false
		}
		return true
	}
	text := "---\ntitle: " + yamlText(title) + "\n---\n\n"
	ask := func(done func(string, error)) { p.wiki.NewPagePath(p.ref, p.creates, title, asFolder, done) }
	if p.newDeck {
		text = newDeckText(title)
		ask = func(done func(string, error)) { p.wiki.NewDeckPath(p.ref, p.creates, title, done) }
	}
	ask(func(file string, err error) {
		if !end(err) {
			return
		}
		heard := p.live.heard
		view.WriteFile(file, []byte(text), func(err error) {
			if !end(err) {
				return
			}
			ok.SetEnabled(true)
			p.savedPages(heard)
			p.closeNew()
			p.uncover()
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
