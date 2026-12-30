package wikipage

import (
	"bytes"
	"context"
	"image"
	"path"
	"strconv"
	"strings"
	"time"

	"example.com/garnish/app/wikifs"
	"example.com/garnish/docpage"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/clipboard"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/editors/slidetext"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/print"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/slides"
	"github.com/ricochet2200/glimmer/slides/slideedit"
	"github.com/ricochet2200/glimmer/slidescript"
	"github.com/ricochet2200/glimmer/theme"
)

// A deck of slides (.ss, wikifs.IsDeck) is a page of the wiki like any: it is listed,
// linked, saved and moved as one. Here is what is its own.

// configureDeck sets up a deck before its text is read: its links, its checks, its
// pictures, its place in the menu and the language it is read aloud in.
func (p *Page) configureDeck(s *docpage.DeckSetup) {
	file, ed, stage := s.Path, s.Editor, s.Stage
	s.OnLink = func(href string) { p.followLink(file, core.ClassifyLink(href)) }
	ed.AddValidator(p.deckChecker(file))
	stage.SetDeckFields([]slideedit.DeckField{{Key: "weight", Label: "Position in the menu", Doc: "Pages with a number come first, the lowest at the top."}})
	stage.PicksPictures(true)
	s.OnPicture = func(at slideedit.PictureSlot) { p.pickDeckPicture(file, ed, stage, at) }
	text := stage.TextEditor()
	text.OnClipboardImage = clipboard.GetClipboardImage
	text.OnInsertImage = func(data []byte, ext string) (string, error) {
		return p.addDeckPicture(file, ed, stage, slideedit.PictureSlot{Slide: stage.Index(), Picture: slideedit.NewPicture}, data, ext)
	}
	langs, _ := p.wiki.Languages()
	for _, l := range langs {
		if s.Speaker != nil && strings.HasPrefix(file, l.Folder+"/") {
			s.Speaker = speakerIn{s.Speaker, l.Code}
		}
	}
}

// addDeckPicture stores a picture, as insertImage does, and puts it into its place on
// the slide when that is done.
func (p *Page) addDeckPicture(file string, ed *editors.Editor, stage *slideedit.DeckEditor, at slideedit.PictureSlot, data []byte, ext string) (string, error) {
	slide := stage.Show().Name(at.Slide)
	return p.takeImage(&picture{ed: ed, file: file, data: data, put: func(ref string) {
		if stage.Show().Name(at.Slide) != slide { // it was moved meanwhile
			for i := range stage.Show().Len() {
				if stage.Show().Name(i) == slide {
					at.Slide = i
				}
			}
		}
		stage.SetPicture(at, ref)
	}}, ext)
}

// pickDeckPicture asks for the file of a picture.
func (p *Page) pickDeckPicture(file string, ed *editors.Editor, stage *slideedit.DeckEditor, at slideedit.PictureSlot) {
	ask := files.NewOpenFileDialog("wiki-deck-picture")
	ask.Title = "Choose a picture"
	ask.Filters = []files.FileFilter{{Label: "Pictures", Patterns: []string{"*.png", "*.jpg", "*.jpeg", "*.gif", "*.webp", "*.bmp"}}}
	ask.OnCancel = func() { ask.Dispose() }
	ask.OnAccept = func(chosen []files.FileEntry) {
		defer ask.Dispose()
		if len(chosen) == 0 {
			return
		}
		data, err := files.DefaultReadFile(chosen[0].Path)
		if err != nil {
			p.opts.Notify.Error(imageTopic(file), "The picture was not added: "+plain(err)+".")
			return
		}
		_, _ = p.addDeckPicture(file, ed, stage, at, data, strings.TrimPrefix(path.Ext(chosen[0].Path), "."))
	}
	ask.OpenIn(p)
}

// speakerIn reads in the language lang what names none itself.
type speakerIn struct {
	slides.Speaker
	lang string
}

// Speak implements slides.Speaker.
func (s speakerIn) Speak(text, lang string, done func()) {
	if lang == "" {
		lang = s.lang
	}
	s.Speaker.Speak(text, lang, done)
}

// deckPause is how long a deck's text must stay as it is before the server checks it.
const deckPause = 700 * time.Millisecond

// deckChecker is checker for a deck, whose text holds its links and images as they are
// written: a finding goes to its line. What the editor says of the deck's markup itself
// is left out.
func (p *Page) deckChecker(file string) editors.Validator {
	view := p.view
	return func(ctx context.Context, doc editors.Node) []editors.Diagnostic {
		if !p.checks.Load() || ctx.Done() == nil { // see checker
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(deckPause):
		}
		found, err := view.Validate(ctx, file, slidetext.Flavor{}.Serialize(doc))
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return []editors.Diagnostic{{Severity: editors.SeverityInfo, Source: "wiki", WholeFile: true,
				Message: "The host could not be asked to check this page: " + plain(err)}}
		}
		return deckDiagnostics(found, doc)
	}
}

