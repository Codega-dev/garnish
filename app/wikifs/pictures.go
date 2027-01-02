package wikifs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/files"
)

// This file moves the bytes of images. The plugin answers short links
// (wiki.image.read, wiki.image.upload) that work for whoever holds them.
//
// **invariant:** a link is used once, by the call that asked for it. It goes with
// no credential, and into no field, log or error.

// ErrTooLarge refuses a stored file above the limit it was read with.
var ErrTooLarge = errors.New("wiki: the file is too large")

// linkSlack is how long before its time a link counts as over: the clocks differ,
// and the request takes its time.
const linkSlack = 10 * time.Second

// link is a short link as the plugin answers one.
type link struct {
	URL     string                         `json:"url"`
	Method  string                         `json:"method"`
	Headers []struct{ Name, Value string } `json:"headers"`
}

// useLink sends body to l with client, or reads it when l has no method.
//
// **On an answer other than 2xx, or a failed connection:** an error that says why
// and not where.
func (w *WikiFS) useLink(ctx context.Context, client *http.Client, l link, body []byte) (*http.Response, error) {
	method := l.Method
	if method == "" {
		method = http.MethodGet
	}
	req, err := http.NewRequestWithContext(ctx, method, l.URL, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("the server answered no usable link")
	}
	for _, h := range l.Headers {
		req.Header.Set(h.Name, h.Value)
	}
	withoutCredentials(req)
	resp, err := client.Do(req)
	if err != nil {
		var at *url.Error
		if errors.As(err, &at) {
			err = at.Err // the rest of it is the link
		}
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		resp.Body.Close()
		return nil, errors.New(resp.Status)
	}
	return resp, nil
}

// readLink reads what is behind a link, limit bytes at most. What may be larger than an
// image gets more time: the client's covers the whole of the transfer.
func (w *WikiFS) readLink(ctx context.Context, at string, limit int64) ([]byte, error) {
	client := w.http
	if limit > maxImageBytes {
		client = w.patient
	}
	resp, err := w.useLink(ctx, client, link{URL: at}, nil)
	if err != nil {
		return nil, fmt.Errorf("wiki file: %w", err)
	}
	defer resp.Body.Close()
	if resp.ContentLength > limit {
		return nil, fmt.Errorf("%w: over %d bytes", ErrTooLarge, limit)
	}
	// Room for all of it at once: a buffer that grows holds a large file twice.
	b := bytes.NewBuffer(make([]byte, 0, max(resp.ContentLength, 0)+bytes.MinRead))
	if _, err = b.ReadFrom(io.LimitReader(resp.Body, limit+1)); err != nil {
		return nil, err
	}
	if int64(b.Len()) > limit {
		return nil, fmt.Errorf("%w: over %d bytes", ErrTooLarge, limit)
	}
	return b.Bytes(), nil
}

// readStored reads a file of the Files store as the caller, with their own grant
// on it.
func (w *WikiFS) readStored(ctx context.Context, c conn, id string, limit int64) ([]byte, error) {
	raw, err := gql.New(c.base+"/query", c.token).Execute(ctx, `query($id: ID!) { filesDownloadURL(id: $id) }`, map[string]any{"id": id})
	if err != nil {
		return nil, fmt.Errorf("wiki file: %w", err)
	}
	var at struct {
		URL string `json:"filesDownloadURL"`
	}
	if err := json.Unmarshal(raw, &at); err != nil {
		return nil, fmt.Errorf("wiki file: %w", err)
	}
	return w.readLink(ctx, at.URL, limit)
}

// readImage reads one page image, nil when the page names a file that is not
// there. A link that is over, or that the storage refuses, is asked for again
// once. A plugin from before links names a file of the Files store instead.
func (w *WikiFS) readImage(ctx context.Context, c conn, ref files.Ref, slug, image string) ([]byte, error) {
	req := map[string]any{"slug": slug, "ref": image, "draft": string(ref)}
	for again := true; ; again = false {
		var at struct {
			URL     string    `json:"url"`
			Expires time.Time `json:"expires_at"`
			FileID  string    `json:"file_id"`
			Missing bool      `json:"missing"`
		}
		if err := w.callWith(ctx, c, "image.read", nil, req, &at); err != nil || at.Missing {
			return nil, err
		}
		if at.URL == "" {
			if at.FileID == "" {
				return nil, nil
			}
			return w.readStored(ctx, c, at.FileID, maxImageBytes)
		}
		if again && !at.Expires.IsZero() && time.Until(at.Expires) < linkSlack {
			continue
		}
		b, err := w.readLink(ctx, at.URL, maxImageBytes)
		if err == nil || !again || errors.Is(err, ErrTooLarge) || ctx.Err() != nil {
			return b, err
		}
	}
}

