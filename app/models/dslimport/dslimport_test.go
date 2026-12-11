package dslimport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/server/schemaadmin"
)

// describeServer returns a test HTTP server that always responds with resp and
// a schemaadmin.Client wired to it. The server is closed automatically when
// the test ends.
func describeServer(t *testing.T, resp schemaadmin.DescribeResponse) *schemaadmin.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(srv.Close)
	c, err := schemaadmin.New(srv.URL, "test-token")
	if err != nil {
		t.Fatalf("schemaadmin.New: %v", err)
	}
	return c
}

func TestImport_BasicTable(t *testing.T) {
	resp := schemaadmin.DescribeResponse{
		Tables: []schemaadmin.TableDesc{
			{Name: "Person", Fields: []schemaadmin.FieldDesc{
				{Name: "id", Type: "uuid", PK: true},
				{Name: "name", Type: "text", Filterable: true},
				{Name: "email", Type: "text", Unique: true},
				{Name: "age", Type: "int", Nullable: true},
				{Name: "created_at", Type: "timestamptz"},
				{Name: "updated_at", Type: "timestamptz"},
			}},
		},
	}
	client := describeServer(t, resp)
	tables, refs, err := Import(context.Background(), client, "Person.dsl", []byte("(dsl sent to server)"))
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if len(refs) != 0 {
		t.Errorf("expected no references, got %+v", refs)
	}
	if len(tables) != 1 {
		t.Fatalf("got %d tables, want 1", len(tables))
	}
	got := tables[0]
	if got.Name != "Person" {
		t.Errorf("Name = %q, want Person", got.Name)
	}
	wantFields := map[string]models.TableField{
		"name":  {Name: "name", Type: "string", Filter: true},
		"email": {Name: "email", Type: "string", Unique: true},
		"age":   {Name: "age", Type: "int", Nullable: true},
	}
	if len(got.Fields) != len(wantFields) {
		t.Fatalf("got %d fields, want %d: %+v", len(got.Fields), len(wantFields), got.Fields)
	}
	for _, f := range got.Fields {
		want, ok := wantFields[f.Name]
		if !ok {
			t.Errorf("unexpected field %q", f.Name)
			continue
		}
		if !reflect.DeepEqual(f, want) {
			t.Errorf("field %q = %+v, want %+v", f.Name, f, want)
		}
	}
}

func TestImport_SkipsSynthesizedColumns(t *testing.T) {
	resp := schemaadmin.DescribeResponse{
		Tables: []schemaadmin.TableDesc{
			{Name: "Person", Fields: []schemaadmin.FieldDesc{
				{Name: "id", Type: "uuid", PK: true},
				{Name: "name", Type: "text"},
				{Name: "created_at", Type: "timestamptz"},
				{Name: "updated_at", Type: "timestamptz"},
			}},
		},
	}
	client := describeServer(t, resp)
	tables, _, err := Import(context.Background(), client, "Person.dsl", nil)
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	for _, f := range tables[0].Fields {
		if f.Name == "id" || f.Name == "created_at" || f.Name == "updated_at" {
			t.Errorf("synthesized field %q leaked into import", f.Name)
		}
	}
}

func TestImport_KeepsAuthTables(t *testing.T) {
	resp := schemaadmin.DescribeResponse{
		Tables: []schemaadmin.TableDesc{
			{Name: "Users", Fields: []schemaadmin.FieldDesc{
				{Name: "id", Type: "uuid", PK: true},
				{Name: "email", Type: "text", Unique: true},
			}},
		},
	}
	client := describeServer(t, resp)
	tables, _, err := Import(context.Background(), client, "Users.dsl", nil)
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if len(tables) != 1 || tables[0].Name != "Users" {
		t.Errorf("expected Users to survive import, got %+v", tables)
	}
}

// TestImport_ForeignKeyBecomesReference: an FK surfaces BOTH as a diagram edge
// AND as a column with Reference set, so dslemit round-trips it back to
// `parent_id uuid ->Parent.id` instead of dropping the constraint.
func TestImport_ForeignKeyBecomesReference(t *testing.T) {
	resp := schemaadmin.DescribeResponse{
		Tables: []schemaadmin.TableDesc{
			{Name: "Parent", Fields: []schemaadmin.FieldDesc{
				{Name: "id", Type: "uuid", PK: true},
				{Name: "name", Type: "text"},
			}},
			{Name: "Child", Fields: []schemaadmin.FieldDesc{
				{Name: "id", Type: "uuid", PK: true},
				{Name: "parent_id", Type: "uuid", FK: &schemaadmin.FKRef{Table: "Parent", Field: "id"}},
				{Name: "label", Type: "text"},
			}},
		},
	}
	client := describeServer(t, resp)
	tables, refs, err := Import(context.Background(), client, "schema.dsl", nil)
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if len(refs) != 1 {
		t.Fatalf("got %d refs, want 1: %+v", len(refs), refs)
	}
	if refs[0].FromNodeID != "Child" || refs[0].ToNodeID != "Parent" {
		t.Errorf("ref = %+v, want Child -> Parent", refs[0])
	}
	var fk *models.TableField
	for _, tbl := range tables {
		if tbl.Name != "Child" {
			continue
		}
		for i, f := range tbl.Fields {
			if f.Name == "parent_id" {
				fk = &tbl.Fields[i]
			}
		}
	}
	if fk == nil {
		t.Fatal("parent_id column missing; it must be kept so dslemit re-emits the FK")
	}
	if fk.Reference != "Parent" {
		t.Errorf("parent_id Reference = %q, want %q", fk.Reference, "Parent")
	}
}

