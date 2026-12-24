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
)

// installFontLoader wires the browser build's on-demand font fetcher onto reg.
// Each family is fetched from its AssetPath relative to the page origin, with
// a size limit and a timeout, and registered (validated) on success.
func installFontLoader(reg *fontstore.FaceRegistry) {
	if reg == nil {
		return
	}
	reg.SetLoader(func(family string) ([]byte, error) {
		path, ok := fonts.AssetPath(family)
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
	})
}
