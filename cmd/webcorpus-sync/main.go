// Command webcorpus-sync stages the curated web corpus for the search index.
//
// It downloads each docs/webcorpus.yaml seed with conditional GETs
// (If-None-Match / If-Modified-Since from the state file), converts the
// page to markdown, and pushes the whole document to search.index. Chunking
// happens exactly once, server-side, in omni's pipeline.Chunkify —
// sentence-aware 1500-char chunks with breadcrumb prefixes — so garnish
// carries no chunker of its own and no second implementation to drift.
// The server additionally dedupes by content hash, so re-pushes of
// unchanged bytes are no-ops on both ends.
//
// Freshness is a content hash per URL: -check-fresh fails CI when the
// manifest changed without a refreshed state file, mirroring the
// pagetemplates TextHash drift check. Default run is -dry-run (no network):
// it lists the plan.
//
// Usage:
//
//	webcorpus-sync [-manifest docs/webcorpus.yaml] [-state docs/webcorpus-state.json]
//	  [-dry-run] [-check-fresh] [-fetch] [-push] [-repo webcorpus]
package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"example.com/garnish/app/server/gql"
)

// Seed is one crawl entry from the manifest: exactly one page, no
// link-following. Scope creep is what fills an index with nav pages, so
// depth comes from adding entries, never from following links.
type Seed struct {
	URL     string
	Tier    string
	Context string
	License string
	Probes  []string
}

// PageState is the freshness record per URL.
type PageState struct {
	URL          string `json:"url"`
	DocID        string `json:"doc_id"`
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"last_modified,omitempty"`
	ContentHash  string `json:"content_hash"`
	RetrievedAt  string `json:"retrieved_at"`
}

// StateFile maps URL to freshness records.
type StateFile struct {
	Pages map[string]PageState `json:"pages"`
}

func main() {
	manifest := flag.String("manifest", "docs/webcorpus.yaml", "seed manifest")
	state := flag.String("state", "docs/webcorpus-state.json", "freshness state file")
	out := flag.String("out", "", "optional dir to also stage whole-doc .md files for review")
	dry := flag.Bool("dry-run", true, "list the plan without network")
	check := flag.Bool("check-fresh", false, "fail when manifest URLs lack state records")
	fetch := flag.Bool("fetch", false, "download and convert (clears dry-run)")
	push := flag.Bool("push", false, "push converted docs to search.index (implies fetch)")
	repo := flag.String("repo", "webcorpus", "search.index repo_id for pushed docs")
	flag.Parse()
	if *fetch || *push {
		*dry = false
	}

	seeds, err := parseManifest(*manifest)
	if err != nil {
		fmt.Fprintln(os.Stderr, "webcorpus-sync:", err)
		os.Exit(1)
	}
	st := loadState(*state)

	if *check {
		missing := []string{}
		for _, s := range seeds {
			if _, ok := st.Pages[s.URL]; !ok {
				missing = append(missing, s.URL)
			}
		}
		if len(missing) > 0 {
			fmt.Fprintf(os.Stderr, "webcorpus-sync: %d manifest URLs lack state records (run with -fetch):\n", len(missing))
			for _, u := range missing {
				fmt.Fprintln(os.Stderr, "  missing", u)
			}
			os.Exit(1)
		}
		fmt.Printf("webcorpus-sync: fresh — %d seeds all have state\n", len(seeds))
		return
	}

	if *dry {
		fmt.Printf("webcorpus-sync dry-run: %d seeds, no network\n", len(seeds))
		for _, s := range seeds {
			rec, ok := st.Pages[s.URL]
			status := "new"
			if ok {
				status = "cached sha=" + short(rec.ContentHash)
			}
			fmt.Printf("  [%-7s] %-60s probes=%s [%s]\n", s.Tier, s.URL, strings.Join(s.Probes, ","), status)
		}
		return
	}

	client := &http.Client{Timeout: 60 * time.Second}
	var pusher *pusher_
	if *push {
		pusher = &pusher_{client: gql.ClientFromAppSettings(), repo: *repo}
	}
	changed, failed, pushed := 0, 0, 0
	for _, s := range seeds {
		rec := st.Pages[s.URL]
		body, etag, lastMod, notModified, err := fetchSeed(client, s, rec)
		if err != nil {
			fmt.Printf("  FAIL %-60s %v\n", s.URL, err)
			failed++
			continue
		}
		if notModified {
			fmt.Printf("  fresh %-58s sha=%s\n", s.URL, short(rec.ContentHash))
			continue
		}
		_, md, cerr := pageToMarkdown(s.URL, body)
		if cerr != nil {
			fmt.Printf("  FAIL %-60s convert: %v\n", s.URL, cerr)
			failed++
			continue
		}
		sum := contentHash(md)
		if sum == rec.ContentHash {
			fmt.Printf("  fresh %-58s sha=%s (bytes moved, text same)\n", s.URL, short(sum))
			continue
		}
		docID := docIDFor(s.URL)
		if *out != "" {
			if err := writeDoc(*out, docID, s, md); err != nil {
				fmt.Printf("  FAIL %-60s %v\n", s.URL, err)
				failed++
				continue
			}
		}
		if pusher != nil {
			status, chunks, err := pusher.push(context.Background(), s, docID, md)
			if err != nil {
				fmt.Printf("  FAIL %-60s %v\n", s.URL, err)
				failed++
				continue
			}
			fmt.Printf("  ok   %-60s sha=%s server=%s chunks=%d\n", s.URL, short(sum), status, chunks)
			pushed++
		} else {
			fmt.Printf("  ok   %-60s sha=%s (%d chars staged, not pushed)\n", s.URL, short(sum), len(md))
		}
		if st.Pages == nil {
			st.Pages = map[string]PageState{}
		}
		st.Pages[s.URL] = PageState{URL: s.URL, DocID: docID, ETag: etag,
			LastModified: lastMod, ContentHash: sum, RetrievedAt: time.Now().UTC().Format(time.RFC3339)}
		changed++
	}
	if err := saveState(*state, st); err != nil {
		fmt.Fprintln(os.Stderr, "webcorpus-sync:", err)
		os.Exit(1)
	}
	fmt.Printf("webcorpus-sync: %d updated, %d pushed, %d failed, %d seeds\n", changed, pushed, failed, len(seeds))
	if failed > 0 {
		os.Exit(1)
	}
}

// pusher_ posts whole markdown documents to search.index, where the
// server parses, chunks (pipeline.Chunkify), embeds, and writes them.
type pusher_ struct {
	client *gql.Client
	repo   string
}

func (p *pusher_) push(ctx context.Context, s Seed, docID, md string) (string, int, error) {
	raw, err := p.client.PluginCall(ctx, "search.index", map[string]any{
		"repo_id":             p.repo,
		"doc_id":              docID,
		"source_type":         "markdown",
		"context_description": s.Context,
		"content":             md,
		"metadata": map[string]string{
			"path":       s.URL,
			"filename":   docID + ".md",
			"source_url": s.URL,
			"license":    s.License,
		},
	})
	if err != nil {
		return "", 0, err
	}
	var res struct {
		Status string `json:"status"`
		Chunks int    `json:"chunks"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return "", 0, fmt.Errorf("decode index response: %w", err)
	}
	return res.Status, res.Chunks, nil
}