// AddImage puts data into the draft as an image of page p, and answers the
// reference the page must use, which differs from image when that name was taken.
// It asks for a link (wiki.image.upload), sends the bytes there, and has the
// plugin commit them (wiki.image.save), so the caller needs no grant on Files.
//
// **On a refusal of the upload:** it is sent once more, since the plugin forgets
// uploads when it restarts and a link does not live long.
// **On a plugin from before links:** ErrNoImageLinks, and nothing was sent.
func (v *View) AddImage(p, image, mediaType string, data []byte, done func(ref string, err error)) {
	if v.ref == "" {
		v.w.enqueue(func() { done("", ErrNoDraft) })
		return
	}
	w, c := v.w, v.w.current()
	go func() {
		ref, err := w.addImage(c, v.ref, Slug(cleanPath(p)), image, mediaType, data)
		w.enqueue(func() {
			if !w.bound(c) {
				ref, err = "", ErrServerSwitched
			}
			done(ref, err)
		})
	}()
}

// addImageTime bounds one AddImage: 25 MiB on a slow connection.
const addImageTime = 5 * time.Minute

func (w *WikiFS) addImage(c conn, draft files.Ref, slug, image, mediaType string, data []byte) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), addImageTime)
	defer cancel()
	name := image[strings.LastIndexByte(image, '/')+1:]
	for again := true; ; again = false {
		var up struct {
			link
			Upload string `json:"upload"`
		}
		err := w.callWith(ctx, c, "image.upload", nil, map[string]any{"name": name, "type": mediaType, "size": len(data)}, &up)
		if unknownHandler(err) {
			return "", fmt.Errorf("%w: %w", ErrNoImageLinks, err)
		}
		if err != nil {
			return "", err
		}
		sent, err := w.useLink(ctx, w.http, up.link, data)
		if err != nil {
			if again && ctx.Err() == nil {
				continue
			}
			return "", fmt.Errorf("the picture could not be sent: %w", err)
		}
		sent.Body.Close()
		var saved struct {
			Ref string `json:"ref"`
		}
		err = w.callWith(ctx, c, "image.save", nil, map[string]any{"slug": slug, "ref": image, "upload": up.Upload, "draft": string(draft)}, &saved)
		var refused *PluginError
		if again && errors.As(err, &refused) && refused.Code == codeNotAllowed {
			continue
		}
		if err == nil && saved.Ref == "" {
			err = errors.New("wiki.image.save: the answer names no image")
		}
		return saved.Ref, err
	}
}

// ImportImage has the server get the picture at address, a http or https one, and put
// it into the draft as an image of page p. image is its name without an extension. It
// answers the reference the page must use.
//
// **On a plugin that fetches no pictures:** ErrNoImageLinks, and nothing was made.
func (v *View) ImportImage(p, image, address string, done func(ref string, err error)) {
	if v.ref == "" {
		v.w.enqueue(func() { done("", ErrNoDraft) })
		return
	}
	ask(v.w, "image.import", nil, map[string]any{"slug": Slug(cleanPath(p)), "ref": image, "url": address, "draft": string(v.ref)},
		func(a struct {
			Ref string `json:"ref"`
		}, err error) {
			switch {
			case unknownHandler(err):
				err = fmt.Errorf("%w: %w", ErrNoImageLinks, err)
			case err == nil && a.Ref == "":
				err = errors.New("wiki.image.import: the answer names no image")
			}
			done(a.Ref, err)
		})
}

// unknownHandler reports whether err is a server's answer about a handler its
// plugin does not have. omni looks at the caller's grants first, so whoever has a
// grant for each handler by name is told that they may not, with no code of the
// plugin's.
func unknownHandler(err error) bool {
	var pe *PluginError
	if !errors.As(err, &pe) || pe.Code != "" {
		return false
	}
	return pe.Status == http.StatusServiceUnavailable || pe.Status == http.StatusForbidden || pe.Status == http.StatusNotFound
}
