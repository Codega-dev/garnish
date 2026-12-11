//go:build shots

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// identicalBacklog pins pairs of shots that render pixel-identically today.
// Key is "a|b" with the names sorted; the value explains why the pair is
// allowed to match. An entry whose pair no longer renders identically fails
// the gate, so the list only shrinks: remove the entry once the shots differ.
var identicalBacklog = map[string]string{
	// Unexplained, needs a look: both factories advance the chart binding
	// dialog to StepBind with no further card selection
	// (ConfigureSeriesShotWindow and ConfigureSeriesShotPlot in
	// pages/configure_series_shot.go both call showStep(StepBind) and return),
	// so they render the same Bind step state. Either they show the same
	// step by design and one name is wrong, or one of them never reaches
	// the window/plot card it names.
	"garnish-configure-series-plot|garnish-configure-series-window": "unexplained, needs a look: both factories call showStep(StepBind) with no card selection, so both render the same Bind step — either the shared state is intended and one name is wrong, or one shot never reaches the window/plot card it names",
}

// useLightTheme pins the light theme for a shot test and restores the
// previous theme when the test ends.
func useLightTheme(t *testing.T) {
	t.Helper()
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })
}

// committedShotsDir is the docs/shots directory relative to this package;
// every renderOne outDir is rooted there, with dir routing some shots into
// the DnD wiki assets folder.
const committedShotsDir = "../../docs/shots"

