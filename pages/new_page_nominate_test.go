package pages

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/expert"
	"github.com/ricochet2200/glimmer/inputs"
)

// pluginServer serves search.query with canned hits (recording the pinned
// URLs the request carried) and mci.nominate with the canned nomination —
// the two omni handlers the clarify flow touches, routed by path like the
// real server routes them.
func pluginServer(t *testing.T, hits []searchHit, gotURLs *[]any) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/plugin/mci.nominate":
			_, _ = w.Write([]byte(nominationContent))
		case "/plugin/search.query":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			*gotURLs = body["urls"].([]any)
			out, _ := json.Marshal(map[string]any{"results": hits})
			_, _ = w.Write(out)
		default:
			t.Errorf("plugin path = %s", r.URL.Path)
			_, _ = w.Write([]byte(`{}`))
		}
	}))
}

const nominationContent = `{"features":["Asset register with depreciation","Planned-vs-actual budget"],"sources":["https://docs.example.com/books","https://hig.example.com/tables"]}`

// TestNominateViaOmniSkipsWithNothingConfigured: no omni server —
// nothing to call, so no nomination.
func TestNominateViaOmniSkipsWithNothingConfigured(t *testing.T) {
	nom, ok := nominateViaOmni(context.Background(), appsettings.Settings{}, "x")
	if ok {
		t.Error("no configured path must mean no nomination")
	}
	if nom.Features != nil {
		t.Errorf("features = %v, want none", nom.Features)
	}
}

// TestNominateViaOmniUsesTheHandler pins the cross-boundary path: brief
// goes to mci.nominate over omni, and verified sources survive.
func TestNominateViaOmniUsesTheHandler(t *testing.T) {
	var gotURLs []any
	pluginSrv := pluginServer(t, []searchHit{{URL: "https://docs.example.com/books"}}, &gotURLs)
	defer pluginSrv.Close()

	cfg := appsettings.Settings{ServerURL: pluginSrv.URL + "/query"}
	nom, ok := nominateViaOmni(context.Background(), cfg, "bookkeeping: assets")
	if !ok {
		t.Fatal("omni nominate should succeed")
	}
	if len(nom.Features) != 2 {
		t.Errorf("features = %v", nom.Features)
	}
	if len(nom.Sources) != 1 || nom.Sources[0] != "https://docs.example.com/books" {
		t.Errorf("sources = %v, want the verified URL only", nom.Sources)
	}
	if len(gotURLs) != 2 {
		t.Errorf("search was not pinned to both nominated URLs: %v", gotURLs)
	}
}

// TestNominateViaOmniFallsBack keeps an unknown handler from sinking the
// turn: the clarify turn simply proceeds without a nomination.
func TestNominateViaOmniFallsBack(t *testing.T) {
	pluginSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`unknown handler`))
	}))
	defer pluginSrv.Close()

	cfg := appsettings.Settings{ServerURL: pluginSrv.URL + "/query"}
	if _, ok := nominateViaOmni(context.Background(), cfg, "x"); ok {
		t.Error("an unknown handler must mean no nomination")
	}
}

func TestParseNominationShapes(t *testing.T) {
	for name, text := range map[string]string{
		"bare":   nominationContent,
		"fenced": "```json\n" + nominationContent + "\n```",
	} {
		nom, ok := parseNomination(text)
		if !ok || len(nom.Features) != 2 {
			t.Errorf("%s: ok=%v nom=%+v", name, ok, nom)
		}
	}
	for name, text := range map[string]string{
		"empty":   `{"features":[]}`,
		"garbage": "nope",
	} {
		if _, ok := parseNomination(text); ok {
			t.Errorf("%s: must not parse", name)
		}
	}
}

