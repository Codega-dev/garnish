//go:build !js

package signin

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type openerRecorder struct {
	mu   sync.Mutex
	urls []string
}

func (r *openerRecorder) record(u string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.urls = append(r.urls, u)
	return nil
}

func (r *openerRecorder) list() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.urls...)
}

func parseRedirect(t *testing.T, opened []string) (base, nonce string) {
	t.Helper()
	if len(opened) == 0 {
		t.Fatal("opener not called")
	}
	u, err := url.Parse(opened[0])
	if err != nil {
		t.Fatal(err)
	}
	redir := u.Query().Get("redirect")
	ru, err := url.Parse(redir)
	if err != nil {
		t.Fatal(err)
	}
	base = ru.Scheme + "://" + ru.Host
	nonce = strings.TrimPrefix(ru.Path, "/cb/")
	return
}

func waitOpened(t *testing.T, rec *openerRecorder) []string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if got := rec.list(); len(got) > 0 {
			return got
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("opener not called")
	return nil
}

func TestLoopbackCallbackNeedsNonce(t *testing.T) {
	var rec openerRecorder
	prev := openBrowser
	openBrowser = rec.record
	t.Cleanup(func() { openBrowser = prev })

	var calls atomic.Int32
	done := make(chan struct{}, 4)
	Start(Request{App: "riki", Origin: "http://example.com", Connection: "google"}, func(key string, err error) {
		calls.Add(1)
		done <- struct{}{}
	})

	got := waitOpened(t, &rec)
	base, nonce := parseRedirect(t, got)
	rightPath := "/cb/" + nonce
	host := strings.TrimPrefix(base, "http://")

	client := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse },
		Timeout:       2 * time.Second,
	}
	do := func(path, reqHost string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, base+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = reqHost
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	// Wrong requests must not complete the attempt.
	for _, tc := range []struct {
		name string
		path string
		host string
		want int
	}{
		{"bare /cb", "/cb?token=x", host, http.StatusNotFound},
		{"wrong nonce", "/cb/wrong?token=x", host, http.StatusNotFound},
		{"foreign Host", rightPath + "?token=x", "evil.example", http.StatusForbidden},
	} {
		resp := do(tc.path, tc.host)
		resp.Body.Close()
		if resp.StatusCode != tc.want {
			t.Errorf("%s: status = %d, want %d", tc.name, resp.StatusCode, tc.want)
		}
	}
	if n := calls.Load(); n != 0 {
		t.Fatalf("onToken called %d times by wrong requests, want 0", n)
	}
	select {
	case <-done:
		t.Fatal("onToken called by wrong request")
	default:
	}

	// The attempt is still alive: the right path now completes it.
	resp := do(rightPath+"?token=x", host)
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("right path status = %d, want 303", resp.StatusCode)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("onToken not called")
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("onToken called %d times, want 1", n)
	}

	// A second request to the right path does not fire onToken again.
	resp = do(rightPath+"?token=y", host)
	resp.Body.Close()
	if n := calls.Load(); n != 1 {
		t.Fatalf("onToken called %d times after repeat, want 1", n)
	}
}

func TestLoopbackCallbackLeavesNoTokenURL(t *testing.T) {
	var rec openerRecorder
	prev := openBrowser
	openBrowser = rec.record
	t.Cleanup(func() { openBrowser = prev })

	done := make(chan struct{})
	var gotKey string
	Start(Request{App: "riki", Origin: "http://example.com", Connection: "google"}, func(key string, err error) {
		gotKey = key
		close(done)
	})

	got := waitOpened(t, &rec)
	base, nonce := parseRedirect(t, got)
	rightPath := "/cb/" + nonce
	host := strings.TrimPrefix(base, "http://")

	client := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse },
		Timeout:       2 * time.Second,
	}
	req, _ := http.NewRequest(http.MethodGet, base+rightPath+"?token=x", nil)
	req.Host = host
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303", resp.StatusCode)
	}
	loc := resp.Header.Get("Location")
	if resp.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", resp.Header.Get("Cache-Control"))
	}
	if resp.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("Referrer-Policy = %q", resp.Header.Get("Referrer-Policy"))
	}
	resp.Body.Close()

	lu, err := url.Parse(loc)
	if err != nil {
		t.Fatalf("parse location: %v", err)
	}
	if strings.Contains(loc, "token") || lu.Query().Has("token") {
		t.Fatalf("location contains token: %s", loc)
	}
	if lu.Host != host {
		t.Fatalf("location host = %q, want %q", lu.Host, host)
	}
	if lu.Path != "/done/"+nonce {
		t.Fatalf("location path = %q, want /done/%s", lu.Path, nonce)
	}

	// Follow up to the signed-in page.
	req2, _ := http.NewRequest(http.MethodGet, loc, nil)
	req2.Host = lu.Host
	resp2, err := client.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	body, _ := io.ReadAll(resp2.Body)
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("follow-up status = %d", resp2.StatusCode)
	}
	if resp2.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("follow-up Cache-Control = %q", resp2.Header.Get("Cache-Control"))
	}
	if resp2.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("follow-up Referrer-Policy = %q", resp2.Header.Get("Referrer-Policy"))
	}
	if !strings.Contains(string(body), "You&#39;re signed in. Close this tab and return to riki.") {
		t.Fatalf("follow-up body missing signed-in page")
	}

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("onToken not called")
	}
	if gotKey != "x" {
		t.Fatalf("got key %q, want x", gotKey)
	}
}
