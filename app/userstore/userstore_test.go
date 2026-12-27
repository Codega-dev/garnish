//go:build !js

package userstore

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/internal/testconfig"
)

// Values survive, are the application's own, and lie in a file only the person can
// read.
func TestStoreKeepsValuesPerApplication(t *testing.T) {
	dir := testconfig.Redirect(t)
	s := Store{App: "riki"}
	if err := s.Set("theme", "dark"); err != nil {
		t.Fatal(err)
	}
	if err := s.Set("signin", "k"); err != nil {
		t.Fatal(err)
	}
	if got := s.Get("theme") + " " + s.Get("signin"); got != "dark k" {
		t.Errorf("got %q", got)
	}
	if got := (Store{App: "other"}).Get("signin"); got != "" {
		t.Errorf("another application reads %q", got)
	}
	file := filepath.Join(dir, "riki", "store.json")
	if st, err := os.Stat(file); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("file: %v, %v", st, err)
	}
	if err := s.Set("signin", ""); err != nil || s.Get("signin") != "" || s.Get("theme") != "dark" {
		t.Errorf("after removing one: %v, %q, %q", err, s.Get("signin"), s.Get("theme"))
	}
}

// A file that is no store is left alone.
func TestStoreLeavesAnUnreadableFile(t *testing.T) {
	dir := testconfig.Redirect(t)
	file := filepath.Join(dir, "riki", "store.json")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (Store{App: "riki"}).Set("theme", "dark"); err == nil {
		t.Error("it was written over")
	}
	if raw, _ := os.ReadFile(file); string(raw) != "{broken" {
		t.Errorf("the file is %q", raw)
	}
}
