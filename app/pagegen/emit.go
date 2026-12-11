package pagegen

import (
	"bytes"
	"fmt"
	"image"
	"sort"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/conformance/pagecheck"
)

// PreviewWidth and PreviewHeight are the surface a generated page is proved
// against. They are a desktop-shaped canvas, large enough that a page laid out
// with real content is not degenerate, and small enough to render fast in a
// test loop.
const (
	PreviewWidth  = 1280
	PreviewHeight = 800
)

// EmitPage renders a resolved page to .glimmer.go source and proves it four
// ways: gowrite must be able to write it, goread must read the written source
// back into a document, re-emitting that document must reproduce the same
// bytes, and the document must survive a headless render. It then runs the
// page-structure rules over the same parsed-back document and returns what they
// found as gaps.
//
// This is the layout half's gate, the counterpart of parsing generated DSL with
// omni's own parser. The four proofs return an error rather than a Gap, because
// a document that fails them is not ambiguous — it is broken, and no model rung
// can be asked a useful question about it. The byte re-emit is the one that
// catches a silent setter drop: goread's parse is best-effort, so a setter it
// does not recognise vanishes without complaint, and only writing the
// parsed-back document again surfaces the loss.
//
// The page rules are the opposite case: a page that clips, nests redundantly,
// or leaves a column unsized still parses, renders and ships. Those are exactly
// the questions the model rungs exist to answer, so each finding comes back as
// a GapPageCheck rather than failing the emit.
func EmitPage(reg *catalog.Registry, page *Page, packageName string) ([]byte, []Gap, error) {
	if page == nil || page.Document == nil {
		return nil, nil, fmt.Errorf("pagegen: no document to emit")
	}
	src, err := gowrite.EmitFile(reg, page.Document, packageName, page.TypeName)
	if err != nil {
		return nil, nil, fmt.Errorf("pagegen: emit %s: %w", page.FileName, err)
	}
	// goread derives the receiver type from the file name, so this also proves
	// FileName and TypeName agree.
	back, err := goread.ParseSource(page.FileName, src, reg)
	if err != nil {
		return src, nil, fmt.Errorf("pagegen: emitted %s does not read back: %w", page.FileName, err)
	}
	again, err := gowrite.EmitFile(reg, back, packageName, page.TypeName)
	if err != nil {
		return src, nil, fmt.Errorf("pagegen: emitted %s does not re-emit: %w", page.FileName, err)
	}
	if !bytes.Equal(src, again) {
		return src, nil, fmt.Errorf("pagegen: emitted %s does not survive a write→read→write cycle: %s",
			page.FileName, emitDivergence(src, again))
	}
	if _, err := pagecheck.RenderDocument(reg, back, PreviewWidth, PreviewHeight); err != nil {
		return src, nil, fmt.Errorf("pagegen: emitted %s does not render: %w", page.FileName, err)
	}
	// gowrite imports the glimmer packages a fresh file uses but not garnish's
	// own (widgets, cards, pages), and goread ignores imports, so the gate above
	// cannot see the gap: a page that constructs a card would not compile. Add
	// the import after the gate, where it changes nothing the gate proved.
	src, err = withProjectImports(reg, page, packageName, src)
	if err != nil {
		return src, nil, fmt.Errorf("pagegen: emitted %s: %w", page.FileName, err)
	}
	return src, pageCheckGaps(reg, page, back), nil
}

// projectPackages are garnish's own widget-bearing packages, the ones a
// project widget's constructor can live in.
var projectPackages = map[string]bool{"widgets": true, "cards": true, "pages": true}

