// Command kbupload pushes the local glimmer knowledge-base markdown tree into
// the omni B2-backed Files store, reusing garnish's exact FilesFS client so the
// presigned-upload + folder-creation behaviour matches the GUI. One-off tool.
package main

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/omnifs"
	"example.com/garnish/app/server/gql"
	"example.com/omni/platform"
	"github.com/ricochet2200/glimmer/files"
)

func main() {
	// Usage: kbupload <sourceDir> [destPrefix]
	// Uploads every .md under sourceDir to the Files store, mirroring the tree
	// under destPrefix (default "/"). e.g. kbupload .../omni/docs/kb /omni puts
	// index.md at /omni/index.md. The destPrefix is a LOGICAL wiki path and is
	// shell-agnostic: normalizeDestPrefix undoes Git Bash's MSYS mangling of a
	// leading "/", so "kbupload docs/kb /" behaves the same in Git Bash,
	// PowerShell, and cmd. (You can also pass it without the leading slash —
	// "designer" — which no shell rewrites.)
	root := `C:\Users\ricoc\Documents\src\glimmer\docs\kb`
	destPrefix := "/"
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	if len(os.Args) > 2 {
		destPrefix = normalizeDestPrefix(os.Args[2], platform.GitBashExePath())
	}

	// Collect every .md under root — plus the screenshots that belong to the
	// wiki pages: images inside a "<page>.assets" directory (the variant-shots
	// convention). Stray images elsewhere in the tree stay local.
	var rels []string
	if err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !uploadable(p) {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rels = append(rels, filepath.ToSlash(rel))
		return nil
	}); err != nil {
		fmt.Fprintln(os.Stderr, "walk:", err)
		os.Exit(1)
	}
	// Parents before children so folder rows exist first; deterministic order.
	sort.Strings(rels)

	cfg := appsettings.Load()
	if cfg.DataToken() == "" {
		fmt.Fprintln(os.Stderr, "no data token in garnish settings")
		os.Exit(1)
	}
	fsys := omnifs.NewFilesFS(gql.New(cfg.ServerURL, cfg.DataToken()))

	// Prime the cache once. A single ReadDir lists the WHOLE files+folders tree
	// (FilesFS.ReadDir fetches every row, not just the named directory's, and
	// rebuilds the global path/folder cache), so WriteFile can resolve every
	// folder and find every existing row to replace from this one call. Priming
	// per-target-directory — as this once did — re-fetched the entire catalog
	// once per directory (~160 full list queries per run for the widget tree),
	// which is what made a 3 MB upload move hundreds of MB of list traffic.
	pump(func(done func()) {
		fsys.ReadDir("/", "", func(_ []files.FileEntry, _ error) { done() })
	}, fsys)

	var failed int
	for _, rel := range rels {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			fmt.Printf("  SKIP %-32s read: %v\n", rel, err)
			failed++
			continue
		}
		dst := path.Join(destPrefix, rel)
		var werr error
		pump(func(done func()) {
			fsys.WriteFile(dst, data, func(e error) { werr = e; done() })
		}, fsys)
		if werr != nil {
			fmt.Printf("  FAIL %-32s %v\n", dst, werr)
			failed++
			continue
		}
		fmt.Printf("  ok   %-32s (%d bytes)\n", dst, len(data))
	}

	fmt.Printf("\n%d uploaded, %d failed\n", len(rels)-failed, failed)
	if failed > 0 {
		os.Exit(1)
	}
}

// normalizeDestPrefix turns the CLI dest-prefix argument into a clean logical
// wiki path ("/", "/designer", …) regardless of the shell it was typed in.
//
// Git Bash's MSYS layer rewrites a leading "/" passed to an external program
// into the Git install root: "/" becomes "C:/Program Files/Git" and "/designer"
// becomes "C:/Program Files/Git/designer". Left alone, that uploads the whole
// tree under a bogus "C:/Program Files/Git/…" folder. PowerShell and cmd pass
// "/" through untouched. We detect the drive-letter mangling and strip the
// install root so every shell produces the same destination.
//
// exePath is Git Bash's EXEPATH value (the Git program dir), passed in by the
// caller; "" means unknown.
func normalizeDestPrefix(arg, exePath string) string {
	p := windowsSlashes(strings.TrimSpace(arg))
	if isWindowsAbs(p) {
		p = stripInstallRoot(p, exePath)
	}
	return "/" + strings.Trim(p, "/")
}

// windowsSlashes turns a Windows path's backslashes into slashes. Not
// filepath.ToSlash: that converts only on a Windows host, and these are
// Windows paths (Git Bash's mangled prefix, its EXEPATH) whatever host reads
// them — under WSL or Linux the backslashes stayed and no root ever matched.
func windowsSlashes(p string) string { return strings.ReplaceAll(p, `\`, "/") }

// isWindowsAbs reports whether p looks like a Windows drive-rooted path
// ("C:/…") — which a logical wiki prefix never is, so its presence means the
// shell mangled a leading "/".
func isWindowsAbs(p string) bool {
	return len(p) >= 3 && p[1] == ':' && (p[2] == '/' || p[2] == '\\') &&
		((p[0] >= 'A' && p[0] <= 'Z') || (p[0] >= 'a' && p[0] <= 'z'))
}

// stripInstallRoot removes the MSYS/Git install root that a mangled leading "/"
// expanded to, recovering the intended logical path. exePath is Git Bash's
// EXEPATH value, passed in by the caller ("" when unknown), pointing at the Git
// program dir ("…/Git/bin" or "…/Git"); a leading "/" maps to that dir or its
// parent, so both are tried (longest first). If the root can't be identified
// the prefix is treated as the wiki root — a drive path is never a valid
// destination — with a hint to avoid the leading slash.
func stripInstallRoot(p, exePath string) string {
	exe := windowsSlashes(strings.TrimRight(exePath, "/\\"))
	var roots []string
	if exe != "" {
		roots = append(roots, exe, path.Dir(exe)) // "…/Git/bin", then "…/Git"
	}
	lp := strings.ToLower(p)
	for _, r := range roots {
		lr := strings.ToLower(r)
		if lr == "" || lr == "." {
			continue
		}
		if lp == lr {
			return "" // arg was exactly "/"
		}
		if strings.HasPrefix(lp, lr+"/") {
			return p[len(lr):] // arg was "/x/y…"
		}
	}
	fmt.Fprintf(os.Stderr, "kbupload: ignoring shell-mangled prefix %q; uploading to wiki root.\n"+
		"  tip: pass the prefix WITHOUT a leading slash (e.g. \"designer\") so Git Bash won't rewrite it.\n", p)
	return ""
}

// uploadable reports whether a file belongs in the wiki upload set: any
// markdown, or an image whose parent directory follows the "<page>.assets"
// convention.
func uploadable(p string) bool {
	ext := strings.ToLower(filepath.Ext(p))
	if ext == ".md" {
		return true
	}
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return strings.HasSuffix(strings.ToLower(filepath.Base(filepath.Dir(p))), ".assets")
	}
	return false
}

// pump runs start, then drives FilesFS.Poll (which delivers the done callback on
// the "UI" goroutine) until the callback fires or a timeout elapses.
func pump(start func(done func()), fsys *omnifs.FilesFS) {
	ch := make(chan struct{}, 1)
	start(func() {
		select {
		case ch <- struct{}{}:
		default:
		}
	})
	deadline := time.Now().Add(90 * time.Second)
	for {
		fsys.Poll()
		select {
		case <-ch:
			return
		default:
		}
		if time.Now().After(deadline) {
			fmt.Fprintln(os.Stderr, "timeout waiting for op")
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
}
