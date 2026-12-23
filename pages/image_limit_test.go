package pages

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash/crc32"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/omnifs"
	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
)

// oversizedPNGHeader builds a minimal PNG whose IHDR declares 60000 x 60000
// pixels: enough for DecodeConfig, far over glimmer's MaxImageSide and
// MaxImagePixels, with no pixel data to decode.
func oversizedPNGHeader() []byte {
	const side = 60000
	var buf bytes.Buffer
	buf.Write([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})
	var ihdr [13]byte
	binary.BigEndian.PutUint32(ihdr[0:4], side)
	binary.BigEndian.PutUint32(ihdr[4:8], side)
	ihdr[8] = 8 // bit depth
	ihdr[9] = 2 // color type: truecolor
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(ihdr)))
	buf.Write(lenBuf[:])
	chunk := append([]byte("IHDR"), ihdr[:]...)
	buf.Write(chunk)
	var crcBuf [4]byte
	binary.BigEndian.PutUint32(crcBuf[:], crc32.ChecksumIEEE(chunk))
	buf.Write(crcBuf[:])
	return buf.Bytes()
}

func tinyPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// newImageAssetServer serves the two GraphQL calls FilesFS uses to resolve
// root-level files (the listing and each presigned download URL) plus the
// asset bytes keyed by file id.
func newImageAssetServer(t *testing.T, assets map[string][]byte) string {
	t.Helper()
	var ts *httptest.Server
	ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/asset/") {
			b, ok := assets[strings.TrimPrefix(r.URL.Path, "/asset/")]
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(b)
			return
		}
		if r.URL.Path != "/query" {
			http.NotFound(w, r)
			return
		}
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "filesDownloadURL"):
			id, _ := req.Variables["id"].(string)
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
				"filesDownloadURL": ts.URL + "/asset/" + id,
			}})
		case strings.Contains(req.Query, "files(limit"):
			var files []any
			for id := range assets {
				files = append(files, map[string]any{
					"id":          id,
					"folderId":    "",
					"filename":    id + ".png",
					"confirmedAt": "2026-01-01T00:00:00Z",
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
				"files": files, "folders": []any{},
			}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(ts.Close)
	return ts.URL
}

func pumpImageUntil(t *testing.T, desc string, pump func(), cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if pump != nil {
			pump()
		}
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

// TestOversizedImageIsRefused drives both server decode paths with a PNG
// header declaring 60000 x 60000: the wiki prefetch and the Files-store
// document prefetch must refuse it (leaving the placeholder) while a small
// companion image on the same page still decodes.
func TestOversizedImageIsRefused(t *testing.T) {
	if _, err := canvas.DecodeImage(oversizedPNGHeader()); !errors.Is(err, canvas.ErrImageTooLarge) {
		t.Fatalf("oversized header must be refused by the image limit, got %v", err)
	}
	assets := map[string][]byte{"good": tinyPNG(t), "big": oversizedPNGHeader()}
	base := newImageAssetServer(t, assets)
	cl := gql.New(base+"/query", "k")

	t.Run("wiki", func(t *testing.T) {
		w := unmountAtEnd(t, NewWiki())
		w.imgCache = map[string]image.Image{}
		w.fs = omnifs.NewFilesFS(cl)
		w.client = &wikiClient{}
		w.curSlug = "page"
		body := "![good](good.png)\n\n![big](big.png)\n"
		ed := editors.NewEditorFromSource("wiki-viewer", body, editors.MarkdownFlavor{})
		w.prefetchImages(ed, "page", body, "")
		pumpImageUntil(t, "wiki good image", func() { w.Update() }, func() bool {
			w.imgMu.Lock()
			defer w.imgMu.Unlock()
			return w.imgCache["good.png"] != nil
		})
		w.imgMu.Lock()
		bigCached := w.imgCache["big.png"] != nil
		w.imgMu.Unlock()
		if bigCached || w.loadImage("big.png") != nil {
			t.Fatal("oversized wiki image must be refused and stay a placeholder")
		}
	})

	t.Run("files", func(t *testing.T) {
		ffs := omnifs.NewFilesFS(cl)
		f := &Files{BaseWidget: core.NewBaseWidget("files"), fs: ffs}
		loader := newStoreImageLoader()
		src := "![good](good.png)\n\n![big](big.png)\n"
		ed := editors.NewEditorFromSource("files-ed", src, editors.MarkdownFlavor{})
		f.prefetchDocImages(ed, "page.md", src, loader)
		pumpImageUntil(t, "files good image", ffs.Poll, func() bool {
			loader.mu.Lock()
			defer loader.mu.Unlock()
			return loader.cache["good.png"] != nil
		})
		loader.mu.Lock()
		_, bigCached := loader.cache["big.png"]
		loader.mu.Unlock()
		if bigCached || loader.Load("big.png") != nil {
			t.Fatal("oversized Files-store image must be refused and stay a placeholder")
		}
	})
}
