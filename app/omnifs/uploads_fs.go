package omnifs

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
)

// UploadsFS is a files.FS backed by the omni server's `file Files` block (B2
// storage via GraphQL at /query). It is the real server client — the byte
// transport is the server's presigned-URL model, so it lives in garnish, not
// glimmer (which never speaks the network).
//
// Unlike the flat Attachments store it replaces, Files rows carry a `folder`
// path column, so UploadsFS presents a real hierarchy: the FS path of a row is
// "/"+folder+"/"+filename (folder "" = root). ReadDir builds each level from
// the scoped file list; WriteFile to "/docs/x.md" sets folder="docs". Group
// scoping is automatic server-side (@scoped filters to the caller's groups),
// so single-group callers need no group handling.
//
//   - ReadDir(p)  -> `files` list, then the direct child files + subfolders of p.
//   - ReadFile    -> `filesDownloadURL(id)` presigned GET, then fetch.
//   - WriteFile   -> `requestUploadFiles` presigned PUT + bytes +
//     `confirmUploadFiles`; any prior row at the same path is deleted, so a
//     save REPLACES (the server has no in-place byte update).
//   - Mkdir       -> writes a hidden ".keep" so the new folder materialises.
//   - Remove      -> `deleteFiles(id)` (a folder removes every row beneath it).
//   - Rename      -> download + re-upload under the new path + delete old.
//
// Each operation runs its round-trips on a background goroutine and delivers
// its done callback + Changes/error broadcasts on the UI goroutine via Poll
// (FileExplorer.Update calls it each frame).
//
// **invariant:** done is invoked exactly once per call, on the UI goroutine
// (drained by Poll); files/byPath are mutated only inside those callbacks.
// **invariant:** byPath maps a live FS file path to the confirmed row backing
// it, so ReadFile/WriteFile/Remove resolve a path to one row.
type UploadsFS struct {
	gql  *gql.Client
	http *http.Client

	changes core.Publisher[files.FSChange]
	errs    core.Publisher[error]

	// UploadKind optionally selects which @storage adapter byte uploads target
	// on a multi-storage file block (e.g. "s3", "cloudinary"). Empty = the
	// block's sole adapter. picker, set via SetPicker, drives AttachReference.
	UploadKind string
	picker     Picker

	mu          sync.Mutex
	pending     []func()
	files       []fileRow           // last fetched scoped file list
	folders     []folderRow         // last fetched Folders rows (the directory tree)
	byPath      map[string]fileMeta // FS file path -> confirmed row
	cachedGroup string              // a group the caller belongs to (folder-create owner)
}

type fileMeta struct {
	id       string
	group    string
	folderID string
	folder   string
	filename string
	mime     string
	size     int64
}

// NewUploadsFS returns a files.FS over the Files GraphQL API reached through c
// (typically gql.ClientFromAppSettings()).
func NewUploadsFS(c *gql.Client) *UploadsFS {
	return &UploadsFS{
		gql:    c,
		http:   &http.Client{Timeout: 60 * time.Second},
		byPath: map[string]fileMeta{},
	}
}

func (f *UploadsFS) Changes() *core.Publisher[files.FSChange] { return &f.changes }

// SubscribeError registers fn for FS operation failures (connection refused,
// GraphQL errors, presigned PUT/GET failures). The FileBrowser drives its
// error banner off this.
func (f *UploadsFS) SubscribeError(fn func(error)) func() { return f.errs.Subscribe(fn) }

// Poll drains callbacks queued by completed background ops. Called on the UI
// goroutine each frame by a bound FileExplorer (data.Poller).
func (f *UploadsFS) Poll() {
	f.mu.Lock()
	q := f.pending
	f.pending = nil
	f.mu.Unlock()
	for _, fn := range q {
		fn()
	}
}

func (f *UploadsFS) enqueue(fn func()) {
	f.mu.Lock()
	f.pending = append(f.pending, fn)
	f.mu.Unlock()
}

// ---- files.FS ----------------------------------------------------------------

func (f *UploadsFS) ReadDir(p string, _ files.Ref, done func([]files.FileEntry, error)) {
	go func() {
		res, err := f.list(context.Background())
		f.enqueue(func() {
			if err != nil {
				done(nil, err)
				f.errs.Publish(err)
				return
			}
			f.cache(res)
			done(f.childrenOf(p), nil)
		})
	}()
}

func (f *UploadsFS) ReadFile(p string, _ files.Ref, done func([]byte, error)) {
	go func() {
		id, ok := f.lookupID(p)
		if !ok {
			f.failBytes(done, fmt.Errorf("files: no file at %q", p))
			return
		}
		url, err := f.downloadURL(context.Background(), id)
		if err != nil {
			f.failBytes(done, err)
			return
		}
		data, err := f.httpGet(url)
		f.enqueue(func() {
			if err != nil {
				f.errs.Publish(err)
			}
			done(data, err)
		})
	}()
}

