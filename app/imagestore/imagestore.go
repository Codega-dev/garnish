// Package imagestore persists editor images to local disk and returns a
// reference to embed. It backs editors.Editor.OnInsertImage for pasted /
// added images.
//
// The B2 migration later replaces Local with an uploader that returns a
// remote URL — the editor seam (OnInsertImage: bytes+ext → url) is
// unchanged, so only this package swaps.
//
// **invariant:** none — see individual exported symbols.
package imagestore

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"example.com/garnish/app/projectfs"
)

// Local returns an OnInsertImage function that writes image bytes to an
// assets folder beside the document and returns a DOCUMENT-RELATIVE path
// (forward-slashed, markdown-friendly) — so the reference travels with
// the doc and the filesystem image loader resolves it against the doc's
// directory. docPath is read lazily (a func) so a doc saved after opening
// stores into the right place. An untitled doc (empty path) falls back to
// a temp directory and an absolute path. In the browser both are errors for a
// doc outside projectfs.Root: only this tab would have the image.
func Local(docPath func() string) func(data []byte, ext string) (string, error) {
	return func(data []byte, ext string) (string, error) {
		if ext == "" {
			ext = "png"
		}
		name := fmt.Sprintf("img-%d.%s", time.Now().UnixNano(), ext)

		dp := docPath()
		if projectfs.Supported() && !strings.HasPrefix(dp, projectfs.Root+"/") {
			return "", errors.New("the browser has no folder for this document's images")
		}
		if dp == "" {
			// Untitled buffer: no doc directory to anchor against.
			dir := filepath.Join(os.TempDir(), "garnish-images")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return "", err
			}
			full := filepath.Join(dir, name)
			if err := os.WriteFile(full, data, 0o644); err != nil {
				return "", err
			}
			return filepath.ToSlash(full), nil
		}

		assetsRel := filepath.Base(dp) + ".assets"
		assetsDir := filepath.Join(filepath.Dir(dp), assetsRel)
		if err := os.MkdirAll(assetsDir, 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(assetsDir, name), data, 0o644); err != nil {
			return "", err
		}
		return assetsRel + "/" + name, nil
	}
}
