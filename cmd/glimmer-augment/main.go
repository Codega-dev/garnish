// Command glimmer-augment multiplies curated .glimmer.go files into exact
// (picture, source) pairs by single edits.
//
//	glimmer-augment -out <dir> [-max N] [-themes light,dark] [-sizes WxH,...] file.glimmer.go...
//
// For each file it parses the document, enumerates single edits, builds each
// edit through gowrite and writes <dir>/<stem>/<k>.glimmer.go plus
// <dir>/<stem>/manifest.json. An edit is one of:
//
//   - variant: one node switched to another variant its catalog base registers
//     (read through catalog.VariantsInfo, the list the inspector's variant
//     picker shows — never a hand list). Each edit has its own built file.
//   - theme / size: render-time edits. The same source rendered on another
//     theme or at another size; the manifest lists them with an empty file and
//     the manifest's source names the file to render.
//
// -max N caps the variant edits per file by a shuffle seeded from the file
// path, so a re-run yields the same set. A file whose parse drops statements
// is skipped (the picture would show widgets the document cannot re-emit),
// and a built file that no longer parses back to the edited document is
// dropped; both are reported with the reason. The tool never invents a
// variant: only names the registry holds are used.
//
// stdout, one tab-separated line per decision: ok, skip (file) or drop (one
// edit).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"hash/fnv"
	"io"
	"log"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/propvalue"
	"example.com/garnish/app/sourcetrip"
	glimcat "github.com/ricochet2200/glimmer/catalog"
)

const glimmerSuffix = ".glimmer.go"

// defaultSizes are the glimmer kb's breakpoint widths (breakpoints.md: Sm 600,
// Md 900, Lg 1200, Xl 1536, plus a narrow xs) at 700 high.
const defaultSizes = "480x700,600x700,900x700,1200x700,1536x700"

// Edit is one single change to a document or its render.
type Edit struct {
	ID   string `json:"id"`
	Kind string `json:"kind"` // variant | theme | size
	From string `json:"from"`
	To   string `json:"to"`
}

// Entry is one manifest row. File is empty for render-time edits.
type Entry struct {
	K    int    `json:"k"`
	Edit Edit   `json:"edit"`
	File string `json:"file"`
}

// Manifest lists every edit of one source file.
type Manifest struct {
	Source  string  `json:"source"`
	Entries []Entry `json:"entries"`
}

