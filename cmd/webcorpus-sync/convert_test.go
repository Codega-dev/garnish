package main

import (
	"strings"
	"testing"
)

const articleHTML = `<!doctype html><html><head><title>Data Tables</title></head><body>` +
	`<nav>skip this nav</nav><script>var x = 1;</script>` +
	`<article><h1>Data Tables</h1><p>Tables support comparison.</p>` +
	`<h2>Tasks</h2><p>Find records, e.g. by filter.</p>` +
	`<table><thead><tr><th>Task</th><th>Approach</th><th>Cost</th><th>Notes</th></tr></thead>` +
	`<tbody><tr><td>Find</td><td>Filter</td><td>Low</td><td>Fast</td></tr>` +
	`<tr><td>Compare</td><td>Sort</td><td>Low</td><td>Easy</td></tr>` +
	`<tr><td>Edit</td><td>Panel</td><td>Med</td><td>Modal</td></tr>` +
	`<tr><td>Act</td><td>Batch</td><td>Med</td><td>Select</td></tr>` +
	`<tr><td>Scan</td><td>Freeze</td><td>Low</td><td>Sticky</td></tr></tbody></table>` +
	`<pre><code>const x = obj.method(arg);</code></pre></article>` +
	`<footer>skip footer</footer></body></html>`

// An article page converts with structure intact: headings as headings,
// tables as tables, fences as fences, chrome gone.
func TestPageToMarkdown_ArticleKeepsStructure(t *testing.T) {
	_, md, err := pageToMarkdown("https://example.com/a", articleHTML)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# Data Tables", "## Tasks", "| Task |", "```", "obj.method"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q:\n%s", want, md)
		}
	}
	for _, gone := range []string{"skip this nav", "var x = 1", "skip footer"} {
		if strings.Contains(md, gone) {
			t.Errorf("chrome leaked into markdown: %q\n%s", gone, md)
		}
	}
}

// An index page is not an article: readability misses and the main-element
// fallback carries it, still as markdown.
func TestPageToMarkdown_IndexFallsBack(t *testing.T) {
	idx := `<!doctype html><html><head><title>Components</title></head><body>` +
		`<nav>nav</nav><main><div><h2>Cards</h2><p>Card summary here.</p></div>` +
		`<div><h2>Tables</h2><p>Table summary here.</p></div></main></body></html>`
	_, md, err := pageToMarkdown("https://example.com/components", idx)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Cards", "Card summary here.", "Tables"} {
		if !strings.Contains(md, want) {
			t.Errorf("fallback markdown missing %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "nav\n") || md == "" {
		t.Errorf("fallback leaked chrome or empty:\n%s", md)
	}
}

// tablesLost fires only when table tags vanish, case-insensitively.
func TestTablesLost(t *testing.T) {
	if !tablesLost("<TABLE><tr><td>x", "<div>x") {
		t.Error("unwrapped table must report loss")
	}
	if tablesLost("<table><tr><td>x", "<div><table><tr><td>x") {
		t.Error("kept table must not report loss")
	}
	if tablesLost("<p>no tables</p>", "<p>no tables</p>") {
		t.Error("tableless pages must not report loss")
	}
}

// Richest-wins: a thin <main> must not shadow a richer <body>.
func TestFallbackMainTakesRichest(t *testing.T) {
	html := `<!doctype html><html><head><title>T</title></head><body>` +
		`<main><p>stub</p></main>` +
		`<div><h2>Cards</h2><p>` + strings.Repeat("Card summary here. ", 40) + `</p></div></body></html>`
	clean, _ := fallbackMain(html)
	if !strings.Contains(stripTags(clean), "Card summary") {
		t.Fatalf("fallback took the stub over the body:\n%s", clean)
	}
}

// A page with nothing convertible fails instead of pushing an empty doc.
func TestPageToMarkdown_EmptyFails(t *testing.T) {
	if _, _, err := pageToMarkdown("https://example.com/e", "<html><body><script>x</script></body></html>"); err == nil {
		t.Fatal("empty page must fail")
	}
}
