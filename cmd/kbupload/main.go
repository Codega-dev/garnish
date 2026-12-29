// Command kbupload pushes the local glimmer knowledge-base markdown tree into
// the omni B2-backed Files store, reusing garnish's exact UploadsFS client so the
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
	"github.com/ricochet2200/glimmer/files"
)

// opTimeout bounds how long one UploadsFS round-trip may run without reporting
// completion. It is a variable so tests can shorten it.
var opTimeout = 90 * time.Second

// fileRef and fileEntry alias the glimmer files types the store callbacks use,
// so tests can build a fake store without importing glimmer.
type (
	fileRef   = files.Ref
	fileEntry = files.FileEntry
)

// fileStore is the part of *omnifs.UploadsFS kbupload uses; tests substitute a
// fake.
type fileStore interface {
	Poll()
	ReadDir(p string, ref fileRef, done func([]fileEntry, error))
	WriteFile(p string, data []byte, done func(error))
}

// openStore builds the wiki Files store. It is a variable so tests can swap in
// a fake.
var openStore = func(cfg appsettings.Settings) fileStore {
	return omnifs.NewUploadsFS(gql.New(cfg.ServerURL, cfg.DataToken()))
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, appsettings.Load))
}

// run parses args, performs the requested upload or stale listing, and returns
// the process exit code. It is the testable entry point behind main.
func run(args []string, stdout, stderr io.Writer, loadSettings func() appsettings.Settings) int {
	// Usage: kbupload -root <sourceDir> [-list-stale]
	// Uploads every .md under root, plus images in "<page>.assets" folders, to
	// the wiki folder named by the last part of the Go module's path. Below that
	// folder each page keeps its path from the repository's docs/kb. e.g.
	// kbupload -root docs/kb/pages puts pages/theme.md at /garnish/pages/theme.md.
	flags := flag.NewFlagSet("kbupload", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", "", "source directory inside docs/kb (required)")
	listStale := flags.Bool("list-stale", false, "print server pages under the repository's folder with no local file; changes nothing on the server")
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

	loc, pages, err := planUpload(*root)
	if err != nil {
		fmt.Fprintln(stderr, "kbupload:", err)
		return 1
	}
	destPrefix := "/" + loc.folder

	localRels := make([]string, len(pages))
	for i, pg := range pages {
		localRels[i] = pg.dstRel
	}

	cfg := loadSettings()
	if cfg.DataToken() == "" {
		fmt.Fprintln(stderr, "kbupload: no data token in garnish settings")
		return 1
	}
	fsys := openStore(cfg)

	if *listStale {
		return printStale(fsys, destPrefix, localRels, stdout, stderr)
	}

	fmt.Fprintf(stdout, "wiki folder: %s\n", destPrefix)

	// Prime the cache once. A single ReadDir lists the WHOLE files+folders tree
	// (UploadsFS.ReadDir fetches every row, not just the named directory's, and
	// rebuilds the global path/folder cache), so WriteFile can resolve every
	// folder and find every existing row to replace from this one call. Priming
	// per-target-directory — as this once did — re-fetched the entire catalog
	// once per directory (~160 full list queries per run for the widget tree),
	// which is what made a 3 MB upload move hundreds of MB of list traffic.
	if err := prime(fsys); err != nil {
		fmt.Fprintln(stderr, "kbupload:", err)
		return 1
	}

	uploaded, failed := uploadPages(fsys, *root, destPrefix, pages, stdout)
	fmt.Fprintf(stdout, "\n%d uploaded, %d failed\n", uploaded, failed)
	if failed > 0 {
		return 1
	}
	return 0
}

// repoLocation is where -root sits inside the Go module whose docs/kb holds it.
type repoLocation struct {
	moduleRoot string // directory holding go.mod
	modulePath string // module directive value
	folder     string // wiki folder name: the last part of the module path
	rootRel    string // slash path from docs/kb to root; "" when root is docs/kb
}

// page is one local file and its path relative to the repository's wiki folder.
type page struct {
	src    string // slash path relative to -root
	dstRel string // slash path relative to the wiki folder
}

// planUpload resolves root's module and collects its pages with their wiki
// paths relative to the repository's folder.
func planUpload(root string) (repoLocation, []page, error) {
	loc, err := locateRoot(root)
	if err != nil {
		return repoLocation{}, nil, err
	}
	rels, err := collectPages(root)
	if err != nil {
		return repoLocation{}, nil, err
	}
	pages := make([]page, len(rels))
	for i, rel := range rels {
		pages[i] = page{src: rel, dstRel: path.Join(loc.rootRel, rel)}
	}
	return loc, pages, nil
}

// locateRoot finds the go.mod above root, takes the last part of its module
// path as the wiki folder, and requires root to be docs/kb or below it.
func locateRoot(root string) (repoLocation, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return repoLocation{}, fmt.Errorf("root %q: %w", root, err)
	}
	abs = filepath.Clean(abs)
	dir := abs
	var moduleRoot string
	for {
		info, err := os.Stat(filepath.Join(dir, "go.mod"))
		if err == nil && !info.IsDir() {
			moduleRoot = dir
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return repoLocation{}, fmt.Errorf("root %q is not inside a Go module (no go.mod found above it)", root)
		}
		dir = parent
	}
	modulePath, err := readModulePath(filepath.Join(moduleRoot, "go.mod"))
	if err != nil {
		return repoLocation{}, err
	}
	folder := path.Base(modulePath)
	if folder == "." || folder == "/" || folder == "" {
		return repoLocation{}, fmt.Errorf("module path %q in %s has no folder name", modulePath, filepath.Join(moduleRoot, "go.mod"))
	}
	rel, err := filepath.Rel(moduleRoot, abs)
	if err != nil {
		return repoLocation{}, fmt.Errorf("root %q: %w", root, err)
	}
	relSlash := filepath.ToSlash(rel)
	if relSlash != "docs/kb" && !strings.HasPrefix(relSlash, "docs/kb/") {
		return repoLocation{}, fmt.Errorf("root %q is outside docs/kb in module %s (%s)", root, modulePath, moduleRoot)
	}
	rootRel := strings.TrimPrefix(relSlash, "docs/kb")
	rootRel = strings.TrimPrefix(rootRel, "/")
	return repoLocation{moduleRoot: moduleRoot, modulePath: modulePath, folder: folder, rootRel: rootRel}, nil
}