// TestEveryCommittedShotHasAProducer requires every committed PNG to have a
// producer in shotTable(): each *.png in docs/shots must match an entry with
// an empty dir, and each garnish-dnd-*.png in the DnD assets directory must
// match an entry routed there. The numbered NN-….png files in the DnD
// directory belong to cmd/dnd-region-shots and are ignored.
func TestEveryCommittedShotHasAProducer(t *testing.T) {
	useLightTheme(t)

	byName := map[string][]shot{}
	for _, s := range shotTable() {
		byName[s.name] = append(byName[s.name], s)
	}

	var failures []string

	committed, err := filepath.Glob(filepath.Join(committedShotsDir, "*.png"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range committed {
		stem := strings.TrimSuffix(filepath.Base(f), ".png")
		entries := byName[stem]
		routed := false
		for _, e := range entries {
			if e.dir == "" {
				routed = true
				break
			}
		}
		if !routed {
			failures = append(failures, fmt.Sprintf("%s: no shotTable() entry with empty dir names it — delete it, or restore its table entry", f))
		}
	}

	dndDir := filepath.Join(committedShotsDir, "../kb/designer/drag-and-drop/index.assets")
	dndFiles, err := filepath.Glob(filepath.Join(dndDir, "garnish-dnd-*.png"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range dndFiles {
		stem := strings.TrimSuffix(filepath.Base(f), ".png")
		entries := byName[stem]
		routed := false
		for _, e := range entries {
			if e.dir != "" {
				routed = true
				break
			}
		}
		if !routed {
			failures = append(failures, fmt.Sprintf("%s: no shotTable() entry routed to the DnD assets directory names it — delete it, or restore its table entry", f))
		}
	}

	if len(failures) > 0 {
		sort.Strings(failures)
		t.Fatalf("%d committed shot(s) without a producer:\n%s", len(failures), strings.Join(failures, "\n"))
	}
}

// TestShotNamesAreUnique requires no two entries to claim the same
// (dir, name): each name must map to exactly one output file.
func TestShotNamesAreUnique(t *testing.T) {
	useLightTheme(t)

	seen := map[string]int{}
	var dups []string
	for _, s := range shotTable() {
		key := s.dir + "\x00" + s.name
		seen[key]++
		if seen[key] == 2 {
			dups = append(dups, fmt.Sprintf("(dir=%q, name=%q)", s.dir, s.name))
		}
	}
	if len(dups) > 0 {
		sort.Strings(dups)
		t.Fatalf("duplicate shot (dir, name) entries:\n%s", strings.Join(dups, "\n"))
	}
}

// TestEveryProducerHasACommittedShot requires every shotTable() entry to
// have its PNG committed: the complement of the producer test, so a new
// entry without a render fails loudly instead of drifting silently.
func TestEveryProducerHasACommittedShot(t *testing.T) {
	if testing.Short() {
		t.Skip("producer coverage needs full renders; the -short stand-in is TestEveryCommittedShotHasAProducer")
	}
	useLightTheme(t)

	var missing []string
	for _, s := range shotTable() {
		p := filepath.Join(committedShotsDir, s.dir, s.name+".png")
		if _, err := os.Stat(p); err != nil {
			missing = append(missing, fmt.Sprintf("%s: missing committed PNG — regenerate with `go run -tags shots ./cmd/widget-shots` from the repository root and commit `docs/shots`", p))
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		t.Fatalf("%d shot(s) without a committed PNG:\n%s", len(missing), strings.Join(missing, "\n"))
	}
}

// decodePNG decodes a PNG file into an image for pixel comparison.
func decodePNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	return img, nil
}

// pixelsEqual compares two decoded images pixel for pixel.
func pixelsEqual(a, b image.Image) bool {
	if !a.Bounds().Eq(b.Bounds()) {
		return false
	}
	bb := a.Bounds()
	for y := bb.Min.Y; y < bb.Max.Y; y++ {
		for x := bb.Min.X; x < bb.Max.X; x++ {
			ar, ag, ab, aa := a.At(x, y).RGBA()
			br, bg, bb2, ba := b.At(x, y).RGBA()
			if ar != br || ag != bg || ab != bb2 || aa != ba {
				return false
			}
		}
	}
	return true
}

// hashPixels returns a stable hash of an image's pixels for identity grouping.
func hashPixels(img image.Image) string {
	h := sha256.New()
	bb := img.Bounds()
	for y := bb.Min.Y; y < bb.Max.Y; y++ {
		for x := bb.Min.X; x < bb.Max.X; x++ {
			r, g, b, a := img.At(x, y).RGBA()
			var buf [8]byte
			for i, v := range []uint32{r, g, b, a} {
				buf[0] = byte(v >> 8)
				buf[1] = byte(v)
				h.Write(buf[:2])
				_ = i
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// TestCommittedShotsAreCurrent re-renders every entry and requires the fresh
// pixels to equal the committed PNG exactly. A size mismatch is its own
// message. All failures are collected so one run names every stale shot.
func TestCommittedShotsAreCurrent(t *testing.T) {
	if testing.Short() {
		t.Skip("exact-pixel comparison needs full renders; the -short stand-in is TestEveryCommittedShotHasAProducer")
	}
	useLightTheme(t)

	var failures []string
	for _, s := range shotTable() {
		tmp := t.TempDir()
		if err := renderOne(tmp, s); err != nil {
			failures = append(failures, fmt.Sprintf("%s: render failed: %v", s.name, err))
			continue
		}
		fresh, err := decodePNG(filepath.Join(tmp, s.dir, s.name+".png"))
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: decode fresh render: %v", s.name, err))
			continue
		}
		committed, err := decodePNG(filepath.Join(committedShotsDir, s.dir, s.name+".png"))
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: decode committed PNG: %v", s.name, err))
			continue
		}
		if !fresh.Bounds().Eq(committed.Bounds()) {
			failures = append(failures, fmt.Sprintf("%s: size mismatch: fresh %v, committed %v", s.name, fresh.Bounds(), committed.Bounds()))
			continue
		}
		if !pixelsEqual(fresh, committed) {
			failures = append(failures, fmt.Sprintf("%s: pixels differ", s.name))
		}
	}
	if len(failures) > 0 {
		sort.Strings(failures)
		show := failures
		if len(show) > 40 {
			show = show[:40]
		}
		t.Fatalf("%d shot(s) stale:\n%s\nregenerate with `go run -tags shots ./cmd/widget-shots` from the repository root and commit `docs/shots`", len(failures), strings.Join(show, "\n"))
	}
}

// TestNoTwoShotsRenderIdentically hashes every rendered shot's pixels and
// fails for any group of equal hashes not pinned in identicalBacklog. A
// backlog entry whose pair no longer renders identically fails too, so the
// list only shrinks.
func TestNoTwoShotsRenderIdentically(t *testing.T) {
	if testing.Short() {
		t.Skip("identity comparison needs full renders; the -short stand-in is TestShotNamesAreUnique")
	}
	useLightTheme(t)

	hashes := map[string]string{}
	names := []string{}
	for _, s := range shotTable() {
		tmp := t.TempDir()
		if err := renderOne(tmp, s); err != nil {
			t.Fatalf("%s: render failed: %v", s.name, err)
		}
		img, err := decodePNG(filepath.Join(tmp, s.dir, s.name+".png"))
		if err != nil {
			t.Fatalf("%s: decode fresh render: %v", s.name, err)
		}
		hashes[s.name] = hashPixels(img)
		names = append(names, s.name)
	}
	sort.Strings(names)

	byHash := map[string][]string{}
	for _, n := range names {
		byHash[hashes[n]] = append(byHash[hashes[n]], n)
	}

	pairKey := func(a, b string) string {
		if a > b {
			a, b = b, a
		}
		return a + "|" + b
	}

	var failures []string
	for _, group := range byHash {
		if len(group) < 2 {
			continue
		}
		sort.Strings(group)
		for i := 0; i < len(group); i++ {
			for j := i + 1; j < len(group); j++ {
				key := pairKey(group[i], group[j])
				if reason, ok := identicalBacklog[key]; !ok || reason == "" {
					failures = append(failures, fmt.Sprintf("%s and %s render identically with no backlog entry", group[i], group[j]))
				}
			}
		}
	}
	for key, reason := range identicalBacklog {
		parts := strings.SplitN(key, "|", 2)
		if len(parts) != 2 {
			failures = append(failures, fmt.Sprintf("backlog entry %q is not an a|b pair — delete it", key))
			continue
		}
		if reason == "" {
			failures = append(failures, fmt.Sprintf("backlog entry %q has no reason — delete it, or say why the pair matches", key))
			continue
		}
		ha, okA := hashes[parts[0]]
		hb, okB := hashes[parts[1]]
		if !okA || !okB {
			failures = append(failures, fmt.Sprintf("backlog entry %q names a shot with no table entry — delete it", key))
			continue
		}
		if ha != hb {
			failures = append(failures, fmt.Sprintf("backlog entry %q no longer renders identically — delete it", key))
		}
	}
	if len(failures) > 0 {
		sort.Strings(failures)
		t.Fatalf("%d identical-shot problem(s):\n%s", len(failures), strings.Join(failures, "\n"))
	}
}
