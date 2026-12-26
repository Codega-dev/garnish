package schemaadmin

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestNewDerivesOrigin checks the client keeps only scheme+host from the
// app-settings server URL (which points at the GraphQL path).
func TestNewDerivesOrigin(t *testing.T) {
	c, err := New("http://localhost:8080/query", "tok")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if c.BaseURL != "http://localhost:8080" {
		t.Fatalf("BaseURL = %q, want http://localhost:8080", c.BaseURL)
	}
}

func TestNewRejectsBadURL(t *testing.T) {
	if _, err := New("localhost:8080", "tok"); err == nil {
		t.Fatal("New accepted a URL with no scheme")
	}
}

// TestApplySendsTokenAndBody asserts the request carries the bearer token and
// the {dsl, allowDestructive} body, and that the Result decodes.
func TestApplySendsTokenAndBody(t *testing.T) {
	var gotAuth, gotPath string
	var gotBody request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &gotBody)
		_ = json.NewEncoder(w).Encode(Result{
			Steps:    []Step{{Description: "create table widgets", SQL: "create table ..."}},
			Reloaded: true,
		})
	}))
	defer srv.Close()

	c, err := New(srv.URL, "s3cret")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	res, err := c.Apply(context.Background(), "table Widgets { id uuid pk }", true)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if gotAuth != "Bearer s3cret" {
		t.Fatalf("Authorization = %q, want Bearer s3cret", gotAuth)
	}
	if gotPath != "/schema/apply" {
		t.Fatalf("path = %q, want /schema/apply", gotPath)
	}
	if !gotBody.AllowDestructive || gotBody.DSL == "" {
		t.Fatalf("body = %+v, want DSL set + AllowDestructive true", gotBody)
	}
	if !res.Reloaded || len(res.Steps) != 1 {
		t.Fatalf("result = %+v, want reloaded with 1 step", res)
	}
}

// TestApplyDestructiveRefused maps the server's 423 into a clear error that
// points the user at the allow-destructive toggle.
func TestApplyDestructiveRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusLocked)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "would drop table widgets"})
	}))
	defer srv.Close()

	c, _ := New(srv.URL, "tok")
	_, err := c.Apply(context.Background(), "table X { id uuid pk }", false)
	if err == nil {
		t.Fatal("Apply returned nil error for a 423")
	}
	if !strings.Contains(err.Error(), "allow destructive") {
		t.Fatalf("error %q should mention the allow-destructive toggle", err)
	}
}

// TestPostRequiresToken fails fast before any network call when the token is
// blank — the settings page surfaces this as "set the schema admin token".
func TestPostRequiresToken(t *testing.T) {
	c := &Client{BaseURL: "http://example.invalid", HTTP: http.DefaultClient}
	if _, err := c.Plan(context.Background(), "table X { id uuid pk }"); err == nil {
		t.Fatal("Plan with no token should error before dialing")
	}
}

// TestFragmentsListsRows decodes GET /schema/fragments: each row carries its
// text plus whether the caller may alter it.
func TestFragmentsListsRows(t *testing.T) {
	gid := "G"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/schema/fragments" {
			t.Errorf("path = %q, want /schema/fragments", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer s3cret" {
			t.Errorf("Authorization = %q, want Bearer s3cret", got)
		}
		_ = json.NewEncoder(w).Encode([]FragmentInfo{
			{Name: "core", Kind: "core", DSL: "table Groups { id uuid pk }\n", CanAlter: false},
			{Name: "group:G", Kind: "group", GroupID: &gid, DSL: "table Orders { id uuid pk }\n", CanAlter: true},
		})
	}))
	defer srv.Close()

	c, err := New(srv.URL, "s3cret")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	frags, err := c.Fragments(context.Background())
	if err != nil {
		t.Fatalf("Fragments: %v", err)
	}
	if len(frags) != 2 {
		t.Fatalf("fragments = %+v, want 2 rows", frags)
	}
	if frags[0].Name != "core" || frags[0].CanAlter {
		t.Errorf("core row = %+v, want CanAlter=false", frags[0])
	}
	if frags[1].Name != "group:G" || !frags[1].CanAlter {
		t.Errorf("group row = %+v, want CanAlter=true", frags[1])
	}
	if frags[1].GroupID == nil || *frags[1].GroupID != "G" {
		t.Errorf("group row GroupID = %v, want G", frags[1].GroupID)
	}
}