// parseManifest reads the strict subset of YAML docs/webcorpus.yaml uses:
// top-level `- key: value` maps, values scalar or comma lists.
func parseManifest(path string) ([]Seed, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var seeds []Seed
	cur := map[string]string{}
	flush := func() {
		if cur["url"] == "" {
			return
		}
		tier := cur["tier"]
		if tier == "" {
			tier = "content"
		}
		seeds = append(seeds, Seed{
			URL: cur["url"], Tier: tier, Context: cur["context"],
			License: cur["license"], Probes: splitList(cur["probes"]),
		})
		cur = map[string]string{}
	}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), " ")
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if strings.HasPrefix(t, "- ") {
			flush()
			t = strings.TrimSpace(strings.TrimPrefix(t, "-"))
			if t == "" {
				continue
			}
		}
		k, v, ok := strings.Cut(t, ":")
		if !ok {
			continue
		}
		cur[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	flush()
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(seeds) == 0 {
		return nil, fmt.Errorf("no seeds in %s", path)
	}
	return seeds, nil
}

func splitList(v string) []string {
	v = strings.Trim(strings.TrimSpace(v), "[]")
	if v == "" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func loadState(path string) StateFile {
	var st StateFile
	raw, err := os.ReadFile(path)
	if err != nil {
		return StateFile{Pages: map[string]PageState{}}
	}
	if err := json.Unmarshal(raw, &st); err != nil || st.Pages == nil {
		return StateFile{Pages: map[string]PageState{}}
	}
	return st
}

func saveState(path string, st StateFile) error {
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

// fetchSeed GETs one seed, sending conditional headers from the state
// record. It reports notModified on HTTP 304 without reading a body.
func fetchSeed(client *http.Client, s Seed, rec PageState) (body, etag, lastMod string, notModified bool, err error) {
	req, err := http.NewRequest(http.MethodGet, s.URL, nil)
	if err != nil {
		return "", "", "", false, err
	}
	if rec.ETag != "" {
		req.Header.Set("If-None-Match", rec.ETag)
	}
	if rec.LastModified != "" {
		req.Header.Set("If-Modified-Since", rec.LastModified)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", "", false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified {
		return "", rec.ETag, rec.LastModified, true, nil
	}
	if resp.StatusCode/100 != 2 {
		return "", "", "", false, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", "", "", false, err
	}
	return string(raw), resp.Header.Get("ETag"), resp.Header.Get("Last-Modified"), false, nil
}

// docIDFor derives a stable index id from a URL: host + path with
// runs of non-alphanumerics collapsed, capped for filename sanity.
func docIDFor(url string) string {
	var sb strings.Builder
	for _, r := range strings.ToLower(url) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			sb.WriteRune(r)
		default:
			sb.WriteByte('-')
		}
	}
	name := strings.Trim(regexp.MustCompile(`-+`).ReplaceAllString(sb.String(), "-"), "-")
	if len(name) > 80 {
		name = name[:80]
	}
	return name
}

// contentHash is the per-page freshness digest over the converted markdown —
// the webcorpus analogue of pagetemplates.TextHash.
func contentHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func short(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}

// writeDoc stages one whole-document .md for review; chunking is the
// server's job, so exactly one file per seed is written.
func writeDoc(out, docID string, s Seed, md string) error {
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	front := fmt.Sprintf("<!-- source: %s | tier: %s | license: %s -->\n\n", s.URL, s.Tier, s.License)
	return os.WriteFile(filepath.Join(out, docID+".md"), []byte(front+md), 0o644)
}
