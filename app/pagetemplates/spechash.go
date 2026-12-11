package pagetemplates

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"example.com/garnish/app/pagegen"
)

// SpecHash digests everything about a template that changes what it renders:
// the layout blocks and the placeholder entities they fan out over. A card's
// title, description, and tags are deliberately excluded — they are read, not
// drawn, so editing them must not invalidate a thumbnail.
//
// Generated artifacts record this hash so a drift test can tell a stale
// thumbnail from a current one without re-rendering, which is what lets the
// gate run in CI where the renderer's exact pixels are not reproducible.
func SpecHash(t Template) string {
	type slotShape struct {
		Name        string             `json:"name"`
		Kind        SlotKind           `json:"kind"`
		Placeholder pagegen.EntitySpec `json:"placeholder"`
	}
	shape := struct {
		Layout pagegen.PageLayout `json:"layout"`
		Slots  []slotShape        `json:"slots"`
	}{Layout: t.Layout}
	for _, s := range t.Slots {
		shape.Slots = append(shape.Slots, slotShape{
			Name: s.Name, Kind: s.Kind, Placeholder: s.Placeholder,
		})
	}
	// encoding/json sorts map keys, so Block.Props hashes deterministically.
	buf, err := json.Marshal(shape)
	if err != nil {
		// The shape is pure data by construction; a marshal failure would be a
		// programming error, and a zero hash would silently disable the gate.
		panic("pagetemplates: hashing template " + t.ID + ": " + err.Error())
	}
	sum := sha256.Sum256(buf)
	return hex.EncodeToString(sum[:])
}