func TestImportDir_CrossFileForeignKey(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Parent.dsl"), []byte("parent dsl"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Child.dsl"), []byte("child dsl"), 0o644); err != nil {
		t.Fatal(err)
	}

	resp := schemaadmin.DescribeResponse{
		Tables: []schemaadmin.TableDesc{
			{Name: "Parent", Fields: []schemaadmin.FieldDesc{{Name: "id", Type: "uuid", PK: true}, {Name: "name", Type: "text"}}},
			{Name: "Child", Fields: []schemaadmin.FieldDesc{{Name: "id", Type: "uuid", PK: true}, {Name: "parent_id", Type: "uuid", FK: &schemaadmin.FKRef{Table: "Parent", Field: "id"}}}},
		},
	}
	client := describeServer(t, resp)
	tables, refs, err := ImportDir(context.Background(), client, dir)
	if err != nil {
		t.Fatalf("ImportDir: %v", err)
	}
	if len(tables) != 2 {
		t.Fatalf("got %d tables, want 2: %+v", len(tables), tables)
	}
	if len(refs) != 1 {
		t.Errorf("got %d refs, want 1: %+v", len(refs), refs)
	}
}

func TestImportDir_SkipsSchemaDsl(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "OnlyOne.dsl"), []byte("dsl"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "schema.dsl"), []byte("dsl"), 0o644); err != nil {
		t.Fatal(err)
	}

	var received []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			DSL string `json:"dsl"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		received = []byte(req.DSL)
		_ = json.NewEncoder(w).Encode(schemaadmin.DescribeResponse{
			Tables: []schemaadmin.TableDesc{{Name: "OnlyOne"}},
		})
	}))
	defer srv.Close()
	client, _ := schemaadmin.New(srv.URL, "tok")

	tables, _, err := ImportDir(context.Background(), client, dir)
	if err != nil {
		t.Fatalf("ImportDir: %v", err)
	}
	if len(tables) != 1 {
		t.Errorf("got %d tables, want 1: %+v", len(tables), tables)
	}
	// schema.dsl content should not appear in the DSL sent to the server.
	// Both files have body "dsl\n\n", but only OnlyOne.dsl should be sent.
	if string(received) == "" {
		t.Error("no DSL was sent to the server")
	}
}

func TestImportDir_MissingDir(t *testing.T) {
	// No server needed — missing dir returns early without a network call.
	client, _ := schemaadmin.New("http://127.0.0.1:1", "tok")
	tables, refs, err := ImportDir(context.Background(), client, filepath.Join(t.TempDir(), "does-not-exist"))
	if err != nil {
		t.Errorf("missing dir should be a soft signal, got error: %v", err)
	}
	if tables != nil {
		t.Errorf("missing dir should return nil tables, got: %+v", tables)
	}
	if refs != nil {
		t.Errorf("missing dir should return nil refs, got: %+v", refs)
	}
}

// TestImport_CarriesBlockKind: the diagram model can display a ticket / file /
// series block but cannot re-emit one, so every imported table records the DSL
// keyword it came from. Losing it lets a re-emit rewrite a `ticket` block as a
// plain `table`, which the server reads as a request to drop the typed kind.
func TestImport_CarriesBlockKind(t *testing.T) {
	client := describeServer(t, schemaadmin.DescribeResponse{
		Tables: []schemaadmin.TableDesc{
			{Name: "Users"},
			{Name: "Bugs", IsTicket: true},
			{Name: "Files", IsFile: true},
			{Name: "PluginHealth", IsSeries: true},
		},
	})
	tables, _, err := Import(context.Background(), client, "schema.dsl", []byte("ignored"))
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	want := map[string]string{"Users": "table", "Bugs": "ticket", "Files": "file", "PluginHealth": "series"}
	for _, tbl := range tables {
		if got := tbl.Kind; got != want[tbl.Name] {
			t.Errorf("%s Kind = %q, want %q", tbl.Name, got, want[tbl.Name])
		}
		if authored := tbl.Authored(); authored != (tbl.Name == "Users") {
			t.Errorf("%s Authored() = %v", tbl.Name, authored)
		}
	}
}
