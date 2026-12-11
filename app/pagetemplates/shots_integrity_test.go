package pagetemplates

import (
	"bytes"
	"image/png"
	"testing"
)

// The thumbnails are compile-time data the picker shows without rendering
// anything. Nothing at runtime validates them, so a corrupt or wrongly-sized
// one reaches a person as a broken card in a dialog.

// Every curated template needs a thumbnail: a card with no image in a grid of
// images reads as a failed load, not as a choice.
func TestEveryCuratedTemplateHasAThumbnail(t *testing.T) {
	for _, tmpl := range Curated() {
		if _, ok := Thumbnail(tmpl.ID); !ok {
			t.Errorf("curated template %q has no thumbnail; its card will be blank", tmpl.ID)
		}
	}
}

// Each embedded PNG has to decode, and at the size the card lays out for.
// A wrong size is a distorted or letterboxed card.
func TestThumbnailsDecodeAtTheDeclaredSize(t *testing.T) {
	for _, tmpl := range All() {
		t.Run(tmpl.ID, func(t *testing.T) {
			raw, ok := Thumbnail(tmpl.ID)
			if !ok {
				t.Skip("no thumbnail")
			}
			if len(raw) == 0 {
				t.Fatal("thumbnail is zero bytes")
			}
			img, err := png.Decode(bytes.NewReader(raw))
			if err != nil {
				t.Fatalf("thumbnail does not decode: %v", err)
			}
			b := img.Bounds()
			if b.Dx() != ShotWidth || b.Dy() != ShotHeight {
				t.Errorf("thumbnail is %dx%d, want %dx%d",
					b.Dx(), b.Dy(), ShotWidth, ShotHeight)
			}

			// And the manifest must agree with the pixels.
			entry, ok := Shot(tmpl.ID)
			if !ok {
				t.Fatalf("template %q has a PNG but no manifest entry", tmpl.ID)
			}
			if entry.Width != b.Dx() || entry.Height != b.Dy() {
				t.Errorf("manifest says %dx%d, PNG is %dx%d",
					entry.Width, entry.Height, b.Dx(), b.Dy())
			}
			if entry.ID != tmpl.ID {
				t.Errorf("manifest entry ID is %q under key %q", entry.ID, tmpl.ID)
			}
		})
	}
}

// A blank thumbnail passes every structural check and is useless: the whole
// point of the card is showing the arrangement. This is the same assertion the
// corpus test makes about a rendered page, applied to the shipped pixels.
func TestThumbnailsAreNotBlank(t *testing.T) {
	for _, tmpl := range All() {
		t.Run(tmpl.ID, func(t *testing.T) {
			raw, ok := Thumbnail(tmpl.ID)
			if !ok {
				t.Skip("no thumbnail")
			}
			img, err := png.Decode(bytes.NewReader(raw))
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			counts := map[uint32]int{}
			b := img.Bounds()
			for y := b.Min.Y; y < b.Max.Y; y++ {
				for x := b.Min.X; x < b.Max.X; x++ {
					r, g, bl, a := img.At(x, y).RGBA()
					counts[uint32(r>>8)<<24|uint32(g>>8)<<16|uint32(bl>>8)<<8|uint32(a>>8)]++
				}
			}
			total := b.Dx() * b.Dy()
			most := 0
			for _, n := range counts {
				if n > most {
					most = n
				}
			}
			if ink := float64(total-most) / float64(total); ink < 0.01 {
				t.Errorf("thumbnail is essentially blank — %.2f%% of pixels differ from the background",
					ink*100)
			}
		})
	}
}

// The manifest must not describe templates that no longer exist, or the picker
// carries dead weight and the drift gate compares against nothing.
func TestManifestHasNoOrphans(t *testing.T) {
	for _, e := range Shots() {
		if _, ok := Get(e.ID); !ok {
			t.Errorf("manifest entry %q belongs to no registered template; "+
				"run: go generate ./app/pagetemplates/", e.ID)
		}
		if _, ok := Thumbnail(e.ID); !ok {
			t.Errorf("manifest entry %q has no PNG beside it", e.ID)
		}
	}
}

// Shots() is read for display and diffing; a map's random order would make
// every consumer nondeterministic.
func TestShotsAreOrdered(t *testing.T) {
	for i := 0; i < 20; i++ {
		got := Shots()
		for j := 1; j < len(got); j++ {
			if got[j-1].ID > got[j].ID {
				t.Fatalf("Shots() is not in ID order: %q before %q", got[j-1].ID, got[j].ID)
			}
		}
	}
}

// Asking for something that is not there must report it rather than returning
// a zero value that reads as a valid empty image.
func TestThumbnailMissesAreReported(t *testing.T) {
	for _, id := range []string{"", "no-such-template", "../manifest", "..", "shots"} {
		if raw, ok := Thumbnail(id); ok {
			t.Errorf("Thumbnail(%q) returned %d bytes", id, len(raw))
		}
		if _, ok := Shot(id); ok {
			t.Errorf("Shot(%q) returned an entry", id)
		}
	}
}
