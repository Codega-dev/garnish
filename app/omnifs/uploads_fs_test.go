package omnifs

import (
	"context"
	"encoding/json"
	"example.com/garnish/internal/testwait"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/files"
)

// mockFilesServer is a stateful stand-in for omni's /query plus the presigned
// blob URLs. It keeps a file "table" so write→list round-trips behave like the
// real server (a freshly uploaded row shows up in the next list).
type mockFilesServer struct {
	mu            sync.Mutex
	rows          map[string]*mockRow
	folders       map[string]string // slash folder path -> folder id
	folderPathOf  map[string]string // folder id -> slash path
	blobs         map[string][]byte
	seq           int
	folderSeq     int
	url           string
	postSawAPIKey bool
}

type mockRow struct {
	id, group, folder, filename, mime, externalKey string
	size                                           int64
	confirmed                                      bool
}

// ensureMockFolder registers a slash folder path (and its ancestors) as Folders
// rows, returning the leaf folder's id. Caller holds m.mu.
func (m *mockFilesServer) ensureMockFolder(slash string) string {
	slash = strings.Trim(slash, "/")
	if slash == "" {
		return ""
	}
	if id, ok := m.folders[slash]; ok {
		return id
	}
	m.ensureMockFolder(slashDir(slash)) // ancestors first
	m.folderSeq++
	id := "fd" + testItoaFs(m.folderSeq)
	m.folders[slash] = id
	m.folderPathOf[id] = slash
	return id
}

func (m *mockFilesServer) seed(id, group, folder, filename, content string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureMockFolder(folder)
	m.rows[id] = &mockRow{id: id, group: group, folder: folder, filename: filename, mime: "text/plain", size: int64(len(content)), confirmed: true}
	m.blobs[id] = []byte(content)
}

func mockBase(slash string) string {
	if i := strings.LastIndexByte(slash, '/'); i >= 0 {
		return slash[i+1:]
	}
	return slash
}

func (m *mockFilesServer) findByFolderName(folder, filename string) *mockRow {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.rows {
		if r.folder == folder && r.filename == filename {
			return r
		}
	}
	return nil
}