func main() {
	log.SetFlags(0)
	out := flag.String("out", "", "output directory (required)")
	max := flag.Int("max", 0, "cap variant edits per file (0 = all)")
	themes := flag.String("themes", "light,dark", "themes to render; the first is the baseline")
	sizes := flag.String("sizes", defaultSizes, "render sizes WxH,...; empty for none")
	flag.Parse()
	if *out == "" || flag.NArg() == 0 {
		log.Fatal("usage: glimmer-augment -out dir [-max N] [-themes light,dark] [-sizes WxH,...] file.glimmer.go...")
	}
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	if err := run(os.Stdout, reg, flag.Args(), *out, *max, splitList(*themes), splitList(*sizes)); err != nil {
		log.Fatal(err)
	}
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func run(w io.Writer, reg *catalog.Registry, files []string, out string, max int, themes, sizes []string) error {
	for _, s := range sizes {
		if _, _, ok := parseSize(s); !ok {
			return fmt.Errorf("bad size %q (want WxH)", s)
		}
	}
	seen := map[string]string{}
	for _, f := range files {
		stem := strings.TrimSuffix(filepath.Base(f), glimmerSuffix)
		if prev, dup := seen[stem]; dup {
			fmt.Fprintf(w, "skip\t%s\tstem %q already taken by %s\n", f, stem, prev)
			continue
		}
		seen[stem] = f
		if reason := augment(w, reg, f, stem, out, max, themes, sizes); reason != "" {
			fmt.Fprintf(w, "skip\t%s\t%s\n", f, reason)
		}
	}
	return nil
}

func parseSize(s string) (int, int, bool) {
	a, b, ok := strings.Cut(s, "x")
	if !ok {
		return 0, 0, false
	}
	x, e1 := strconv.Atoi(a)
	y, e2 := strconv.Atoi(b)
	return x, y, e1 == nil && e2 == nil && x > 0 && y > 0
}

// augment handles one file; a non-empty return is the reason it was skipped.
func augment(w io.Writer, reg *catalog.Registry, path, stem, out string, max int, themes, sizes []string) string {
	src, err := os.ReadFile(path)
	if err != nil {
		return err.Error()
	}
	doc, drops, err := goread.ParseSourceWithDrops(path, src, reg)
	if err != nil {
		return "parse: " + err.Error()
	}
	if len(drops) > 0 {
		return dropReason(drops)
	}
	pkg, err := packageName(path, src)
	if err != nil {
		return err.Error()
	}

	edits := variantEdits(doc, reg)
	edits = capEdits(edits, max, path)

	dir := filepath.Join(out, stem)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err.Error()
	}
	man := Manifest{Source: path}
	k := 0
	for _, e := range edits {
		built, err := buildEdit(path, doc, reg, pkg, e)
		if err != nil {
			fmt.Fprintf(w, "drop\t%s\t%s %s->%s: %v\n", path, e.ID, e.From, e.To, err)
			continue
		}
		k++
		name := fmt.Sprintf("%d%s", k, glimmerSuffix)
		if err := os.WriteFile(filepath.Join(dir, name), built, 0o644); err != nil {
			return err.Error()
		}
		man.Entries = append(man.Entries, Entry{K: k, Edit: e, File: name})
	}
	nVariant := k
	for _, t := range themes[min(1, len(themes)):] {
		k++
		man.Entries = append(man.Entries, Entry{K: k, Edit: Edit{ID: "", Kind: "theme", From: themes[0], To: t}})
	}
	for _, s := range sizes {
		k++
		man.Entries = append(man.Entries, Entry{K: k, Edit: Edit{ID: "", Kind: "size", From: "default", To: s}})
	}
	raw, err := json.MarshalIndent(man, "", "  ")
	if err != nil {
		return err.Error()
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), append(raw, '\n'), 0o644); err != nil {
		return err.Error()
	}
	fmt.Fprintf(w, "ok\t%s\tvariant=%d render=%d\n", path, nVariant, k-nVariant)
	return ""
}

func dropReason(drops []sourcetrip.Drop) string {
	parts := make([]string, 0, 3)
	for i, d := range drops {
		if i == 3 {
			parts = append(parts, fmt.Sprintf("+%d more", len(drops)-3))
			break
		}
		parts = append(parts, fmt.Sprintf("%s %s", d.Reason, d.Stmt))
	}
	return fmt.Sprintf("parse dropped %d statement(s): %s", len(drops), strings.Join(parts, "; "))
}

func packageName(path string, src []byte) (string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), path, src, parser.PackageClauseOnly)
	if err != nil {
		return "", err
	}
	return f.Name.Name, nil
}

// variantEdits lists, in document order then variant name order, every other
// registered variant of every node whose base has any.
func variantEdits(doc *models.Document, reg *catalog.Registry) []Edit {
	var edits []Edit
	var walk func(n *models.NodeJSON)
	walk = func(n *models.NodeJSON) {
		if n.ID != "" && reg.Get(n.Type) != nil {
			cur := currentVariant(n)
			if cur == "" {
				cur = defaultVariant(n.Type)
			}
			for _, vi := range catalog.VariantsInfo(n.Type) {
				if vi.Name != cur {
					edits = append(edits, Edit{ID: n.ID, Kind: "variant", From: cur, To: vi.Name})
				}
			}
		}
		for i := range n.Children {
			walk(&n.Children[i])
		}
	}
	walk(&doc.Root)
	return edits
}

// currentVariant is the variant a node names: its VariantName, else the
// legacy Variant enum const mapped back to a registered name, else "" (the
// base's unpinned default).
func currentVariant(n *models.NodeJSON) string {
	if s, _ := n.Props["VariantName"].(string); s != "" {
		return s
	}
	if c, _ := n.Props["Variant"].(string); c != "" {
		for _, vi := range catalog.VariantsInfo(n.Type) {
			if c == n.Type+vi.Name {
				return vi.Name
			}
		}
	}
	return ""
}

