package pagetemplates

import (
	"embed"
	"encoding/json"
	"path"
	"sort"
	"sync"
)

// go generate runs in this directory, so the output path is relative to it —
// the generator's own default is written for running from the repo root.
//go:generate go run ../../cmd/gentemplateshots -out shots

// shotFS holds the generated card thumbnails. They are compile-time data: the
// picker shows a card without rendering a page, so opening the dialog costs
// nothing and works before any theme or registry is live.
//
//go:embed shots/*.png shots/manifest.json
var shotFS embed.FS

var (
	shotsOnce sync.Once
	shotIndex map[string]ShotEntry
)

func loadShots() {
	shotsOnce.Do(func() {
		shotIndex = map[string]ShotEntry{}
		buf, err := shotFS.ReadFile(path.Join("shots", ManifestName))
		if err != nil {
			return
		}
		var entries []ShotEntry
		if json.Unmarshal(buf, &entries) != nil {
			return
		}
		for _, e := range entries {
			shotIndex[e.ID] = e
		}
	})
}

// Thumbnail returns the PNG bytes of a template's card image.
func Thumbnail(id string) ([]byte, bool) {
	buf, err := shotFS.ReadFile(path.Join("shots", id+".png"))
	if err != nil {
		return nil, false
	}
	return buf, true
}

// Shot returns what a template's thumbnail was rendered from.
func Shot(id string) (ShotEntry, bool) {
	loadShots()
	e, ok := shotIndex[id]
	return e, ok
}

// Shots returns every manifest entry, in ID order. Sorted because a map's
// iteration order is random, and a caller that renders or diffs this list would
// otherwise produce different output on every run.
func Shots() []ShotEntry {
	loadShots()
	out := make([]ShotEntry, 0, len(shotIndex))
	for _, e := range shotIndex {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ShotWidth and ShotHeight are the card thumbnail's dimensions. The 8:5 ratio
// matches pagegen's proof surface, so a thumbnail is a faithful shrink of the
// page rather than a differently-shaped crop of it.
const (
	ShotWidth  = 480
	ShotHeight = 300
)

// ManifestName is the generated index that sits beside the thumbnails.
const ManifestName = "manifest.json"

// ShotEntry records what one thumbnail was rendered from. SpecHash is the
// staleness check: it says which version of the template the pixels show,
// so a drift test can catch an edited layout without re-rendering.
type ShotEntry struct {
	ID       string `json:"id"`
	SpecHash string `json:"specHash"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
}