func newMockFilesServer(t *testing.T) *mockFilesServer {
	t.Helper()
	m := &mockFilesServer{rows: map[string]*mockRow{}, folders: map[string]string{}, folderPathOf: map[string]string{}, blobs: map[string][]byte{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/query", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		m.mu.Lock()
		defer m.mu.Unlock()
		var data any
		switch q := req.Query; {
		case strings.Contains(q, "filesDownloadURL"):
			id, _ := req.Variables["id"].(string)
			data = map[string]any{"filesDownloadURL": m.url + "/blob/" + id}
		case strings.Contains(q, "groups("):
			data = map[string]any{"groups": []map[string]any{{"id": "g1"}}}
		case strings.Contains(q, "createFolders"):
			// path is auto-managed: the client sends name + parentId and the
			// server materializes the path. Mirror that by deriving the slash
			// path from the parent's path plus this segment's name.
			input, _ := req.Variables["input"].(map[string]any)
			name, _ := input["name"].(string)
			slash := name
			if parentID, _ := input["parentId"].(string); parentID != "" {
				if ps := m.folderPathOf[parentID]; ps != "" {
					slash = ps + "/" + name
				}
			}
			id := m.ensureMockFolder(slash)
			data = map[string]any{"createFolders": map[string]any{"id": id}}
		case strings.Contains(q, "deleteFolders"):
			id, _ := req.Variables["id"].(string)
			if slash, ok := m.folderPathOf[id]; ok {
				delete(m.folders, slash)
				delete(m.folderPathOf, id)
			}
			data = map[string]any{"deleteFolders": true}
		case strings.Contains(q, "files("):
			fileRows := make([]map[string]any, 0, len(m.rows))
			for _, r := range m.rows {
				var confirmedAt any
				if r.confirmed {
					confirmedAt = "2020-01-01T00:00:00Z"
				}
				var folder any
				folderID := ""
				if r.folder != "" {
					folderID = m.folders[r.folder]
					folder = map[string]any{"path": strings.ReplaceAll(r.folder, "/", ".")}
				}
				fileRows = append(fileRows, map[string]any{
					"id": r.id, "groupId": r.group, "folderId": folderID, "folder": folder,
					"filename": r.filename, "mimeType": r.mime, "sizeBytes": r.size, "confirmedAt": confirmedAt,
				})
			}
			folderRows := make([]map[string]any, 0, len(m.folders))
			for slash, id := range m.folders {
				var parentID any
				if d := slashDir(slash); d != "" {
					parentID = m.folders[d]
				}
				folderRows = append(folderRows, map[string]any{
					"id": id, "groupId": "g1", "parentId": parentID,
					"name": mockBase(slash), "path": strings.ReplaceAll(slash, "/", "."),
				})
			}
			data = map[string]any{"files": fileRows, "folders": folderRows}
		case strings.Contains(q, "requestUploadFiles"):
			input, _ := req.Variables["input"].(map[string]any)
			folderID, _ := input["folderId"].(string)
			folder := m.folderPathOf[folderID]
			filename, _ := input["filename"].(string)
			mimeType, _ := input["mimeType"].(string)
			group, _ := input["groupId"].(string)
			kind, _ := input["kind"].(string)
			ext, _ := input["externalKey"].(string)
			size, _ := input["sizeBytes"].(float64)
			m.seq++
			id := "r" + testItoaFs(m.seq)
			m.rows[id] = &mockRow{id: id, group: group, folder: folder, filename: filename, mime: mimeType, size: int64(size), externalKey: ext}
			resp := map[string]any{"id": id, "headers": []any{}, "formParams": []any{}, "expiresAt": "2020-01-01T00:00:00Z"}
			switch kind {
			case "cloudinary":
				resp["method"] = "POST"
				resp["presignedURL"] = m.url + "/upload-post/" + id
				resp["formParams"] = []any{
					map[string]any{"name": "api_key", "value": "KEY"},
					map[string]any{"name": "signature", "value": "SIG"},
				}
			case "drive", "dropbox", "onedrive":
				resp["method"] = "PICKER"
				resp["presignedURL"] = ""
				resp["formParams"] = []any{map[string]any{"name": "picker_type", "value": pickerTypeFor(kind)}}
			default:
				resp["method"] = "PUT"
				resp["presignedURL"] = m.url + "/blob/" + id
			}
			data = map[string]any{"requestUploadFiles": resp}
		case strings.Contains(q, "confirmUploadFiles"):
			id, _ := req.Variables["id"].(string)
			if r := m.rows[id]; r != nil {
				r.confirmed = true
				if ext, ok := req.Variables["externalKey"].(string); ok && ext != "" {
					r.externalKey = ext
				}
			}
			data = map[string]any{"confirmUploadFiles": map[string]any{"id": id}}
		case strings.Contains(q, "deleteFiles"):
			id, _ := req.Variables["id"].(string)
			delete(m.rows, id)
			delete(m.blobs, id)
			data = map[string]any{"deleteFiles": true}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	})
	mux.HandleFunc("/blob/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/blob/")
		m.mu.Lock()
		defer m.mu.Unlock()
		if r.Method == http.MethodPut {
			b, _ := io.ReadAll(r.Body)
			m.blobs[id] = b
			return
		}
		if b, ok := m.blobs[id]; ok {
			_, _ = w.Write(b)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	mux.HandleFunc("/upload-post/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/upload-post/")
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		b, _ := io.ReadAll(file)
		m.mu.Lock()
		if r.FormValue("api_key") != "" {
			m.postSawAPIKey = true
		}
		m.blobs[id] = b
		m.mu.Unlock()
	})
	srv := httptest.NewServer(mux)
	m.url = srv.URL
	t.Cleanup(srv.Close)
	return m
}