// withProjectImports adds the import for each garnish package the page's widgets
// are constructed from, unless the page is written into that package itself.
func withProjectImports(reg *catalog.Registry, page *Page, packageName string, src []byte) ([]byte, error) {
	used := map[string]bool{}
	var walk func(nodes []models.NodeJSON)
	walk = func(nodes []models.NodeJSON) {
		for i := range nodes {
			if e := reg.GetForConstruction(nodes[i].Type); e != nil && projectPackages[e.Qualifier] && e.Qualifier != packageName {
				used[e.Qualifier] = true
			}
			walk(nodes[i].Children)
		}
	}
	walk(page.Document.Root.Children)
	if len(used) == 0 {
		return src, nil
	}
	quals := make([]string, 0, len(used))
	for q := range used {
		quals = append(quals, q)
	}
	sort.Strings(quals)
	paths := make([]string, len(quals))
	for i, q := range quals {
		paths[i] = "example.com/garnish/" + q
	}
	return addImports(src, paths...)
}

// pageCheckGaps runs the page-structure rules over the parsed-back document —
// the same rules cmd/redesign-gate applies to hand-authored pages — and reports
// each finding as a Gap. Without this a generated page would be held to a lower
// bar than one a person wrote, which is the wrong way round: the generator is
// the thing being trained.
func pageCheckGaps(reg *catalog.Registry, page *Page, back *models.Document) []Gap {
	findings := pagecheck.CheckDocument(reg, back, page.FileName, PreviewWidth, PreviewHeight)
	// The findings arrive in tree-walk order per rule; sorting them makes the
	// gap list depend only on what the page is, which the package's
	// determinism invariant requires of every mapper.
	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].Rule != findings[j].Rule {
			return findings[i].Rule < findings[j].Rule
		}
		return findings[i].Message < findings[j].Message
	})
	where := "page " + page.Name
	if page.Name == "" {
		where = "page " + page.FileName
	}
	gaps := make([]Gap, 0, len(findings))
	for _, f := range findings {
		gaps = append(gaps, Gap{
			Where:   where,
			Kind:    GapPageCheck,
			Context: f.Rule + ": " + f.Message,
		})
	}
	if len(gaps) == 0 {
		return nil
	}
	return gaps
}

// emitDivergence describes how a re-emission differs from the first one: the
// lines the second write dropped ("-") and the ones it added ("+"). It is a
// multiset difference, not a positional diff, because a single inserted import
// shifts every following line and a positional report would then blame the
// import for a setter that moved twenty lines down. The "-" lines are the
// dangerous ones — those are the edits a save would lose.
func emitDivergence(first, second []byte) string {
	counts := map[string]int{}
	for _, l := range bytes.Split(first, []byte("\n")) {
		counts[string(l)]++
	}
	for _, l := range bytes.Split(second, []byte("\n")) {
		counts[string(l)]--
	}
	var dropped, added []string
	for _, l := range bytes.Split(first, []byte("\n")) {
		if counts[string(l)] > 0 {
			counts[string(l)]--
			dropped = append(dropped, "- "+strings.TrimSpace(string(l)))
		}
	}
	for _, l := range bytes.Split(second, []byte("\n")) {
		if counts[string(l)] < 0 {
			counts[string(l)]++
			added = append(added, "+ "+strings.TrimSpace(string(l)))
		}
	}
	lines := append(trimTo(dropped, maxDivergenceLines), trimTo(added, maxDivergenceLines)...)
	if len(lines) == 0 {
		return "the two emissions differ only in line order or trailing bytes"
	}
	return "\n" + strings.Join(lines, "\n")
}

// maxDivergenceLines caps each side of the report; the first few lines are the
// signal, and a whole-page dump in an error string is unreadable.
const maxDivergenceLines = 5

func trimTo(lines []string, n int) []string {
	if len(lines) <= n {
		return lines
	}
	return append(lines[:n:n], fmt.Sprintf("  … and %d more", len(lines)-n))
}

// RenderPage draws a resolved page headless, for callers that want the pixels
// (the visual sweep that follows layer 2) rather than the source.
func RenderPage(reg *catalog.Registry, page *Page) (*image.RGBA, error) {
	if page == nil || page.Document == nil {
		return nil, fmt.Errorf("pagegen: no document to render")
	}
	return pagecheck.RenderDocument(reg, page.Document, PreviewWidth, PreviewHeight)
}
