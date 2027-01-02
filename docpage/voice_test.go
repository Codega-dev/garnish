package docpage

import "testing"

func TestBestVoice(t *testing.T) {
	voices := []voice{
		{"Anna", "de-DE"},
		{"Monica", "es-ES"},
		{"Paulina", "es-MX"},
		{"Google español", "es-ES"},
		{"Google US English", "en-US"},
		{"Google UK English Female", "en-GB"},
		{"Microsoft Mark - English (United States)", "en-US"},
		{"Microsoft Sonia Online (Natural) - English (United Kingdom)", "en-GB"},
		{"Fil", "fil-PH"},
		{"Samantha", "en_US"},
	}
	for _, tc := range []struct {
		lang string
		edge bool
		want string
	}{
		{"en-GB", false, "Google UK English Female"},
		{"en_us", false, "Google US English"},
		{"en", false, "Google US English"},
		{"en-US", true, "Microsoft Sonia Online (Natural) - English (United Kingdom)"}, // natural before the region
		{"de", false, "Anna"},
		{"de-AT", true, "Anna"},
		{"es-MX", false, "Google español"}, // the better voice before the region
		{"es-MX", true, "Paulina"},
		{"es-AR", true, "Paulina"}, // not one of Spain
		{"es-ES", true, "Monica"},
		{"fi", false, ""}, // fil is another language
		{"", false, ""},
	} {
		got := ""
		if i := bestVoice(voices, tc.lang, tc.edge); i >= 0 {
			got = voices[i].name
		}
		if got != tc.want {
			t.Errorf("%q, edge %v: %q, want %q", tc.lang, tc.edge, got, tc.want)
		}
	}
	if bestVoice(nil, "en", false) != -1 {
		t.Error("a voice out of none")
	}
}