func testItoaFs(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func pump(t *testing.T, fs *UploadsFS, cond func() bool) bool {
	t.Helper()
	testwait.UntilDo(t, 2*time.Second, "files fs condition", fs.Poll, cond)
	return true
}

func newTestUploadsFS(t *testing.T) (*UploadsFS, *mockFilesServer) {
	m := newMockFilesServer(t)
	return NewUploadsFS(gql.New(m.url+"/query", "")), m
}

// dirNames / fileNames split an entry list by kind for assertions.
func splitEntries(es []files.FileEntry) (dirs, fileNames []string) {
	for _, e := range es {
		if e.IsDir {
			dirs = append(dirs, e.Name)
		} else {
			fileNames = append(fileNames, e.Name)
		}
	}
	return
}

func readDir(t *testing.T, fs *UploadsFS, p string) []files.FileEntry {
	t.Helper()
	var got []files.FileEntry
	done := false
	fs.ReadDir(p, "", func(e []files.FileEntry, err error) {
		if err != nil {
			t.Errorf("ReadDir(%q): %v", p, err)
		}
		got, done = e, true
	})
	if !pump(t, fs, func() bool { return done }) {
		t.Fatalf("ReadDir(%q) did not deliver", p)
	}
	return got
}

func TestUploadsFS_ReadDirBuildsFolderTree(t *testing.T) {
	fs, m := newTestUploadsFS(t)
	m.seed("f1", "g1", "", "readme.md", "# top")
	m.seed("f2", "g1", "docs", "guide.md", "guide")
	m.seed("f3", "g1", "docs/reports", "q1.md", "q1")

	dirs, fnames := splitEntries(readDir(t, fs, "/"))
	if len(dirs) != 1 || dirs[0] != "docs" || len(fnames) != 1 || fnames[0] != "readme.md" {
		t.Fatalf("root = dirs %v files %v, want [docs] [readme.md]", dirs, fnames)
	}

	dirs, fnames = splitEntries(readDir(t, fs, "/docs"))
	if len(dirs) != 1 || dirs[0] != "reports" || len(fnames) != 1 || fnames[0] != "guide.md" {
		t.Fatalf("/docs = dirs %v files %v, want [reports] [guide.md]", dirs, fnames)
	}
}

func TestUploadsFS_WriteIntoFolderSetsFolderAndAppears(t *testing.T) {
	fs, m := newTestUploadsFS(t)
	// Prime the path cache (also exercises the empty-tree case).
	readDir(t, fs, "/")

	wrote := false
	fs.WriteFile("/docs/new.md", []byte("hello"), func(err error) {
		if err != nil {
			t.Errorf("WriteFile: %v", err)
		}
		wrote = true
	})
	if !pump(t, fs, func() bool { return wrote }) {
		t.Fatal("WriteFile did not deliver")
	}
	r := m.findByFolderName("docs", "new.md")
	if r == nil {
		t.Fatal("server has no row with folder=docs filename=new.md")
	}
	if b := m.blobs[r.id]; string(b) != "hello" {
		t.Fatalf("uploaded blob = %q, want %q", b, "hello")
	}
	_, fnames := splitEntries(readDir(t, fs, "/docs"))
	if len(fnames) != 1 || fnames[0] != "new.md" {
		t.Fatalf("/docs files = %v, want [new.md]", fnames)
	}
}

func TestUploadsFS_ReadDownloads(t *testing.T) {
	fs, m := newTestUploadsFS(t)
	m.seed("f1", "g1", "docs", "guide.md", "the guide")
	readDir(t, fs, "/docs") // populate byPath

	var data []byte
	done := false
	fs.ReadFile("/docs/guide.md", "", func(b []byte, err error) {
		if err != nil {
			t.Errorf("ReadFile: %v", err)
		}
		data, done = b, true
	})
	if !pump(t, fs, func() bool { return done }) {
		t.Fatal("ReadFile did not deliver")
	}
	if string(data) != "the guide" {
		t.Fatalf("ReadFile = %q, want %q", data, "the guide")
	}
}

func TestUploadsFS_UploadInheritsParentGroup(t *testing.T) {
	fs, m := newTestUploadsFS(t)
	// docs belongs to group gB; a subfolder file with no group of its own
	// should inherit gB from its ancestor.
	m.seed("f1", "gB", "docs", "guide.md", "guide")
	readDir(t, fs, "/") // load the tree so the group is cached

	wrote := false
	fs.WriteFile("/docs/reports/new.md", []byte("hi"), func(err error) {
		if err != nil {
			t.Errorf("WriteFile: %v", err)
		}
		wrote = true
	})
	if !pump(t, fs, func() bool { return wrote }) {
		t.Fatal("WriteFile did not deliver")
	}
	r := m.findByFolderName("docs/reports", "new.md")
	if r == nil {
		t.Fatal("server has no row for the new file")
	}
	if r.group != "gB" {
		t.Fatalf("uploaded group = %q, want inherited %q", r.group, "gB")
	}
}

func TestUploadsFS_PostUploadCloudinary(t *testing.T) {
	fs, m := newTestUploadsFS(t)
	fs.UploadKind = "cloudinary" // multi-storage block: target the POST adapter

	wrote := false
	fs.WriteFile("/pic.png", []byte("PNGDATA"), func(err error) {
		if err != nil {
			t.Errorf("WriteFile: %v", err)
		}
		wrote = true
	})
	if !pump(t, fs, func() bool { return wrote }) {
		t.Fatal("WriteFile did not deliver")
	}
	r := m.findByFolderName("", "pic.png")
	if r == nil {
		t.Fatal("no row created for the POST upload")
	}
	if string(m.blobs[r.id]) != "PNGDATA" {
		t.Fatalf("POST body = %q, want PNGDATA", m.blobs[r.id])
	}
	if !m.postSawAPIKey {
		t.Fatal("multipart POST omitted the signed formParams (api_key)")
	}
}

func TestUploadsFS_AttachReferenceFromPicker(t *testing.T) {
	fs, m := newTestUploadsFS(t)
	var gotPickerType string
	fs.SetPicker(func(pt string, done func([]PickResult, error)) {
		gotPickerType = pt
		done([]PickResult{{Filename: "report.pdf", ExternalKey: "drive-123", MimeType: "application/pdf"}}, nil)
	})

	attached := false
	fs.AttachReference("drive", "docs", func(err error) {
		if err != nil {
			t.Errorf("AttachReference: %v", err)
		}
		attached = true
	})
	if !pump(t, fs, func() bool { return attached }) {
		t.Fatal("AttachReference did not deliver")
	}
	if gotPickerType != "google-drive" {
		t.Fatalf("picker opened with type %q, want google-drive", gotPickerType)
	}
	r := m.findByFolderName("docs", "report.pdf")
	if r == nil {
		t.Fatal("no reference row created")
	}
	if r.externalKey != "drive-123" {
		t.Fatalf("externalKey = %q, want drive-123", r.externalKey)
	}
	if !r.confirmed {
		t.Fatal("reference row was not confirmed")
	}
}

func TestUploadsFS_AttachReferenceNoPickerErrors(t *testing.T) {
	fs, _ := newTestUploadsFS(t)
	var gotErr error
	fs.AttachReference("drive", "", func(err error) { gotErr = err })
	if !pump(t, fs, func() bool { return gotErr != nil }) {
		t.Fatal("AttachReference with no picker should report an error")
	}
}

func TestUploadsFS_AttachReferenceMultipleFiles(t *testing.T) {
	fs, m := newTestUploadsFS(t)
	fs.SetPicker(func(pt string, done func([]PickResult, error)) {
		done([]PickResult{
			{Filename: "a.pdf", ExternalKey: "drive-a"},
			{Filename: "b.pdf", ExternalKey: "drive-b"},
			{Filename: "", ExternalKey: ""},
		}, nil)
	})

	var gotErr error
	attached := false
	fs.AttachReference("drive", "docs", func(err error) {
		gotErr = err
		attached = true
	})
	if !pump(t, fs, func() bool { return attached }) {
		t.Fatal("AttachReference did not deliver")
	}
	if gotErr == nil {
		t.Fatal("expected first error for the empty entry, got nil")
	}
	if m.findByFolderName("docs", "a.pdf") == nil {
		t.Fatal("no reference row for a.pdf")
	}
	if m.findByFolderName("docs", "b.pdf") == nil {
		t.Fatal("no reference row for b.pdf")
	}
}

func TestUploadsFS_AttachReferenceFolderExpansion(t *testing.T) {
	fs, m := newTestUploadsFS(t)
	fs.SetPicker(func(pt string, done func([]PickResult, error)) {
		done([]PickResult{
			{Filename: "report.pdf", ExternalKey: "drive-1", Subpath: "invoices/2024/report.pdf"},
		}, nil)
	})

	attached := false
	fs.AttachReference("drive", "docs", func(err error) {
		if err != nil {
			t.Errorf("AttachReference: %v", err)
		}
		attached = true
	})
	if !pump(t, fs, func() bool { return attached }) {
		t.Fatal("AttachReference did not deliver")
	}
	if m.findByFolderName("docs/invoices/2024", "report.pdf") == nil {
		t.Fatal("no reference row under docs/invoices/2024/report.pdf")
	}
}

func TestUploadsFS_AttachReferenceEmptyPickIsNoop(t *testing.T) {
	fs, _ := newTestUploadsFS(t)
	fs.SetPicker(func(pt string, done func([]PickResult, error)) {
		done(nil, nil)
	})

	attached := false
	fs.AttachReference("drive", "docs", func(err error) {
		if err != nil {
			t.Errorf("AttachReference: %v", err)
		}
		attached = true
	})
	if !pump(t, fs, func() bool { return attached }) {
		t.Fatal("AttachReference did not deliver")
	}
}

func TestUploadsFS_MkdirCreatesFolder(t *testing.T) {
	fs, _ := newTestUploadsFS(t)
	readDir(t, fs, "/")

	made := false
	fs.Mkdir("/empty", func(err error) {
		if err != nil {
			t.Errorf("Mkdir: %v", err)
		}
		made = true
	})
	if !pump(t, fs, func() bool { return made }) {
		t.Fatal("Mkdir did not deliver")
	}
	// The new (empty) folder is a real Folders row, so it shows at root...
	dirs, _ := splitEntries(readDir(t, fs, "/"))
	if len(dirs) != 1 || dirs[0] != "empty" {
		t.Fatalf("root dirs = %v, want [empty]", dirs)
	}
	// ...with no files in it.
	_, fnames := splitEntries(readDir(t, fs, "/empty"))
	if len(fnames) != 0 {
		t.Fatalf("/empty files = %v, want []", fnames)
	}
}

// TestFetchByNamePaths resolves human folder-name paths to bytes and omits
// paths that don't exist — the wiki viewer's image-asset loader.
func TestFetchByNamePaths(t *testing.T) {
	fs, m := newTestUploadsFS(t)
	m.seed("id1", "g1", "widgets/display/alert/outlined.assets", "base.png", "PNGDATA")
	m.seed("id2", "g1", "widgets/display/alert/outlined.assets", "hover.png", "HOVERDATA")

	got := fs.FetchByNamePaths(context.Background(), []string{
		"widgets/display/alert/outlined.assets/base.png",
		"widgets/display/alert/outlined.assets/hover.png",
		"widgets/display/alert/outlined.assets/missing.png",
		"nonexistent/folder/x.png",
	})

	if s := string(got["widgets/display/alert/outlined.assets/base.png"]); s != "PNGDATA" {
		t.Errorf("base.png = %q, want PNGDATA", s)
	}
	if s := string(got["widgets/display/alert/outlined.assets/hover.png"]); s != "HOVERDATA" {
		t.Errorf("hover.png = %q, want HOVERDATA", s)
	}
	if _, ok := got["widgets/display/alert/outlined.assets/missing.png"]; ok {
		t.Error("a missing file must be omitted, not errored")
	}
	if _, ok := got["nonexistent/folder/x.png"]; ok {
		t.Error("a path under a missing folder must be omitted")
	}
}

// TestFetchDocRelative resolves image refs RELATIVE to a document's folder and
// rejects refs that escape it — the file-preview markdown image loader.
func TestFetchDocRelative(t *testing.T) {
	fs, m := newTestUploadsFS(t)
	m.seed("doc1", "g1", "widgets/display/alert", "outlined.md", "# Outlined")
	m.seed("img1", "g1", "widgets/display/alert/outlined.assets", "base.png", "PNGBYTES")

	got := fs.FetchDocRelative(context.Background(), "widgets/display/alert/outlined.md", []string{
		"outlined.assets/base.png",
		"outlined.assets/missing.png",
		"../escape.png",
	})
	if s := string(got["outlined.assets/base.png"]); s != "PNGBYTES" {
		t.Errorf("base.png = %q, want PNGBYTES", s)
	}
	if _, ok := got["outlined.assets/missing.png"]; ok {
		t.Error("a missing file must be omitted")
	}
	if _, ok := got["../escape.png"]; ok {
		t.Error("a ref escaping the doc subtree must be rejected")
	}
}
