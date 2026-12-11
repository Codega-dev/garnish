package pages

import "testing"

// TestAssetPath resolves a page-relative image ref against the page slug's
// directory into a Files-store name-path.
func TestAssetPath(t *testing.T) {
	cases := []struct{ slug, ref, want string }{
		{"widgets/display/alert/outlined", "outlined.assets/base.png", "widgets/display/alert/outlined.assets/base.png"},
		{"widgets/inputs/button/filled", "filled.assets/hover.png", "widgets/inputs/button/filled.assets/hover.png"},
		{"index", "pic.png", "pic.png"},
	}
	for _, c := range cases {
		if got := assetPath(c.slug, c.ref); got != c.want {
			t.Errorf("assetPath(%q,%q) = %q, want %q", c.slug, c.ref, got, c.want)
		}
	}
}

// TestImageRefRe extracts image URLs from markdown and the loader path skips
// remote ones.
func TestImageRefRe(t *testing.T) {
	body := "intro ![base](outlined.assets/base.png) mid ![alt words](sub/dir/x.png) end ![r](https://e.com/z.png)"
	var urls []string
	for _, m := range imageRefRe.FindAllStringSubmatch(body, -1) {
		urls = append(urls, m[1])
	}
	want := []string{"outlined.assets/base.png", "sub/dir/x.png", "https://e.com/z.png"}
	if len(urls) != len(want) {
		t.Fatalf("captured %v, want %v", urls, want)
	}
	for i := range want {
		if urls[i] != want[i] {
			t.Errorf("url[%d] = %q, want %q", i, urls[i], want[i])
		}
	}
}