// deckDiagnostics puts the plugin's findings on the lines of a deck's text.
func deckDiagnostics(found []wikifs.Finding, doc editors.Node) []editors.Diagnostic {
	var out []editors.Diagnostic
	lines := doc.Children()
	for _, f := range found {
		if f.Code == "not_a_deck" || f.Code == "deck_markup" {
			continue
		}
		d := editors.Diagnostic{Message: f.Message, Source: "wiki", WholeFile: true}
		if d.Severity.UnmarshalText([]byte(f.Severity)) != nil {
			d.Severity = editors.SeverityWarning
		}
		if f.Line > 0 && f.Line <= len(lines) {
			leaf := editors.LeavesInOrder(lines[f.Line-1])[0]
			text, target := []rune(leaf.Text()), f.Anchor.Target
			from, to := 0, len(text)
			if i := runeIndex(text, target, f.Column-1); i >= 0 && target != "" {
				from, to = i, i+len([]rune(target))
			}
			d.WholeFile = false
			d.Range = editors.Range{Anchor: editors.Position{NodeID: leaf.NodeID(), Offset: from}, Focus: editors.Position{NodeID: leaf.NodeID(), Offset: to}}
			for _, x := range f.Fixes {
				d.Fixes = append(d.Fixes, editors.Fix{Label: x.Label, Apply: func(ed *editors.Editor) {
					now := editors.FindNode(ed.Doc, leaf.NodeID())
					if now != nil && string([]rune(now.Text())[min(from, len([]rune(now.Text()))):min(to, len([]rune(now.Text())))]) == target {
						ed.ReplaceRange(d.Range, x.Replace)
					}
				}})
			}
		}
		out = append(out, d)
	}
	return out
}

// runeIndex is where want is in text, at or after from, or else anywhere; -1 for
// nowhere.
func runeIndex(text []rune, want string, from int) int {
	from = max(0, min(from, len(text)))
	if i := strings.Index(string(text[from:]), want); i >= 0 {
		return from + len([]rune(string(text[from:])[:i]))
	}
	if i := strings.Index(string(text), want); i >= 0 {
		return len([]rune(string(text)[:i]))
	}
	return -1
}

// slidesIn are the slides of a deck as headings: their names, and what an address
// calls them.
func slidesIn(src string) []heading {
	out := []heading{}
	deck, err := slidescript.Parse(src)
	if err != nil {
		return out
	}
	for i, s := range deck.Slides {
		out = append(out, heading{s.Name(i), "slide-" + strconv.Itoa(i+1)})
	}
	return out
}

// openNewDeck asks for the title of a new presentation in folder.
func (p *Page) openNewDeck(folder, title string) {
	p.openNew(folder, title, false)
	if p.canEdit() { // else it asked for a draft
		p.newDeck = true
		p.nameNew("New presentation", false)
	}
}

// nameNew says what the New dialog makes, and whether that can be a folder's page.
func (p *Page) nameNew(title string, folders bool) {
	p.dialog("wiki-new-dialog").Title = title
	p.lookup("wiki-new-folder").(*inputs.Checkbox).SetVisible(folders)
}

// newDeckText is a new presentation: one slide, with its title.
func newDeckText(title string) string {
	name := "---\ntitle: " + yamlText(title) + "\n---\n\n"
	return name + name + "# " + title + "\n"
}

// rowIcon is the picture of a row of the page list: a presentation has its own.
func rowIcon(e files.FileEntry, open bool) image.Image {
	name := theme.IconFile
	switch {
	case e.IsDir && open:
		name = theme.IconFolderOpen
	case e.IsDir:
		name = theme.IconFolder
	case wikifs.IsDeck(e.Name):
		name = "slideshow"
	}
	return theme.Active().ResolveIcon(name, theme.Active().Tokens.Space(theme.IconUnitSm))
}

// deckSheet is how many pixels of a sheet a unit of a slide has: what package slides
// lays its text out in. A slide has 96 units to the inch.
const deckSheet = 3

// drawDeckPDF draws the text of a deck as its slides, one on each sheet with every
// callout shown.
func (p *Page) drawDeckPDF(file string, ed *editors.Editor) {
	deck, err := slidescript.Parse(ed.Source())
	if err != nil || len(deck.Slides) == 0 {
		p.opts.Notify.Error(pdfTopic, "The PDF was not made: the presentation has no slides.")
		return
	}
	load := p.docs.LoadedImages(file)
	out := canvas.NewPDFDocument(deckSheet*slides.CanvasW, deckSheet*slides.CanvasH, deckSheet*96)
	out.SetInfo(canvas.PDFInfo{Title: p.PageTitle(file)})
	for i, s := range deck.Slides {
		sheet := out.AddPage()
		sheet.Bookmark(1, s.Name(i), sheet.Bounds().Min)
		slides.Layout(s, editors.MarkdownFlavor{OnLoadImage: load}).Paint(sheet,
			render.Rect{W: deckSheet * slides.CanvasW, H: deckSheet * slides.CanvasH}, slides.PaintOptions{Step: slides.AllSteps})
		out.FinishPages()
	}
	var buf bytes.Buffer
	if err := print.WriteVectorPDF(&buf, out); err != nil {
		p.opts.Notify.Error(pdfTopic, "The PDF was not made: "+err.Error())
		return
	}
	p.keepPDF(p.PageTitle(file), buf.Bytes())
}