func (f *UploadsFS) WriteFile(p string, data []byte, done func(error)) {
	folder, filename := splitFSPath(p)
	mimeType := mimeFor(filename)
	go func() {
		ctx := context.Background()
		group := f.groupForFolder(folder)
		folderID, err := f.ensureFolder(ctx, folder, group)
		if err != nil {
			f.fail(done, err)
			return
		}
		old, hadOld := f.existingRow(folderID, filename)
		up, err := f.requestUpload(ctx, uploadReq{filename: filename, folderID: folderID, group: group, mimeType: mimeType, size: int64(len(data)), kind: f.UploadKind})
		if err != nil {
			f.fail(done, err)
			return
		}
		if err := f.uploadBytes(up, filename, mimeType, data); err != nil {
			f.fail(done, err)
			return
		}
		if err := f.confirmUpload(ctx, up.ID, ""); err != nil {
			f.fail(done, err)
			return
		}
		if hadOld && old != up.ID {
			_ = f.deleteFile(ctx, old) // best-effort replace; new row already live
		}
		f.enqueue(func() {
			f.mu.Lock()
			f.byPath[normalizeFS(p)] = fileMeta{id: up.ID, group: group, folderID: folderID, folder: folder, filename: filename, mime: mimeType, size: int64(len(data))}
			f.mu.Unlock()
			done(nil)
			f.changes.Publish(files.FSChange{Kind: files.FSChangeWrite, Path: p})
		})
	}()
}

// UploadBytes synchronously uploads data as a confirmed Files row at
// folder/filename (folder "" = root, no leading slash) and returns the new
// row's id. Unlike WriteFile it blocks the calling goroutine and delivers
// nothing through Poll — for background callers (e.g. voice-recording
// capture) that need the row id rather than FS-change events. It never
// replaces an existing row at the same path.
func (f *UploadsFS) UploadBytes(ctx context.Context, folder, filename, mimeType string, data []byte) (string, error) {
	folder = strings.Trim(folder, "/")
	group := f.groupForFolder(folder)
	folderID, err := f.ensureFolder(ctx, folder, group)
	if err != nil {
		return "", err
	}
	up, err := f.requestUpload(ctx, uploadReq{filename: filename, folderID: folderID, group: group, mimeType: mimeType, size: int64(len(data)), kind: f.UploadKind})
	if err != nil {
		return "", err
	}
	if err := f.uploadBytes(up, filename, mimeType, data); err != nil {
		return "", err
	}
	if err := f.confirmUpload(ctx, up.ID, ""); err != nil {
		return "", err
	}
	return up.ID, nil
}

// UploadToFolder is UploadBytes into a folder that is reused: the folders are read
// first when they are not known yet, since a folder not known to exist would be
// made a second time.
func (f *UploadsFS) UploadToFolder(ctx context.Context, folder, filename, mimeType string, data []byte) (string, error) {
	f.mu.Lock()
	known := f.folders != nil
	f.mu.Unlock()
	if !known {
		res, err := f.list(ctx)
		if err != nil {
			return "", err
		}
		f.cache(res)
	}
	return f.UploadBytes(ctx, folder, filename, mimeType, data)
}

// Mkdir creates the directory (and any missing ancestors) as Folders rows.
func (f *UploadsFS) Mkdir(p string, done func(error)) {
	folder := folderOf(p)
	go func() {
		ctx := context.Background()
		_, err := f.ensureFolder(ctx, folder, f.groupForFolder(folder))
		f.enqueue(func() {
			if err != nil {
				done(err)
				f.errs.Publish(err)
				return
			}
			done(nil)
			f.changes.Publish(files.FSChange{Kind: files.FSChangeReload, Path: ""})
		})
	}()
}

