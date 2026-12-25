//go:build js

package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"syscall/js"
	"time"

	"example.com/garnish/app/fonts"
	"example.com/garnish/app/fontstore"
	"example.com/garnish/app/localfonts"
)

// installFontLoader wires the browser build's on-demand font fetcher onto reg.
// Local installed fonts are preferred when permission is granted and the
// file is suitable; otherwise the family is fetched from its AssetPath
// relative to the page origin.
func installFontLoader(reg *fontstore.FaceRegistry) {
	if reg == nil {
		return
	}
	reg.SetLoader(func(family string) ([]byte, error) {
		hasAsset := func() bool { _, ok := fonts.AssetPath(family); return ok }()
		download := func(f string) ([]byte, error) {
			path, ok := fonts.AssetPath(f)
			if !ok {
				return nil, fontstore.ErrNoAsset
			}
			origin := js.Global().Get("location").Get("origin").String()
			url := origin + "/" + path
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
			if err != nil {
				return nil, err
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return nil, err
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				return nil, fmt.Errorf("font fetch %s: %s", url, resp.Status)
			}
			const limit = 32 << 20
			data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
			if err != nil {
				return nil, err
			}
			if len(data) > limit {
				return nil, fmt.Errorf("font fetch %s: body exceeds %d bytes", url, limit)
			}
			return data, nil
		}
		if localfonts.Supported() {
			data, err := localfonts.Default.Load(context.Background(), family, hasAsset, download)
			if err == nil && !hasAsset {
				// A family without an asset resolves from the installed
				// files: register its italic file as the italic cut too.
				go func() {
					if ib, ierr := localfonts.Default.LoadItalic(context.Background(), family, false); ierr == nil {
						_ = reg.RegisterItalic(family, ib)
					}
				}()
			}
			return data, err
		}
		return download(family)
	})
}
