// Command kbupload pushes the local glimmer knowledge-base markdown tree into
// the omni B2-backed Files store, reusing garnish's exact FilesFS client so the
// presigned-upload + folder-creation behaviour matches the GUI. One-off tool.
package main

import (
	"flag"
	"fmt"
	"io"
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

// opTimeout bounds how long one FilesFS round-trip may run without reporting
// completion. It is a variable so tests can shorten it.
var opTimeout = 90 * time.Second

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, appsettings.Load))
}

// run parses args, performs the requested upload or stale listing, and returns
// the process exit code. It is the testable entry point behind main.
func run(args []string, stdout, stderr io.Writer, loadSettings func() appsettings.Settings) int {
	// Usage: kbupload -root <sourceDir> [-dest /prefix] [-list-stale]
	// Uploads every .md under root, plus images in "<page>.assets" folders, to
	// the Files store under dest (default "/"). e.g.
	// kbupload -root ../omni/docs/kb -dest /omni puts index.md at /omni/index.md.
	// The dest prefix is a LOGICAL wiki path and is shell-agnostic:
	// normalizeDestPrefix undoes Git Bash's MSYS mangling of a leading "/".
	flags := flag.NewFlagSet("kbupload", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", "", "source directory of markdown files (required)")
	dest := flags.String("dest", "/", "destination prefix in the wiki Files store")
	listStale := flags.Bool("list-stale", false, "print server pages under -dest with no local file; changes nothing on the server")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "kbupload: unexpected arguments: %v\n", flags.Args())
		flags.Usage()
		return 2
	}
	if *root == "" {
		fmt.Fprintln(stderr, "kbupload: -root is required")
		flags.Usage()
		return 2
	}
	destPrefix := normalizeDestPrefix(*dest, platform.GitBashExePath())

	rels, err := collectPages(*root)
	if err != nil {
		fmt.Fprintln(stderr, "kbupload:", err)
		return 1
	}

	cfg := loadSettings()
	if cfg.DataToken() == "" {
		fmt.Fprintln(stderr, "kbupload: no data token in garnish settings")
		return 1
	}
	fsys := omnifs.NewFilesFS(gql.New(cfg.ServerURL, cfg.DataToken()))

	if *listStale {
		return printStale(fsys, destPrefix, rels, stdout, stderr)
	}

	// Prime the cache once. A single ReadDir lists the WHOLE files+folders tree
	// (FilesFS.ReadDir fetches every row, not just the named directory's, and
	// rebuilds the global path/folder cache), so WriteFile can resolve every
	// folder and find every existing row to replace from this one call. Priming
	// per-target-directory — as this once did — re-fetched the entire catalog
	// once per directory (~160 full list queries per run for the widget tree),
	// which is what made a 3 MB upload move hundreds of MB of list traffic.
	if err := prime(fsys); err != nil {
		fmt.Fprintln(stderr, "kbupload:", err)
		return 1
	}

	uploaded, failed := uploadPages(fsys, *root, destPrefix, rels, stdout)
	fmt.Fprintf(stdout, "\n%d uploaded, %d failed\n", uploaded, failed)
	if failed > 0 {
		return 1
	}
	return 0
}

// collectPages walks root and returns the slash-relative paths of every
// uploadable file, sorted so parents precede children. A missing root or a
// root with no markdown is an error.
func collectPages(root string) ([]string, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("root %q: %w", root, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("root %q is not a directory", root)
	}
	var rels []string
	markdown := 0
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
		if strings.EqualFold(filepath.Ext(p), ".md") {
			markdown++
		}
		rels = append(rels, filepath.ToSlash(rel))
		return nil
	}); err != nil {
		return nil, fmt.Errorf("walk %q: %w", root, err)
	}
	if markdown == 0 {
		return nil, fmt.Errorf("root %q contains no markdown files", root)
	}
	sort.Strings(rels)
	return rels, nil
}

// prime fetches the whole server tree once so WriteFile can resolve folders
// and find existing rows from the cache. Any failure of that listing is fatal.
func prime(fsys *omnifs.FilesFS) error {
	var lerr error
	if err := pump(func(done func()) {
		fsys.ReadDir("/", "", func(_ []files.FileEntry, e error) { lerr = e; done() })
	}, fsys); err != nil {
		return fmt.Errorf("listing server files: %w", err)
	}
	if lerr != nil {
		return fmt.Errorf("listing server files: %w", lerr)
	}
	return nil
}

