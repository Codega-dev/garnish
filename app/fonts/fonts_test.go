//go:build !js

package fonts

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/canvas"
)

// TestBundledFontsParse: every embedded file is a usable font and every
// bundled family has one. fontstore.RegisterBundled relies on this: it stores
// the bytes without parsing them.
func TestBundledFontsParse(t *testing.T) {
	for family, b := range Files {
		if _, err := canvas.ParseFaceSource(b); err != nil {
			t.Errorf("%s: %v", family, err)
		}
	}
	for _, family := range Bundled {
		if len(Files[family]) == 0 {
			t.Errorf("%s is listed in Bundled but has no file", family)
		}
	}
}

// TestRobotoSlabIsVariableFont pins the bundled Roboto Slab file: a TrueType
// variable font whose family name is Roboto Slab and which carries a wght
// axis. The file is the variable font from google/fonts
// (apache/robotoslab/RobotoSlab[wght].ttf), not a static cut.
func TestRobotoSlabIsVariableFont(t *testing.T) {
	b := Files["Roboto Slab"]
	if len(b) == 0 {
		t.Fatal("Roboto Slab has no embedded bytes")
	}
	if len(b) < 4 || string(b[:4]) != "\x00\x01\x00\x00" {
		t.Fatalf("Roboto Slab is not a TrueType file: magic %q", b[:4])
	}
	tables := ttfTables(t, b)
	nameOff, ok := tables["name"]
	if !ok {
		t.Fatal("Roboto Slab has no name table")
	}
	if got := ttfNameID(t, b, nameOff, 1); got != "Roboto Slab" {
		t.Errorf("family name = %q, want %q", got, "Roboto Slab")
	}
	fvarOff, ok := tables["fvar"]
	if !ok {
		t.Fatal("Roboto Slab has no fvar table (not a variable font)")
	}
	axes := int(binary.BigEndian.Uint16(b[fvarOff+4 : fvarOff+6]))
	found := false
	for i := 0; i < axes; i++ {
		rec := fvarOff + 16 + i*20
		if string(b[rec:rec+4]) == "wght" {
			found = true
		}
	}
	if !found {
		t.Error("Roboto Slab has no wght axis")
	}
}

// ttfTables returns each table's offset.
func ttfTables(t *testing.T, b []byte) map[string]int {
	t.Helper()
	n := int(binary.BigEndian.Uint16(b[4:6]))
	out := make(map[string]int, n)
	for i := 0; i < n; i++ {
		rec := 12 + i*16
		out[string(b[rec:rec+4])] = int(binary.BigEndian.Uint32(b[rec+8 : rec+12]))
	}
	return out
}

// ttfNameID returns the name-table string for id, preferring a UTF-16
// (platform 0/3) record.
func ttfNameID(t *testing.T, b []byte, off, id int) string {
	t.Helper()
	count := int(binary.BigEndian.Uint16(b[off+2 : off+4]))
	strOff := int(binary.BigEndian.Uint16(b[off+4 : off+6]))
	for i := 0; i < count; i++ {
		rec := off + 6 + i*12
		platform, _, _, nameID, length, offset := binary.BigEndian.Uint16(b[rec:rec+2]), binary.BigEndian.Uint16(b[rec+2:rec+4]), binary.BigEndian.Uint16(b[rec+4:rec+6]), int(binary.BigEndian.Uint16(b[rec+6:rec+8])), int(binary.BigEndian.Uint16(b[rec+8:rec+10])), int(binary.BigEndian.Uint16(b[rec+10:rec+12]))
		if nameID != id {
			continue
		}
		raw := b[off+strOff+offset : off+strOff+offset+length]
		if platform == 0 || platform == 3 {
			var sb strings.Builder
			for j := 0; j+1 < len(raw); j += 2 {
				sb.WriteRune(rune(binary.BigEndian.Uint16(raw[j : j+2])))
			}
			return sb.String()
		}
		return string(raw)
	}
	t.Fatalf("name id %d not found", id)
	return ""
}

// TestBundledCount pins the bundled set at nine families, with Roboto Slab
// after Montserrat (the order of fontstore.Curated).
func TestBundledCount(t *testing.T) {
	if len(Bundled) != 9 {
		t.Errorf("len(Bundled) = %d, want 9", len(Bundled))
	}
	for i, f := range Bundled {
		if f == "Roboto Slab" && (i == 0 || Bundled[i-1] != "Montserrat") {
			t.Errorf("Roboto Slab at index %d, want directly after Montserrat", i)
		}
	}
}

// TestAssetPathHashes pins the committed hashes in fontAssets to the bytes of
// the embedded files: replacing a font without updating its hash (and the
// file name build-webapp.sh derives) fails here.
func TestAssetPathHashes(t *testing.T) {
	for family, b := range Files {
		sum := sha256.Sum256(b)
		want := hex.EncodeToString(sum[:])[:12]
		p, ok := AssetPath(family)
		if !ok {
			t.Errorf("%s: AssetPath returned ok=false", family)
			continue
		}
		if !strings.HasPrefix(p, "fonts/") || !strings.HasSuffix(p, ".ttf") {
			t.Errorf("%s: bad path %q", family, p)
			continue
		}
		name := strings.TrimPrefix(p, "fonts/")
		name = strings.TrimSuffix(name, ".ttf")
		parts := strings.Split(name, ".")
		if len(parts) != 2 {
			t.Errorf("%s: path %q not of form base.hash.ttf", family, p)
			continue
		}
		if parts[1] != want {
			t.Errorf("%s: hash = %s, want %s", family, parts[1], want)
		}
	}
	if _, ok := AssetPath("Not A Font"); ok {
		t.Error("AssetPath returned ok=true for an unknown family")
	}
}