// TestClarifyFirstTurnCarriesNomination pins list-then-ask: the first
// clarify turn presents candidate features before any questions.
func TestClarifyFirstTurnCarriesNomination(t *testing.T) {
	d := newPicker(t)
	d.loadSettings = testSettings
	d.nominate = func(_ context.Context, _ appsettings.Settings, brief string) (expert.Nomination, bool) {
		if brief != "bookkeeping: assets" {
			t.Errorf("nominate brief = %q", brief)
		}
		return expert.Nomination{
			Features: []string{"Asset register with depreciation"},
			Sources:  []string{"https://docs.example.com/books"},
		}, true
	}
	var gotSystem string
	d.chatRun = func(_ context.Context, _ []clarifyMessage, task, system string) (string, error) {
		gotSystem = system
		return "Which of these should the build include?", nil
	}
	d.submitClarify("bookkeeping: assets")
	waitClarify(t, d)
	for _, want := range []string{"Asset register with depreciation", "https://docs.example.com/books", "include or exclude"} {
		if !strings.Contains(gotSystem, want) {
			t.Errorf("first-turn system missing %q:\n%s", want, gotSystem)
		}
	}
}

// TestClarifyAskFirstOffersWithoutSpending pins the spend gate: with
// ExpertAskFirst set, the first turn runs nomination-free and offers the
// fetch instead.
func TestClarifyAskFirstOffersWithoutSpending(t *testing.T) {
	d := newPicker(t)
	d.loadSettings = func() appsettings.Settings { return appsettings.Settings{ExpertAskFirst: true} }
	nominateCalls := 0
	d.nominate = func(context.Context, appsettings.Settings, string) (expert.Nomination, bool) {
		nominateCalls++
		return expert.Nomination{}, false
	}
	var gotSystem string
	d.chatRun = func(_ context.Context, _ []clarifyMessage, task, system string) (string, error) {
		gotSystem = system
		return "What kind of books?", nil
	}
	d.submitClarify("bookkeeping: assets")
	waitClarify(t, d)
	if nominateCalls != 0 {
		t.Errorf("ask-first must spend nothing unprompted, got %d nomination calls", nominateCalls)
	}
	if gotSystem != clarifySystem {
		t.Errorf("first turn should run on the bare clarify prompt")
	}
	msgs := d.chat.Messages()
	if len(msgs) != 3 || msgs[2].Role != inputs.ChatRoleAssistant || !strings.Contains(msgs[2].Text, "suggest") {
		t.Errorf("thread should end with the suggest offer: %+v", msgs)
	}
}

// TestSuggestTriggerFetches pins the explicit buy: "suggest" spends one
// nomination on the thread's original ask.
func TestSuggestTriggerFetches(t *testing.T) {
	d := newPicker(t)
	d.loadSettings = func() appsettings.Settings { return appsettings.Settings{ExpertAskFirst: true} }
	var gotBrief, gotSystem string
	d.nominate = func(_ context.Context, _ appsettings.Settings, brief string) (expert.Nomination, bool) {
		gotBrief = brief
		return expert.Nomination{Features: []string{"Asset register"}, Sources: nil}, true
	}
	d.chatRun = func(_ context.Context, _ []clarifyMessage, _, system string) (string, error) {
		gotSystem = system
		return "Here is the list.", nil
	}
	d.submitClarify("bookkeeping: assets")
	waitClarify(t, d)
	d.submitClarify("suggest")
	waitClarify(t, d)
	if gotBrief != "bookkeeping: assets" {
		t.Errorf("nominate brief = %q, want the thread's original ask", gotBrief)
	}
	if !strings.Contains(gotSystem, "Asset register") {
		t.Errorf("suggest turn should carry the nomination:\n%s", gotSystem)
	}
}

// TestClarifyLaterTurnsSkipNomination keeps refinement chat cheap: only
// the opening turn pays for a nomination.
func TestClarifyLaterTurnsSkipNomination(t *testing.T) {
	d := newPicker(t)
	d.loadSettings = testSettings
	nominateCalls := 0
	d.nominate = func(context.Context, appsettings.Settings, string) (expert.Nomination, bool) {
		nominateCalls++
		return expert.Nomination{}, false
	}
	var systems []string
	d.chatRun = func(_ context.Context, _ []clarifyMessage, _, system string) (string, error) {
		systems = append(systems, system)
		return "reply", nil
	}
	d.submitClarify("bookkeeping: assets")
	waitClarify(t, d)
	d.submitClarify("just the asset register")
	waitClarify(t, d)
	if nominateCalls != 1 {
		t.Errorf("nomination ran %d times for 2 turns, want 1", nominateCalls)
	}
	if len(systems) != 2 || systems[1] != clarifySystem {
		t.Errorf("second turn should run on the bare clarify prompt: %q", systems)
	}
}