// uploadPages attempts every page and returns the number the server confirmed
// and the number that failed. Failure of one page does not stop the rest.
func uploadPages(fsys *omnifs.FilesFS, root, destPrefix string, rels []string, stdout io.Writer) (uploaded, failed int) {
	for _, rel := range rels {
		dst := path.Join(destPrefix, rel)
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			fmt.Fprintf(stdout, "  FAIL %-32s read: %v\n", dst, err)
			failed++
			continue
		}
		if err := uploadPage(fsys, dst, data); err != nil {
			fmt.Fprintf(stdout, "  FAIL %-32s %v\n", dst, err)
			failed++
			continue
		}
		uploaded++
		fmt.Fprintf(stdout, "  ok   %-32s (%d bytes)\n", dst, len(data))
	}
	return uploaded, failed
}

// uploadPage uploads one page. It returns nil only after the server confirmed
// the write; a timeout, non-success status or other error is returned.
func uploadPage(fsys *omnifs.FilesFS, dst string, data []byte) error {
	var werr error
	if err := pump(func(done func()) {
		fsys.WriteFile(dst, data, func(e error) { werr = e; done() })
	}, fsys); err != nil {
		return err
	}
	return werr
}

// printStale prints server pages under destPrefix that have no local file in
// rels. It only reads from the server and returns 0 unless listing failed.
func printStale(fsys *omnifs.FilesFS, destPrefix string, rels []string, stdout, stderr io.Writer) int {
	local := make(map[string]bool, len(rels))
	for _, rel := range rels {
		local[rel] = true
	}
	serverFiles, err := serverFilesUnder(fsys, destPrefix)
	if err != nil {
		fmt.Fprintln(stderr, "kbupload:", err)
		return 1
	}
	for _, rel := range serverFiles {
		if local[rel] {
			continue
		}
		fmt.Fprintln(stdout, path.Join(destPrefix, rel))
	}
	return 0
}

// serverFilesUnder returns the relative paths of confirmed server files under
// the human destination prefix. Folder FS paths on the server carry id-based
// ltree labels, so the destination folder is located by walking folder names
// from the root and paths are rebuilt from those human names.
func serverFilesUnder(fsys *omnifs.FilesFS, destPrefix string) ([]string, error) {
	entries, err := readDirPump(fsys, "/")
	if err != nil {
		return nil, err
	}
	clientPath := "/"
	for _, seg := range strings.Split(strings.Trim(destPrefix, "/"), "/") {
		if seg == "" {
			continue
		}
		next := ""
		for _, e := range entries {
			if e.IsDir && e.Name == seg {
				next = "/" + strings.Trim(e.Path, "/")
				break
			}
		}
		if next == "" {
			return nil, nil // destination folder does not exist: nothing stale
		}
		clientPath = next
		entries, err = readDirPump(fsys, clientPath)
		if err != nil {
			return nil, err
		}
	}

	var out []string
	var walk func([]files.FileEntry, string) error
	walk = func(list []files.FileEntry, rel string) error {
		for _, e := range list {
			name := path.Join(rel, e.Name)
			if !e.IsDir {
				out = append(out, name)
				continue
			}
			children, err := readDirPump(fsys, "/"+strings.Trim(e.Path, "/"))
			if err != nil {
				return err
			}
			if err := walk(children, name); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(entries, ""); err != nil {
		return nil, err
	}
	sort.Strings(out)
	return out, nil
}

// readDirPump reads one server directory through the FilesFS callback queue.
func readDirPump(fsys *omnifs.FilesFS, p string) ([]files.FileEntry, error) {
	var entries []files.FileEntry
	var derr error
	if err := pump(func(done func()) {
		fsys.ReadDir(p, "", func(e []files.FileEntry, err error) {
			entries, derr = e, err
			done()
		})
	}, fsys); err != nil {
		return nil, err
	}
	return entries, derr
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
// the "UI" goroutine) until the callback fires or opTimeout elapses. A timeout
// is returned as an error; the operation's own error is read by the caller
// through the callback.
func pump(start func(done func()), fsys *omnifs.FilesFS) error {
	ch := make(chan struct{}, 1)
	start(func() {
		select {
		case ch <- struct{}{}:
		default:
		}
	})
	deadline := time.Now().Add(opTimeout)
	for {
		fsys.Poll()
		select {
		case <-ch:
			return nil
		default:
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timeout after %s waiting for server confirmation", opTimeout)
		}
		time.Sleep(15 * time.Millisecond)
	}
}