func (f *UploadsFS) Remove(p string, done func(error)) {
	go func() {
		ctx := context.Background()
		fileIDs := f.idsUnder(p)
		folderIDs := f.folderIDsUnder(p) // deepest-first so children go before parents
		if len(fileIDs) == 0 && len(folderIDs) == 0 {
			f.fail(done, fmt.Errorf("files: nothing to remove at %q", p))
			return
		}
		var firstErr error
		for _, id := range fileIDs {
			if err := f.deleteFile(ctx, id); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		for _, id := range folderIDs {
			if err := f.deleteFolder(ctx, id); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		f.enqueue(func() {
			if firstErr != nil {
				done(firstErr)
				f.errs.Publish(firstErr)
				return
			}
			done(nil)
			f.changes.Publish(files.FSChange{Kind: files.FSChangeReload, Path: ""})
		})
	}()
}

func (f *UploadsFS) Rename(oldPath, newPath string, done func(error)) {
	go func() {
		ctx := context.Background()
		moves := f.movesFor(oldPath, newPath)
		if len(moves) == 0 {
			f.fail(done, fmt.Errorf("files: nothing to rename at %q", oldPath))
			return
		}
		var firstErr error
		for _, mv := range moves {
			if err := f.copyFile(ctx, mv.id, mv.dst); err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			_ = f.deleteFile(ctx, mv.id)
		}
		f.enqueue(func() {
			if firstErr != nil {
				done(firstErr)
				f.errs.Publish(firstErr)
				return
			}
			done(nil)
			f.changes.Publish(files.FSChange{Kind: files.FSChangeReload, Path: ""})
		})
	}()
}

// ---- reference (picker) attach -----------------------------------------------

// PickResult is one file a host file picker returns from a cloud provider
// (Google Drive, Dropbox, OneDrive).
type PickResult struct {
	Filename    string
	ExternalKey string // the provider's file ID / share URL
	MimeType    string
	Size        int64
	// Subpath preserves structure when the host expands a picked folder:
	// path of this file relative to the picked folder, e.g.
	// "invoices/2024/report.pdf". Empty = file was picked directly, file
	// lands straight under the AttachReference destination folder.
	Subpath string
}

// Picker opens a provider's native file picker (identified by pickerType, e.g.
// "google-drive") and delivers the chosen files via done. It is host-supplied
// because the picker UI is platform-specific — the Drive/Dropbox/OneDrive JS
// SDKs in a browser/wasm build, or a system-browser OAuth flow on desktop.
//
// The host must enable multiselect and expand a picked folder into its
// contained files before calling done (UploadsFS only knows file rows, not
// provider folders). Each entry's Subpath carries the within-folder path so
// AttachReference can recreate the hierarchy. An empty slice with a nil error
// (picked nothing) is a no-op success.
type Picker func(pickerType string, done func([]PickResult, error))

// SetPicker registers the host picker AttachReference drives.
func (f *UploadsFS) SetPicker(p Picker) { f.picker = p }

// AttachReference registers external cloud-drive files as Files rows without
// any bytes transiting us: it opens the host picker for storage adapter kind
// ("drive"/"dropbox"/"onedrive"), then records each chosen file via
// requestUpload(externalKey) + confirmUpload. folder is the FS folder the
// files are filed under; entries carrying Subpath (host-expanded folder pick)
// land under folder/<subpath dir>, recreating the picked hierarchy. Errors
// (no picker, cancelled, GraphQL) surface via done + the error publisher.
// A partial failure attaches what it can and reports the first error while
// still publishing the successful writes.
func (f *UploadsFS) AttachReference(kind, folder string, done func(error)) {
	if f.picker == nil {
		f.fail(done, fmt.Errorf("files: no picker registered for kind %q", kind))
		return
	}
	group := f.groupForFolder(folder)
	f.picker(pickerTypeFor(kind), func(results []PickResult, perr error) {
		if perr != nil {
			f.fail(done, perr)
			return
		}
		if len(results) == 0 {
			f.enqueue(func() { done(nil) })
			return
		}
		go func() {
			ctx := context.Background()
			var attached []string
			var firstErr error
			for _, res := range results {
				if res.Filename == "" || res.ExternalKey == "" {
					if firstErr == nil {
						firstErr = fmt.Errorf("files: picker returned an entry with no file")
					}
					continue
				}
				destFolder, filename := folder, res.Filename
				if res.Subpath != "" {
					sub := path.Clean(strings.Trim(res.Subpath, "/"))
					if sub != "." && sub != "" {
						if dir := path.Dir(sub); dir != "." && dir != "" {
							destFolder = strings.Trim(strings.Trim(folder, "/")+"/"+dir, "/")
						}
						filename = path.Base(sub)
					}
				}
				if filename == "" || filename == "." || filename == "/" {
					if firstErr == nil {
						firstErr = fmt.Errorf("files: picker returned an entry with no file")
					}
					continue
				}
				mimeType := res.MimeType
				if mimeType == "" {
					mimeType = mimeFor(filename)
				}
				folderID, err := f.ensureFolder(ctx, destFolder, group)
				if err != nil {
					if firstErr == nil {
						firstErr = err
					}
					continue
				}
				up, err := f.requestUpload(ctx, uploadReq{
					filename: filename, folderID: folderID, group: group,
					mimeType: mimeType, size: res.Size, externalKey: res.ExternalKey, kind: kind,
				})
				if err != nil {
					if firstErr == nil {
						firstErr = err
					}
					continue
				}
				if err := f.confirmUpload(ctx, up.ID, res.ExternalKey); err != nil {
					if firstErr == nil {
						firstErr = err
					}
					continue
				}
				attached = append(attached, fsPathOf(destFolder, filename))
			}
			if len(attached) == 0 {
				f.fail(done, firstErr)
				return
			}
			f.enqueue(func() {
				done(firstErr)
				if firstErr != nil {
					f.errs.Publish(firstErr)
				}
				for _, p := range attached {
					f.changes.Publish(files.FSChange{Kind: files.FSChangeWrite, Path: p})
				}
			})
		}()
	})
}

// pickerTypeFor maps a storage @kind to the picker_type the host opens. Only
// "drive" differs from its kind; dropbox/onedrive map 1:1.
func pickerTypeFor(kind string) string {
	if kind == "drive" {
		return "google-drive"
	}
	return kind
}

// ---- tree construction -------------------------------------------------------

// cache stores the latest list and rebuilds the path index. Confirmed rows
// only — in-progress uploads (confirmedAt null) are invisible.
func (f *UploadsFS) cache(res listResult) {
	byPath := make(map[string]fileMeta, len(res.files))
	for _, r := range res.files {
		if r.ConfirmedAt == nil || r.Filename == "" {
			continue
		}
		fol := fileFolderSlash(r)
		byPath[fsPathOf(fol, r.Filename)] = fileMeta{
			id: r.ID, group: r.GroupID, folderID: r.FolderID, folder: fol,
			filename: r.Filename, mime: r.MimeType, size: r.SizeBytes,
		}
	}
	f.mu.Lock()
	f.files = res.files
	f.folders = res.folders
	f.byPath = byPath
	f.mu.Unlock()
}

// childrenOf returns the direct subfolder (from Folders rows) and file (from
// Files rows) entries of folder path p — directories first, then files.
func (f *UploadsFS) childrenOf(p string) []files.FileEntry {
	cur := folderOf(p)
	f.mu.Lock()
	rows := f.files
	folders := f.folders
	f.mu.Unlock()

	var dirEntries, fileEntries []files.FileEntry
	for _, fd := range folders {
		fp := ltreeToSlash(fd.Path)
		if fp != "" && slashDir(fp) == cur {
			name := fd.Name
			if name == "" {
				name = path.Base(fp)
			}
			dirEntries = append(dirEntries, files.FileEntry{Path: "/" + fp, Name: name, IsDir: true})
		}
	}
	for _, r := range rows {
		if r.ConfirmedAt == nil || r.Filename == "" {
			continue
		}
		if fileFolderSlash(r) == cur {
			fileEntries = append(fileEntries, files.FileEntry{
				Path: fsPathOf(cur, r.Filename), Name: r.Filename, Size: r.SizeBytes,
			})
		}
	}
	sort.Slice(dirEntries, func(i, j int) bool {
		return strings.ToLower(dirEntries[i].Name) < strings.ToLower(dirEntries[j].Name)
	})
	sort.Slice(fileEntries, func(i, j int) bool {
		return strings.ToLower(fileEntries[i].Name) < strings.ToLower(fileEntries[j].Name)
	})
	return append(dirEntries, fileEntries...)
}

func (f *UploadsFS) lookupID(p string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, ok := f.byPath[normalizeFS(p)]
	return m.id, ok
}

// existingRow returns the id of the confirmed file row identified by
// (folderID, filename), or ok=false. A file's identity in the store is its
// folder plus its name; matching on that — rather than on the byPath cache
// key, whose folder segment is the server's UUID ltree, not the human name
// path a WriteFile caller passes — lets a name-path writer (e.g. cmd/kbupload)
// find the row it should REPLACE instead of creating a duplicate beside it.
// Requires the file list to be cached (a prior ReadDir); see filesListDoc's
// limit.
func (f *UploadsFS) existingRow(folderID, filename string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.files {
		if r.FolderID == folderID && r.Filename == filename && r.ConfirmedAt != nil {
			return r.ID, true
		}
	}
	return "", false
}

// FetchByNamePaths downloads files addressed by their HUMAN name-path — folder
// NAMES joined by "/" then the filename, e.g. "widgets/display/alert/base.png"
// — the counterpart to ReadFile's server ltree-id path. A single Files listing
// resolves every path's folder (walking parentId→name) and file row
// (folderId+filename), then each is downloaded via a presigned URL. Returns a
// map from the input path to its bytes; a path that doesn't resolve or fails to
// download is simply omitted (a page may reference a missing image — that's not
// fatal to the others). Self-contained (does its own listing), so it needs no
// prior ReadDir. Used by the wiki viewer to load a page's relative image assets.
func (f *UploadsFS) FetchByNamePaths(ctx context.Context, paths []string) map[string][]byte {
	res, err := f.list(ctx)
	if err != nil {
		return nil
	}
	childFolderID := func(parentID, name string) string {
		for i := range res.folders {
			if res.folders[i].ParentID == parentID && res.folders[i].Name == name {
				return res.folders[i].ID
			}
		}
		return ""
	}
	folderIDForDir := func(dir string) (string, bool) {
		id := "" // root
		if dir == "" {
			return id, true
		}
		for _, seg := range strings.Split(dir, "/") {
			id = childFolderID(id, seg)
			if id == "" {
				return "", false
			}
		}
		return id, true
	}
	fileID := func(folderID, name string) (string, bool) {
		for i := range res.files {
			if res.files[i].FolderID == folderID && res.files[i].Filename == name && res.files[i].ConfirmedAt != nil {
				return res.files[i].ID, true
			}
		}
		return "", false
	}

	out := make(map[string][]byte, len(paths))
	for _, p := range paths {
		clean := strings.Trim(p, "/")
		dir, name := "", clean
		if i := strings.LastIndex(clean, "/"); i >= 0 {
			dir, name = clean[:i], clean[i+1:]
		}
		folderID, ok := folderIDForDir(dir)
		if !ok {
			continue
		}
		id, ok := fileID(folderID, name)
		if !ok {
			continue
		}
		url, err := f.downloadURL(ctx, id)
		if err != nil {
			continue
		}
		if b, err := f.httpGet(url); err == nil {
			out[p] = b
		}
	}
	return out
}

// FetchDocRelative downloads a document's image assets addressed RELATIVE to the
// document, e.g. ref "outlined.assets/base.png" for a doc at docFSPath. The
// doc's own path is the server's UUID ltree (not human names), so resolution
// finds the folder that contains the doc, then walks child folders by NAME from
// there to reach each ref's file. Returns a map keyed by the input ref; refs
// that don't resolve or fail to download are omitted. Used by the file-preview
// markdown image loader (the wiki, whose slugs ARE human names, uses
// FetchByNamePaths instead).
func (f *UploadsFS) FetchDocRelative(ctx context.Context, docFSPath string, refs []string) map[string][]byte {
	res, err := f.list(ctx)
	if err != nil {
		return nil
	}
	docDir := strings.Trim(normalizeFS(docFSPath), "/")
	if i := strings.LastIndex(docDir, "/"); i >= 0 {
		docDir = docDir[:i]
	} else {
		docDir = ""
	}
	baseFolderID := ""
	if docDir != "" {
		for i := range res.folders {
			if strings.Trim(ltreeToSlash(res.folders[i].Path), "/") == docDir {
				baseFolderID = res.folders[i].ID
				break
			}
		}
		if baseFolderID == "" {
			return nil // doc's folder not in the listing
		}
	}
	childFolderID := func(parentID, name string) string {
		for i := range res.folders {
			if res.folders[i].ParentID == parentID && res.folders[i].Name == name {
				return res.folders[i].ID
			}
		}
		return ""
	}
	fileID := func(folderID, name string) (string, bool) {
		for i := range res.files {
			if res.files[i].FolderID == folderID && res.files[i].Filename == name && res.files[i].ConfirmedAt != nil {
				return res.files[i].ID, true
			}
		}
		return "", false
	}
	out := make(map[string][]byte, len(refs))
	for _, ref := range refs {
		clean := strings.Trim(path.Clean(ref), "/")
		if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
			continue // stay within the doc's subtree
		}
		dir, name := "", clean
		if i := strings.LastIndex(clean, "/"); i >= 0 {
			dir, name = clean[:i], clean[i+1:]
		}
		folderID, ok := baseFolderID, true
		if dir != "" {
			for _, seg := range strings.Split(dir, "/") {
				folderID = childFolderID(folderID, seg)
				if folderID == "" {
					ok = false
					break
				}
			}
		}
		if !ok {
			continue
		}
		id, found := fileID(folderID, name)
		if !found {
			continue
		}
		url, err := f.downloadURL(ctx, id)
		if err != nil {
			continue
		}
		if b, err := f.httpGet(url); err == nil {
			out[ref] = b
		}
	}
	return out
}

// FetchDocRelativeAsync runs FetchDocRelative off the caller's goroutine and
// delivers the result through the FS's Poll queue (the UI goroutine), so a
// host's completion callback is safe to touch UI state.
func (f *UploadsFS) FetchDocRelativeAsync(ctx context.Context, docFSPath string, refs []string, done func(map[string][]byte)) {
	go func() {
		res := f.FetchDocRelative(ctx, docFSPath, refs)
		f.enqueue(func() { done(res) })
	}()
}

// groupForFolder infers the group_id a new file in folder should belong to by
// inheriting it from the nearest existing file: the folder itself, then each
// ancestor, then any known file. Returns "" when no file is cached yet (cold
// start), in which case the upload omits group_id and the server auto-fills it
// for single-group callers. This is how uploads pick a group without a picker —
// the group follows the directory you save into.
func (f *UploadsFS) groupForFolder(folder string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for cur := folder; ; {
		for _, m := range f.byPath {
			if m.folder == cur && m.group != "" {
				return m.group
			}
		}
		if cur == "" {
			break
		}
		if i := strings.LastIndexByte(cur, '/'); i >= 0 {
			cur = cur[:i]
		} else {
			cur = ""
		}
	}
	// Fall back to any cached file's group (the union has a single membership
	// in the common case anyway).
	for _, m := range f.byPath {
		if m.group != "" {
			return m.group
		}
	}
	return ""
}

// idsUnder returns the row IDs of the file at p, or of every file beneath p
// when p is a folder.
func (f *UploadsFS) idsUnder(p string) []string {
	np := normalizeFS(p)
	f.mu.Lock()
	defer f.mu.Unlock()
	if m, ok := f.byPath[np]; ok {
		return []string{m.id}
	}
	prefix := strings.TrimSuffix(np, "/") + "/"
	var ids []string
	for fp, m := range f.byPath {
		if strings.HasPrefix(fp, prefix) {
			ids = append(ids, m.id)
		}
	}
	return ids
}

type moveOp struct {
	id  string
	dst string
}

// movesFor computes the (rowID -> new FS path) moves a rename implies: one move
// for a file, or one per descendant when oldPath is a folder.
func (f *UploadsFS) movesFor(oldPath, newPath string) []moveOp {
	o, n := normalizeFS(oldPath), normalizeFS(newPath)
	f.mu.Lock()
	defer f.mu.Unlock()
	if m, ok := f.byPath[o]; ok {
		return []moveOp{{id: m.id, dst: n}}
	}
	prefix := strings.TrimSuffix(o, "/") + "/"
	var moves []moveOp
	for fp, m := range f.byPath {
		if strings.HasPrefix(fp, prefix) {
			moves = append(moves, moveOp{id: m.id, dst: n + strings.TrimPrefix(fp, o)})
		}
	}
	return moves
}

// copyFile downloads the bytes of row id and re-uploads them at dst.
func (f *UploadsFS) copyFile(ctx context.Context, id, dst string) error {
	url, err := f.downloadURL(ctx, id)
	if err != nil {
		return err
	}
	data, err := f.httpGet(url)
	if err != nil {
		return err
	}
	folder, filename := splitFSPath(dst)
	group := f.groupForFolder(folder)
	folderID, err := f.ensureFolder(ctx, folder, group)
	if err != nil {
		return err
	}
	up, err := f.requestUpload(ctx, uploadReq{filename: filename, folderID: folderID, group: group, mimeType: mimeFor(filename), size: int64(len(data)), kind: f.UploadKind})
	if err != nil {
		return err
	}
	if err := f.uploadBytes(up, filename, mimeFor(filename), data); err != nil {
		return err
	}
	return f.confirmUpload(ctx, up.ID, "")
}

func (f *UploadsFS) fail(done func(error), err error) {
	f.enqueue(func() {
		done(err)
		f.errs.Publish(err)
	})
}

func (f *UploadsFS) failBytes(done func([]byte, error), err error) {
	f.enqueue(func() {
		done(nil, err)
		f.errs.Publish(err)
	})
}

// ---- GraphQL documents + ops -------------------------------------------------

const (
	// Files carry a folderId FK into the first-class Folders table; folder.path
	// is an Ltree (dot-separated) that maps to a slash FS path. The Folders rows
	// are fetched alongside so the tree shows the full directory hierarchy
	// (including empty folders) and writes can resolve a path to a folder id.
	filesListDoc = `query {
  files(limit: 100000) { id groupId folderId folder { path } filename mimeType sizeBytes confirmedAt }
  folders(limit: 100000) { id groupId parentId name path }
}`

	createFolderDoc = `mutation($input: FoldersCreateInput!) { createFolders(input: $input) { id } }`

	deleteFolderDoc = `mutation($id: ID!) { deleteFolders(id: $id) }`

	filesDownloadDoc = `query($id: ID!) { filesDownloadURL(id: $id) }`

	filesRequestUploadDoc = `mutation($input: RequestUploadFilesInput!) {
  requestUploadFiles(input: $input) {
    id presignedURL method headers { name value } formParams { name value } expiresAt
  }
}`

	filesConfirmDoc = `mutation($id: ID!, $externalKey: String) { confirmUploadFiles(id: $id, externalKey: $externalKey) { id } }`

	filesDeleteDoc = `mutation($id: ID!) { deleteFiles(id: $id) }`
)

type fileRow struct {
	ID          string     `json:"id"`
	GroupID     string     `json:"groupId"`
	FolderID    string     `json:"folderId"`
	Folder      *folderRef `json:"folder"`
	Filename    string     `json:"filename"`
	MimeType    string     `json:"mimeType"`
	SizeBytes   int64      `json:"sizeBytes"`
	ConfirmedAt *string    `json:"confirmedAt"`
}

// folderRef is the nested folder relation on a file — just the Ltree path,
// which maps to a slash FS folder path.
type folderRef struct {
	Path string `json:"path"`
}

// folderRow is a Folders table row: the directory tree the files hang under.
// Path is an Ltree (e.g. "docs.reports"); Name is the display label.
type folderRow struct {
	ID       string `json:"id"`
	GroupID  string `json:"groupId"`
	ParentID string `json:"parentId"`
	Name     string `json:"name"`
	Path     string `json:"path"`
}

// fileFolderSlash returns the slash FS folder path of a file row ("" = root).
func fileFolderSlash(r fileRow) string {
	if r.Folder == nil {
		return ""
	}
	return ltreeToSlash(r.Folder.Path)
}

type uploadResp struct {
	ID           string `json:"id"`
	PresignedURL string `json:"presignedURL"`
	Method       string `json:"method"`
	Headers      []kv   `json:"headers"`
	FormParams   []kv   `json:"formParams"`
}

type kv struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// listResult is one fetch of the scoped file list plus the Folders tree.
type listResult struct {
	files   []fileRow
	folders []folderRow
}

func (f *UploadsFS) list(ctx context.Context) (listResult, error) {
	raw, err := f.gql.Execute(ctx, filesListDoc, nil)
	if err != nil {
		return listResult{}, err
	}
	var out struct {
		Files   []fileRow   `json:"files"`
		Folders []folderRow `json:"folders"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return listResult{}, err
	}
	return listResult{files: out.Files, folders: out.Folders}, nil
}

func (f *UploadsFS) downloadURL(ctx context.Context, id string) (string, error) {
	raw, err := f.gql.Execute(ctx, filesDownloadDoc, map[string]any{"id": id})
	if err != nil {
		return "", err
	}
	var out struct {
		URL string `json:"filesDownloadURL"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	return out.URL, nil
}

// uploadReq is the set of fields a requestUploadFiles call carries.
type uploadReq struct {
	filename, folderID, group, mimeType, externalKey, kind string
	size                                                   int64
}

func (f *UploadsFS) requestUpload(ctx context.Context, r uploadReq) (uploadResp, error) {
	input := map[string]any{"filename": r.filename, "mimeType": r.mimeType, "sizeBytes": r.size}
	if r.folderID != "" {
		input["folderId"] = r.folderID
	}
	if r.group != "" {
		input["groupId"] = r.group
	}
	if r.externalKey != "" {
		input["externalKey"] = r.externalKey
	}
	if r.kind != "" {
		input["kind"] = r.kind
	}
	raw, err := f.gql.Execute(ctx, filesRequestUploadDoc, map[string]any{"input": input})
	if err != nil {
		return uploadResp{}, err
	}
	var out struct {
		Resp uploadResp `json:"requestUploadFiles"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return uploadResp{}, err
	}
	return out.Resp, nil
}

func (f *UploadsFS) confirmUpload(ctx context.Context, id, externalKey string) error {
	vars := map[string]any{"id": id}
	if externalKey != "" {
		vars["externalKey"] = externalKey
	}
	_, err := f.gql.Execute(ctx, filesConfirmDoc, vars)
	return err
}

func (f *UploadsFS) deleteFile(ctx context.Context, id string) error {
	_, err := f.gql.Execute(ctx, filesDeleteDoc, map[string]any{"id": id})
	return err
}

// uploadBytes sends data to a byte-storage backend using the method the server
// chose: presigned PUT (S3/B2) or signed multipart POST (Cloudinary). PICKER
// (reference adapters) carries no bytes and is handled by AttachReference, not
// here.
func (f *UploadsFS) uploadBytes(up uploadResp, filename, mimeType string, data []byte) error {
	switch strings.ToUpper(up.Method) {
	case "", http.MethodPut:
		return f.putBytes(up, mimeType, data)
	case http.MethodPost:
		return f.postBytes(up, filename, mimeType, data)
	default:
		return fmt.Errorf("files: cannot upload bytes via method %q", up.Method)
	}
}

// postBytes performs Cloudinary's signed multipart POST: the returned
// formParams (api_key, timestamp, public_id, signature) plus a "file" part.
func (f *UploadsFS) postBytes(up uploadResp, filename, mimeType string, data []byte) error {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for _, p := range up.FormParams {
		if err := mw.WriteField(p.Name, p.Value); err != nil {
			return err
		}
	}
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		return err
	}
	if _, err := part.Write(data); err != nil {
		return err
	}
	if err := mw.Close(); err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, up.PresignedURL, &body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := f.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("upload POST: %s: %s", resp.Status, strings.TrimSpace(string(b)))
	}
	return nil
}

// putBytes uploads data via a presigned PUT, echoing the signed headers the
// server returned (host is set by the transport).
func (f *UploadsFS) putBytes(up uploadResp, mimeType string, data []byte) error {
	req, err := http.NewRequest(http.MethodPut, up.PresignedURL, bytes.NewReader(data))
	if err != nil {
		return err
	}
	sawContentType := false
	for _, h := range up.Headers {
		if strings.EqualFold(h.Name, "host") {
			continue
		}
		if strings.EqualFold(h.Name, "content-type") {
			sawContentType = true
		}
		req.Header.Set(h.Name, h.Value)
	}
	if !sawContentType && mimeType != "" {
		req.Header.Set("Content-Type", mimeType)
	}
	resp, err := f.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("upload PUT: %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	return nil
}

func (f *UploadsFS) httpGet(url string) ([]byte, error) {
	resp, err := f.http.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download GET: %s", resp.Status)
	}
	return io.ReadAll(resp.Body)
}

// ---- folders -----------------------------------------------------------------

// ensureFolder resolves a slash folder path to its Folders.id, creating the
// folder and any missing ancestors when absent. "" is the root (no folder).
// Creating a folder requires a group (FoldersCreateInput.groupId is NON_NULL);
// group is the caller-inherited group and must be non-empty to create.
func (f *UploadsFS) ensureFolder(ctx context.Context, folder, group string) (string, error) {
	folder = strings.Trim(folder, "/")
	if folder == "" {
		return "", nil
	}
	// The FS paths this store hands out are built from the server's id-based
	// ltree (childrenOf / fileFolderSlash), so an EXISTING folder path resolves
	// by path, never by name — its segments are opaque row-id labels. Treating
	// them as names here silently re-created every ancestor as a folder
	// literally NAMED with an id label and re-homed the saved file there (the
	// "my wiki page turned into hash folders" failure). Resolve the longest
	// existing prefix by path; only the remaining segments — a genuinely new
	// directory, whose leaf is a human name (Mkdir/Rename) — go through the
	// (parent, name) match-or-create below.
	segs := strings.Split(folder, "/")
	parentID := ""
	rest := segs
	for j := len(segs); j > 0; j-- {
		if id := f.folderIDByPath(strings.Join(segs[:j], "/")); id != "" {
			parentID, rest = id, segs[j:]
			break
		}
	}
	for _, seg := range rest {
		// Reuse an existing folder named seg under this parent rather than
		// creating a second one. A folder's identity is (parent, name) — the way
		// a filesystem addresses a directory — so we match the cached rows by
		// name, NOT by the server's id-based ltree path. Matching by that path
		// was the bug behind duplicate folders: a fresh list keys folders by
		// their opaque path, so a lookup by human name always missed and every
		// run re-created the folder. (The server has no name-uniqueness
		// constraint on Folders, so the client must not ask it to create a
		// folder that already exists.)
		if id := f.findChildFolderID(parentID, seg); id != "" {
			parentID = id
			continue
		}
		if group == "" {
			group = f.anyGroup(ctx) // cold start: no file to inherit a group from
		}
		if group == "" {
			return "", fmt.Errorf("files: cannot create folder %q: no group to own it", seg)
		}
		id, err := f.createFolder(ctx, seg, parentID, group)
		if err != nil {
			return "", err
		}
		f.rememberFolder(id, parentID, seg)
		parentID = id
	}
	return parentID, nil
}

// folderIDByPath returns the id of the cached folder whose id-based ltree
// path equals the slash path p, or "". This is how an FS path handed out by
// childrenOf resolves back to its folder row (the path segments are row-id
// labels, not names).
func (f *UploadsFS) folderIDByPath(p string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.folders {
		if f.folders[i].Path != "" && ltreeToSlash(f.folders[i].Path) == p {
			return f.folders[i].ID
		}
	}
	return ""
}

// findChildFolderID returns the id of the folder named name directly under
// parentID (parentID "" = root), or "" if no cached folder matches. Identity is
// (parent, name), so a folder is reused across uploads instead of duplicated.
func (f *UploadsFS) findChildFolderID(parentID, name string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.folders {
		if f.folders[i].Name == name && f.folders[i].ParentID == parentID {
			return f.folders[i].ID
		}
	}
	return ""
}

// rememberFolder records a just-created folder so the next segment, and the next
// ensureFolder call this session, reuse it instead of creating another.
func (f *UploadsFS) rememberFolder(id, parentID, name string) {
	f.mu.Lock()
	f.folders = append(f.folders, folderRow{ID: id, ParentID: parentID, Name: name})
	f.mu.Unlock()
}

func (f *UploadsFS) createFolder(ctx context.Context, name, parentID, group string) (string, error) {
	// path is auto-managed server-side — the ltree materialized path is computed
	// from parent_id + the new row id — so the client sends only name + parent.
	// Sending path here used to be silently overridden by the server hook; it is
	// no longer an accepted input field at all.
	input := map[string]any{"name": name, "groupId": group}
	if parentID != "" {
		input["parentId"] = parentID
	}
	raw, err := f.gql.Execute(ctx, createFolderDoc, map[string]any{"input": input})
	if err != nil {
		return "", err
	}
	var out struct {
		Created struct {
			ID string `json:"id"`
		} `json:"createFolders"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	return out.Created.ID, nil
}

// folderIDsUnder returns the Folders ids of the folder at p and every folder
// beneath it, deepest paths first so a child is deleted before its parent.
func (f *UploadsFS) folderIDsUnder(p string) []string {
	target := folderOf(p)
	if target == "" {
		return nil // never delete the root
	}
	prefix := target + "/"
	f.mu.Lock()
	type fe struct{ path, id string }
	var matches []fe
	for _, fd := range f.folders {
		fp := ltreeToSlash(fd.Path)
		if fp == target || strings.HasPrefix(fp, prefix) {
			matches = append(matches, fe{fp, fd.ID})
		}
	}
	f.mu.Unlock()
	sort.Slice(matches, func(i, j int) bool { return len(matches[i].path) > len(matches[j].path) })
	ids := make([]string, len(matches))
	for i, m := range matches {
		ids[i] = m.id
	}
	return ids
}

func (f *UploadsFS) deleteFolder(ctx context.Context, id string) error {
	_, err := f.gql.Execute(ctx, deleteFolderDoc, map[string]any{"id": id})
	return err
}

// anyGroup returns a group the caller belongs to (the first scoped Groups row),
// cached. Used to own a folder created on a store with no files to inherit a
// group from.
func (f *UploadsFS) anyGroup(ctx context.Context) string {
	f.mu.Lock()
	g := f.cachedGroup
	f.mu.Unlock()
	if g != "" {
		return g
	}
	raw, err := f.gql.Execute(ctx, `query { groups(limit: 1) { id } }`, nil)
	if err != nil {
		return ""
	}
	var out struct {
		Groups []struct {
			ID string `json:"id"`
		} `json:"groups"`
	}
	if json.Unmarshal(raw, &out) == nil && len(out.Groups) > 0 {
		f.mu.Lock()
		f.cachedGroup = out.Groups[0].ID
		f.mu.Unlock()
		return out.Groups[0].ID
	}
	return ""
}

// ltreeToSlash maps a Folders Ltree path ("docs.reports") to a slash FS folder
// path ("docs/reports").
func ltreeToSlash(ltree string) string { return strings.ReplaceAll(ltree, ".", "/") }

// slashDir returns the parent of a slash folder path ("docs/reports" -> "docs",
// "docs" -> "").
func slashDir(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[:i]
	}
	return ""
}

// ---- path helpers ------------------------------------------------------------

// fsPathOf builds the FS path for a (folder, filename); folder "" is the root.
func fsPathOf(folder, filename string) string {
	if folder == "" {
		return "/" + filename
	}
	return "/" + folder + "/" + filename
}

// splitFSPath splits an FS file path into (folder, filename); folder "" = root.
func splitFSPath(p string) (string, string) {
	p = normalizeFS(p)
	filename := path.Base(p)
	folder := strings.Trim(path.Dir(p), "/")
	if folder == "." {
		folder = ""
	}
	return folder, filename
}

// folderOf returns the folder value a directory FS path denotes ("" = root).
func folderOf(p string) string { return strings.Trim(normalizeFS(p), "/") }

func normalizeFS(p string) string {
	if p == "" || p == "." {
		return "/"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return path.Clean(p)
}

// mimeFor guesses a Content-Type from a filename extension; requestUpload
// requires a non-empty mimeType. Defaults to text/plain since the browser
// edits text.
func mimeFor(name string) string {
	if m := mime.TypeByExtension(path.Ext(name)); m != "" {
		return m
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".md", ".markdown":
		return "text/markdown"
	case ".go":
		return "text/x-go"
	default:
		return "text/plain"
	}
}