// defaultVariant is the variant an unpinned widget of base renders with, read
// from a probe instance's VariantName field as the inspector does; "" when the
// widget names none. It keeps an edit from "switching" to the variant already
// showing, which would only duplicate the original pair.
func defaultVariant(base string) string {
	w, ok := glimcat.Get(base)
	if !ok || w.New == nil {
		return ""
	}
	probe := w.New("variant-default-probe")
	if probe == nil {
		return ""
	}
	for _, f := range w.AllFields() {
		if f.Name == "VariantName" {
			if s, ok := f.Get(probe).(string); ok {
				return s
			}
		}
	}
	return ""
}

// capEdits keeps n edits chosen by a shuffle seeded from the file path, then
// restores document order so the numbering is stable. n <= 0 keeps all.
func capEdits(edits []Edit, n int, path string) []Edit {
	if n <= 0 || len(edits) <= n {
		return edits
	}
	h := fnv.New64a()
	h.Write([]byte(path))
	r := rand.New(rand.NewSource(int64(h.Sum64())))
	idx := r.Perm(len(edits))[:n]
	sort.Ints(idx)
	out := make([]Edit, n)
	for i, j := range idx {
		out[i] = edits[j]
	}
	return out
}

// buildEdit applies e to a copy of doc, emits it through gowrite and checks the
// bytes parse back to the edited document.
func buildEdit(path string, doc *models.Document, reg *catalog.Registry, pkg string, e Edit) ([]byte, error) {
	edited, err := cloneDoc(doc)
	if err != nil {
		return nil, err
	}
	n := findNode(&edited.Root, e.ID)
	if n == nil {
		return nil, fmt.Errorf("node %q vanished", e.ID)
	}
	if n.Props == nil {
		n.Props = map[string]interface{}{}
	}
	n.Props["VariantName"] = e.To
	delete(n.Props, "Variant")

	built, err := gowrite.Build(path, edited, reg, pkg)
	if err != nil {
		return nil, fmt.Errorf("build: %w", err)
	}
	back, drops, err := goread.ParseSourceWithDrops(path, built, reg)
	if err != nil {
		return nil, fmt.Errorf("built file does not parse back: %w", err)
	}
	if len(drops) > 0 {
		return nil, fmt.Errorf("built file: %s", dropReason(drops))
	}
	bn := findNode(&back.Root, e.ID)
	if bn == nil || currentVariant(bn) != e.To {
		return nil, fmt.Errorf("built file does not carry variant %q on %q", e.To, e.ID)
	}
	if !sameTree(&edited.Root, &back.Root) {
		return nil, fmt.Errorf("built file parses to a different document")
	}
	return built, nil
}

func cloneDoc(d *models.Document) (*models.Document, error) {
	raw, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	var c models.Document
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	// JSON drops unexported or untagged state; keep the parts gowrite reads
	// that a plain round trip could lose by copying the struct and replacing
	// only the root.
	cp := *d
	cp.Root = c.Root
	return &cp, nil
}

func findNode(n *models.NodeJSON, id string) *models.NodeJSON {
	if n.ID == id {
		return n
	}
	for i := range n.Children {
		if f := findNode(&n.Children[i], id); f != nil {
			return f
		}
	}
	return nil
}

// sameTree compares two node trees by type, id, children and the JSON form of
// props, so int/float spellings that survive a JSON round trip agree.
func sameTree(a, b *models.NodeJSON) bool {
	if a.Type != b.Type || a.ID != b.ID || len(a.Children) != len(b.Children) {
		return false
	}
	if !propvalue.Equal(normProps(a.Props), normProps(b.Props)) {
		return false
	}
	for i := range a.Children {
		if !sameTree(&a.Children[i], &b.Children[i]) {
			return false
		}
	}
	return true
}

func normProps(p map[string]interface{}) interface{} {
	raw, _ := json.Marshal(p)
	var v interface{}
	_ = json.Unmarshal(raw, &v)
	if m, ok := v.(map[string]interface{}); ok && len(m) == 0 {
		return nil
	}
	return v
}
