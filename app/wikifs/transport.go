package wikifs

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"example.com/garnish/app/server/gql"
)

// maxAnswer bounds one plugin answer.
const maxAnswer = 32 << 20

// call POSTs req to /plugin/wiki.<op> on c and decodes the answer into out
// (nil discards it).
//
// **On error:** a wrapped transport or decode failure, or a *PluginError for a
// non-2xx answer.
func (w *WikiFS) call(c conn, op string, req, out any) error {
	return w.callWith(context.Background(), c, op, nil, req, out)
}

// callWith is call under ctx, with extra request headers.
func (w *WikiFS) callWith(ctx context.Context, c conn, op string, header map[string]string, req, out any) error {
	handler := "wiki." + op
	if c.token == "" {
		return fmt.Errorf("%s: %w", handler, ErrSignedOut)
	}
	body, err := json.Marshal(req)
	if err == nil && c.repo != "" {
		body, err = withRepo(body, c.repo)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", handler, err)
	}
	client := w.http
	if op == "improve" {
		client = w.patient
	}
	resp, err := gql.DoRateLimited(ctx, client, func() (*http.Request, error) {
		r, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/plugin/"+handler, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		r.Header.Set("Content-Type", "application/json")
		for k, v := range header {
			r.Header.Set(k, v)
		}
		r.Header.Set("Authorization", "Bearer "+c.token)
		return r, nil
	})
	if err != nil {
		return fmt.Errorf("%s: %w", handler, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return fmt.Errorf("%s: %w", handler, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if resp.StatusCode == http.StatusUnauthorized {
			w.tokenRefused(c.token)
		}
		e := &PluginError{Handler: handler, Status: resp.StatusCode}
		var coded struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		if json.Unmarshal(raw, &coded) == nil && coded.Message != "" {
			e.Code, e.Message = coded.Code, coded.Message
		} else {
			e.Message = strings.TrimSpace(string(raw[:min(len(raw), 4096)]))
		}
		return e
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%s: unreadable answer: %w", handler, err)
	}
	return nil
}