// readModulePath returns the module path from a go.mod file.
func readModulePath(gomod string) (string, error) {
	data, err := os.ReadFile(gomod)
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", gomod, err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "module" {
			return strings.Trim(fields[1], `"`), nil
		}
	}
	return "", fmt.Errorf("%s has no module directive", gomod)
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
func prime(fsys fileStore) error {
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
func uploadPages(fsys fileStore, root, destPrefix string, pages []page, stdout io.Writer) (uploaded, failed int) {
	for _, pg := range pages {
		dst := path.Join(destPrefix, pg.dstRel)
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(pg.src)))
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
func uploadPage(fsys fileStore, dst string, data []byte) error {
	var werr error
	if err := pump(func(done func()) {
		fsys.WriteFile(dst, data, func(e error) { werr = e; done() })
	}, fsys); err != nil {
		return err
	}
	return werr
}

// printStale prints server pages under destPrefix that have no local file in
// rels (paths relative to destPrefix). It only reads from the server and
// returns 0 unless listing failed.
func printStale(fsys fileStore, destPrefix string, rels []string, stdout, stderr io.Writer) int {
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
func serverFilesUnder(fsys fileStore, destPrefix string) ([]string, error) {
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

// readDirPump reads one server directory through the UploadsFS callback queue.
func readDirPump(fsys fileStore, p string) ([]files.FileEntry, error) {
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

// pump runs start, then drives UploadsFS.Poll (which delivers the done callback on
// the "UI" goroutine) until the callback fires or opTimeout elapses. A timeout
// is returned as an error; the operation's own error is read by the caller
// through the callback.
func pump(start func(done func()), fsys fileStore) error {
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
