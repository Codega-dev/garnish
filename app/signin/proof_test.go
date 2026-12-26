//go:build !js

package signin

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// omni answers as the server's /auth/ routes do.
type omni struct {
	*httptest.Server
	ways     string // of /auth/connections
	answer   func(w http.ResponseWriter, redirect string)
	asked    []map[string]string // the bodies of /auth/sign/oidc/start
	bearer   string
	requests atomic.Int32
}

func newOmni(t *testing.T) *omni {
	s := &omni{ways: `{"connections":[{"name":"mail","login":"email"},{"name":"corp","login":"oidc"}]}`}
	s.answer = func(w http.ResponseWriter, redirect string) {
		fmt.Fprintf(w, `{"url":%q}`, s.URL+"/begin?to="+url.QueryEscape(redirect))
	}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.requests.Add(1)
		switch r.URL.Path {
		case "/auth/connections":
			fmt.Fprint(w, s.ways)
		case "/auth/sign/oidc/start":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			s.asked, s.bearer = append(s.asked, body), r.Header.Get("Authorization")
			s.answer(w, body["redirect"])
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *omni) request() ProofRequest {
	return ProofRequest{App: "riki", Origin: s.URL, Key: "the-key"}
}

type outcome struct {
	proof string
	err   error
}

// prove starts a proof whose browser is the test, and answers where the browser was
// sent and what came of it.
func prove(t *testing.T, r ProofRequest) (opened chan string, over chan outcome, cancel func()) {
	t.Helper()
	opened, over = make(chan string, 1), make(chan outcome, 2)
	was := openBrowser
	openBrowser = func(u string) error { opened <- u; return nil }
	cancel = Prove(r, func(proof string, err error) { over <- outcome{proof, err} })
	t.Cleanup(func() { cancel(); openBrowser = was })
	return opened, over, cancel
}

func get[T any](t *testing.T, what string, c chan T) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(10 * time.Second):
		t.Fatalf("no %s", what)
		panic("unreachable")
	}
}

// back is the listener's address in what the browser was sent to.
func back(t *testing.T, opened string) string {
	t.Helper()
	u, err := url.Parse(opened)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query().Get("to")
}

// The proof that comes back is handed over once, and no address keeps it.
func TestProveNatively(t *testing.T) {
	s := newOmni(t)
	opened, over, _ := prove(t, s.request())
	to := back(t, get(t, "browser", opened))
	if s.bearer != "Bearer the-key" || s.asked[0]["connection"] != "corp" {
		t.Errorf("asked %v as %q", s.asked, s.bearer)
	}
	if strings.Contains(to, "the-key") {
		t.Error("the key is in an address")
	}

	// What did not start here is not taken.
	stranger, _ := url.Parse(to)
	stranger.Path = "/cb/somethingelse"
	res, err := http.Get(stranger.String() + "?signing_proof=forged")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound || len(over) != 0 {
		t.Fatalf("a proof from elsewhere: %s, %d outcomes", res.Status, len(over))
	}

	res, err = http.Get(to + "?signing_proof=p1")
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || strings.Contains(res.Request.URL.String(), "p1") || !strings.Contains(string(page), "Close this tab and return to riki") {
		t.Errorf("the last page is %s at %s: %s", res.Status, res.Request.URL, page)
	}
	if got := get(t, "proof", over); got.proof != "p1" || got.err != nil {
		t.Errorf("got %+v", got)
	}
	if res, err := http.Get(to + "?signing_proof=p2"); err == nil {
		res.Body.Close()
	}
	select {
	case again := <-over:
		t.Errorf("told twice: %+v", again)
	case <-time.After(50 * time.Millisecond):
	}
}

// Every refusal is said in words, and what the server or the address held is in none.
func TestProveSaysWhyNot(t *testing.T) {
	for code, want := range map[string]string{
		"SIGNING_DECLINED":          "stopped",
		"SIGNING_IDENTITY_MISMATCH": "another account",
		"SIGNING_NOT_FRESH":         "did not ask you",
		"SIGNING_NOT_ALLOWED":       "may not sign",
		"SIGNING_UNAVAILABLE":       "cannot ask you",
		"SIGNING_FAILED":            "did not work",
		"SOMETHING_NEW":             "did not work",
		"":                          "did not work",
	} {
		s := newOmni(t)
		opened, over, _ := prove(t, s.request())
		res, err := http.Get(back(t, get(t, "browser", opened)) + "?signing_error=" + code)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		got := get(t, "refusal", over)
		if got.proof != "" || got.err == nil || !strings.Contains(got.err.Error(), want) || strings.Contains(got.err.Error(), "SIGNING") {
			t.Errorf("%s: %+v", code, got)
		}
	}
}