// TestFragmentsRequiresToken fails fast when the token is blank, like Plan.
func TestFragmentsRequiresToken(t *testing.T) {
	c := &Client{BaseURL: "http://example.invalid", HTTP: http.DefaultClient}
	if _, err := c.Fragments(context.Background()); err == nil {
		t.Fatal("Fragments with no token should error before dialing")
	}
}

// TestFragmentDSLPicksNamedText reads one fragment's DSL out of the listing,
// and misses rather than guesses when the name isn't there.
func TestFragmentDSLPicksNamedText(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]FragmentInfo{
			{Name: "core", Kind: "core", DSL: "table Groups { id uuid pk }\n"},
			{Name: "group:G", Kind: "group", DSL: "table Orders { id uuid pk }\n", CanAlter: true},
		})
	}))
	defer srv.Close()

	c, err := New(srv.URL, "tok")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	dsl, err := c.FragmentDSL(context.Background(), "group:G")
	if err != nil {
		t.Fatalf("FragmentDSL: %v", err)
	}
	if !strings.Contains(dsl, "table Orders") {
		t.Fatalf("FragmentDSL = %q, want the group fragment's text", dsl)
	}
	if _, err := c.FragmentDSL(context.Background(), "group:H"); err == nil {
		t.Fatal("FragmentDSL returned nil error for an unknown fragment")
	}
}

// TestPlanInFragmentSendsFragment asserts the fragment scopes Plan: the body
// carries {dsl, fragment}, and ApplyInFragment adds allowDestructive.
func TestPlanInFragmentSendsFragment(t *testing.T) {
	var planBody, applyBody request
	mux := http.NewServeMux()
	mux.HandleFunc("/schema/plan", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &planBody)
		_ = json.NewEncoder(w).Encode(Result{NoOp: true})
	})
	mux.HandleFunc("/schema/apply", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &applyBody)
		_ = json.NewEncoder(w).Encode(Result{Reloaded: true})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	c, err := New(srv.URL, "tok")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := c.PlanInFragment(context.Background(), "table Orders { id uuid pk }\n", "group:G"); err != nil {
		t.Fatalf("PlanInFragment: %v", err)
	}
	if planBody.Fragment != "group:G" || planBody.DSL == "" {
		t.Fatalf("plan body = %+v, want DSL set + Fragment group:G", planBody)
	}
	if _, err := c.ApplyInFragment(context.Background(), "table Orders { id uuid pk }\n", "group:G", true); err != nil {
		t.Fatalf("ApplyInFragment: %v", err)
	}
	if applyBody.Fragment != "group:G" || !applyBody.AllowDestructive || applyBody.DSL == "" {
		t.Fatalf("apply body = %+v, want DSL + Fragment + AllowDestructive", applyBody)
	}
}

// deadlineTransport records how long each request was given.
type deadlineTransport struct{ left time.Duration }

func (d *deadlineTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	at, _ := r.Context().Deadline()
	d.left = time.Until(at)
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{}`)), Request: r}, nil
}

// The server can hold an apply for up to 10 minutes while a backup finishes,
// and drops the change if the caller hangs up, so an apply is given longer
// than that. A plan keeps the short limit.
func TestApplyWaitsLongerThanABackup(t *testing.T) {
	c, err := New("http://omni.test/query", "tok")
	if err != nil {
		t.Fatal(err)
	}
	tr := &deadlineTransport{}
	c.HTTP.Transport = tr

	if _, err := c.Apply(t.Context(), "x", false); err != nil || tr.left <= 10*time.Minute {
		t.Errorf("Apply: err %v, given %v, want over 10m", err, tr.left)
	}
	if _, err := c.ApplyInFragment(t.Context(), "x", "git", false); err != nil || tr.left <= 10*time.Minute {
		t.Errorf("ApplyInFragment: err %v, given %v, want over 10m", err, tr.left)
	}
	if _, err := c.Plan(t.Context(), "x"); err != nil || tr.left > defaultTimeout {
		t.Errorf("Plan: err %v, given %v, want at most %v", err, tr.left, defaultTimeout)
	}
}
