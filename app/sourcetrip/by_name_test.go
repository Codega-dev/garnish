package sourcetrip

import (
	"testing"

	"github.com/ricochet2200/glimmer/theme"
)

func labelProps(t *testing.T, rhs string) (map[string]any, []Drop) {
	t.Helper()
	call := parseCtorCall(t, `inputs.NewLabel("l", "x")`)
	_, props, drops, err := ParseWithDrops("*inputs.Label", call, []SetterCall{setterCall(t, "TextColor", rhs, true)})
	if err != nil {
		t.Fatalf("ParseWithDrops: %v", err)
	}
	return props, drops
}

func buttonProps(t *testing.T, arg string) (map[string]any, []Drop) {
	t.Helper()
	call := parseCtorCall(t, `inputs.NewButton("b", "x")`)
	_, props, drops, err := ParseWithDrops("*inputs.Button", call, []SetterCall{setterCall(t, "SetStartIcon", arg, false)})
	if err != nil {
		t.Fatalf("ParseWithDrops: %v", err)
	}
	return props, drops
}

func TestTokenColorCallReadsAsColorValue(t *testing.T) {
	for _, tok := range theme.AllColorTokens() {
		got, drops := labelProps(t, "theme.TokenColor(theme.Color"+string(tok)+")")
		if len(drops) != 0 {
			t.Fatalf("%s: drops = %+v", tok, drops)
		}
		want, wdrops := labelProps(t, `theme.ColorValue{Token: "`+string(tok)+`"}`)
		if len(wdrops) != 0 {
			t.Fatalf("%s literal: drops = %+v", tok, wdrops)
		}
		if got["TextColor"] != want["TextColor"] {
			t.Errorf("%s: TextColor = %#v, want %#v", tok, got["TextColor"], want["TextColor"])
		}
	}
}

func TestUnknownTokenColorStaysADrop(t *testing.T) {
	_, drops := labelProps(t, "theme.TokenColor(theme.ColorNoSuchToken)")
	if len(drops) != 1 || drops[0].Reason != DropBadValue {
		t.Fatalf("drops = %+v, want one DropBadValue", drops)
	}
}

func TestThemeIconConstantReadsAsItsName(t *testing.T) {
	props, drops := buttonProps(t, "theme.IconClose")
	if len(drops) != 0 {
		t.Fatalf("drops = %+v", drops)
	}
	if props["IconName"] != "close" {
		t.Fatalf("IconName = %#v", props["IconName"])
	}
}

func TestUnknownThemeConstantStaysADrop(t *testing.T) {
	_, drops := buttonProps(t, "theme.NoSuchIcon")
	if len(drops) != 1 || drops[0].Reason != DropBadValue {
		t.Fatalf("drops = %+v, want one DropBadValue", drops)
	}
}
