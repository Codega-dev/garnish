// Command gentemplateshots renders one card thumbnail per registered page
// template and records the template hash each was rendered from.
//
// Thumbnails are compile-time data: the designer's picker embeds them, so a
// running designer never renders a template to show its card. Regenerate after
// changing a template's layout or placeholder — the drift test names this
// command when a shot goes stale.
//
// Usage: go run ./cmd/gentemplateshots [-out DIR]
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/pagegen"
	"example.com/garnish/app/pagetemplates"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
	xdraw "golang.org/x/image/draw"
)

func main() {
	out := flag.String("out", filepath.Join("app", "pagetemplates", "shots"),
		"directory to write thumbnails and the manifest into")
	flag.Parse()

	if err := run(*out); err != nil {
		fmt.Fprintln(os.Stderr, "gentemplateshots:", err)
		os.Exit(1)
	}
}

func run(dir string) error {
	// Without a theme installed every token is its zero value, and the page
	// draws transparent-on-transparent — a blank card that still renders
	// without error. Thumbnails are light-theme; the picker shows them as
	// specimens, not as a preview of the viewer's own theme.
	theme.SetTheme(themes.Light())

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	templates := pagetemplates.All()
	manifest := make([]pagetemplates.ShotEntry, 0, len(templates))
	keep := map[string]bool{}

	for _, tmpl := range templates {
		reg := catalog.New()
		inst, gaps, err := pagetemplates.Instantiate(reg, tmpl, "preview")
		if err != nil {
			return fmt.Errorf("instantiate %s: %w", tmpl.ID, err)
		}
		for _, g := range gaps {
			// A gap means the card would advertise a page the template cannot
			// actually build. Report it rather than shipping a pretty picture
			// of something broken.
			return fmt.Errorf("template %s has an unresolved gap: %s", tmpl.ID, g)
		}
		full, err := pagegen.RenderPage(reg, inst.Page)
		if err != nil {
			return fmt.Errorf("render %s: %w", tmpl.ID, err)
		}

		card := downscale(full, pagetemplates.ShotWidth, pagetemplates.ShotHeight)
		var buf bytes.Buffer
		if err := png.Encode(&buf, card); err != nil {
			return fmt.Errorf("encode %s: %w", tmpl.ID, err)
		}
		name := tmpl.ID + ".png"
		if err := os.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0o644); err != nil {
			return err
		}
		keep[name] = true
		manifest = append(manifest, pagetemplates.ShotEntry{
			ID: tmpl.ID, SpecHash: pagetemplates.SpecHash(tmpl),
			Width: pagetemplates.ShotWidth, Height: pagetemplates.ShotHeight,
		})
		fmt.Printf("  %-14s %s\n", tmpl.ID, name)
	}

	buf, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, pagetemplates.ManifestName), append(buf, '\n'), 0o644); err != nil {
		return err
	}

	// A renamed or deleted template must not leave its thumbnail behind: the
	// embed globs the directory, so an orphan would ship forever.
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".png" && !keep[e.Name()] {
			if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
				return err
			}
			fmt.Printf("  removed orphan %s\n", e.Name())
		}
	}
	fmt.Printf("wrote %d thumbnails to %s\n", len(manifest), dir)
	return nil
}

// downscale resamples the proof-sized render to card size. CatmullRom keeps
// text and hairlines readable at a third of the size, where a nearest-neighbour
// shrink would drop whole rows of pixels and make a table look empty.
func downscale(src *image.RGBA, w, h int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Src, nil)
	return dst
}