// What stops it before the browser opens.
func TestProveBeforeTheBrowser(t *testing.T) {
	status := func(code int, body string) func(http.ResponseWriter, string) {
		return func(w http.ResponseWriter, _ string) { w.WriteHeader(code); fmt.Fprint(w, body) }
	}
	for name, c := range map[string]struct {
		ways   string
		answer func(http.ResponseWriter, string)
		want   string
	}{
		"address not allowed": {answer: status(400, `{"code":"SIGNING_BAD_REQUEST","message":"redirect not allowed"}`), want: "come back to this address"},
		"key over":            {answer: status(401, "unauthorized"), want: "does not know you"},
		"old server":          {answer: status(404, "not found"), want: "cannot ask you"},
		"broken server":       {answer: status(500, "oops"), want: "500"},
		"a strange address":   {answer: status(200, `{"url":"javascript:alert(1)"}`), want: "cannot ask you"},
		"only email":          {ways: `{"connections":[{"name":"mail","login":"email"}]}`, want: "cannot ask you"},
		"several ways":        {ways: `{"connections":[{"name":"a","login":"oidc"},{"name":"b","login":"oidc"}]}`, want: "several ways"},
	} {
		s := newOmni(t)
		if c.ways != "" {
			s.ways = c.ways
		}
		if c.answer != nil {
			s.answer = c.answer
		}
		opened, over, _ := prove(t, s.request())
		if got := get(t, "refusal", over); got.err == nil || !strings.Contains(got.err.Error(), c.want) {
			t.Errorf("%s: %+v", name, got)
		}
		if len(opened) != 0 {
			t.Errorf("%s: a browser opened", name)
		}
	}
	s := newOmni(t)
	r := s.request()
	r.Connection = "b"
	s.ways = ""
	opened, _, _ := prove(t, r)
	get(t, "browser", opened)
	if s.asked[0]["connection"] != "b" {
		t.Errorf("asked %v for the connection that is known", s.asked)
	}
	s.Close()
	_, over, _ := prove(t, s.request())
	if got := get(t, "refusal", over); got.err == nil || !strings.Contains(got.err.Error(), "does not answer") {
		t.Errorf("a server that is away: %+v", got)
	}
}

// After a cancel nothing is told and nothing listens.
func TestProveCancelled(t *testing.T) {
	s := newOmni(t)
	opened, over, cancel := prove(t, s.request())
	to := back(t, get(t, "browser", opened))
	cancel()
	cancel()
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		res, err := http.Get(to + "?signing_proof=late")
		if err != nil {
			break
		}
		res.Body.Close()
		if time.Now().After(end) {
			t.Fatal("it still listens")
		}
	}
	if len(over) != 0 {
		t.Errorf("told %+v", <-over)
	}
}

func TestABrowserThatDoesNotOpen(t *testing.T) {
	s := newOmni(t)
	was := openBrowser
	openBrowser = func(u string) error { return errors.New("cannot run " + u) }
	t.Cleanup(func() { openBrowser = was })
	over := make(chan outcome, 1)
	Prove(s.request(), func(proof string, err error) { over <- outcome{proof, err} })
	if got := get(t, "refusal", over); got.err == nil || !strings.Contains(got.err.Error(), "browser") || strings.Contains(got.err.Error(), "http") {
		t.Errorf("got %+v", got)
	}
}

// A page whose address is not the server's own would get the proof in its query.
func TestAProofStaysOutOfAPagesQuery(t *testing.T) {
	for page, ok := range map[string]bool{
		"http://127.0.0.1:8080/":       true,
		"http://localhost:8080/":       false,
		"http://[::1]:8080/":           false,
		"http://127.0.0.1:9999/":       false,
		"https://wiki.example.com/app": true, // not this computer: always the fragment
	} {
		u, _ := url.Parse(page)
		if err := keepsFragment(u, "http://127.0.0.1:8080/auth/sign/oidc/begin?ticket=t"); (err == nil) != ok {
			t.Errorf("%s: %v", page, err)
		} else if err != nil && strings.Contains(err.Error(), "ticket") {
			t.Errorf("%s: %v names the ticket", page, err)
		}
	}
}
