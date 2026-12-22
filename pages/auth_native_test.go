package pages

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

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

func TestLoopbackCallbackNeedsNonce(t *testing.T) {
	var opened []string
	prev := openBrowser
	openBrowser = func(u string) error { opened = append(opened, u); return nil }
	t.Cleanup(func() { openBrowser = prev })

	done := make(chan struct{})
	var gotKey string
	var gotErr error
	startLogin("http://example.com", "google", func(key string, err error) {
		gotKey = key
		gotErr = err
		close(done)
	})

	// wait for opener
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && len(opened) == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	base, nonce := parseRedirect(t, opened)
	rightPath := "/cb/" + nonce

	client := &http.Client{Timeout: 2 * time.Second}

	// wrong: bare /cb
	req, _ := http.NewRequest(http.MethodGet, base+"/cb?token=x", nil)
	req.Host = strings.TrimPrefix(base, "http://")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	// wrong: bad nonce
	req, _ = http.NewRequest(http.MethodGet, base+"/cb/wrong?token=x", nil)
	req.Host = strings.TrimPrefix(base, "http://")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	// wrong: foreign Host
	req, _ = http.NewRequest(http.MethodGet, base+rightPath+"?token=x", nil)
	req.Host = "evil.example"
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	// right path: should finish
	req, _ = http.NewRequest(http.MethodGet, base+rightPath+"?token=x", nil)
	req.Host = strings.TrimPrefix(base, "http://")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("onToken not called")
	}
	if gotErr != nil {
		t.Fatalf("unexpected err: %v", gotErr)
	}
	if gotKey != "x" {
		t.Fatalf("got key %q, want x", gotKey)
	}
}

func TestLoopbackCallbackLeavesNoTokenURL(t *testing.T) {
	var opened []string
	prev := openBrowser
	openBrowser = func(u string) error { opened = append(opened, u); return nil }
	t.Cleanup(func() { openBrowser = prev })

	done := make(chan struct{})
	startLogin("http://example.com", "google", func(key string, err error) {
		close(done)
	})

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && len(opened) == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	base, nonce := parseRedirect(t, opened)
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
	resp.Body.Close()
	if strings.Contains(loc, "token") {
		t.Fatalf("location contains token: %s", loc)
	}
	if resp.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", resp.Header.Get("Cache-Control"))
	}
	if resp.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("Referrer-Policy = %q", resp.Header.Get("Referrer-Policy"))
	}

	// follow up
	req2, _ := http.NewRequest(http.MethodGet, loc, nil)
	// ensure host
	if u, _ := url.Parse(loc); u != nil {
		req2.Host = u.Host
	} else {
		req2.Host = host
	}
	resp2, err := client.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	body, _ := io.ReadAll(resp2.Body)
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("follow-up status = %d", resp2.StatusCode)
	}
	if !strings.Contains(string(body), "You're signed in") {
		t.Fatalf("follow-up body missing signed-in page")
	}

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("onToken not called")
	}
}
