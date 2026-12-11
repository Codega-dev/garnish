package accessrequests_test

import (
	"os"
	"path/filepath"
	"sort"
	"testing"

	"example.com/garnish/app/accessrequests"
	"example.com/garnish/cards"
	"example.com/garnish/pages"
)

// snapshot lists every file under dir, so the test can prove opening a
// page wrote nothing to disk.
func snapshot(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if !info.IsDir() {
			out = append(out, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

// Opening each touched page — and both cards — writes nothing to disk:
// construction binds sources and stamps empty states, never files.
func TestOpenPagesWriteNothingToDisk(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	beforeCWD := snapshot(t, cwd)
	tmpSettings := filepath.Join(os.TempDir(), "garnish-test-disk")
	_ = os.MkdirAll(tmpSettings, 0o755)
	beforeTmp := snapshot(t, tmpSettings)

	_ = pages.NewAccessRequests()
	_ = pages.NewGroups()
	_ = pages.NewSettings()
	_ = pages.NewPlugins()
	_ = pages.NewTickets()
	_ = cards.NewAccessRequestCard()
	_ = cards.NewPluginCard()

	for _, p := range snapshot(t, cwd) {
		found := false
		for _, b := range beforeCWD {
			if b == p {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("opening pages created %s", p)
		}
	}
	for _, p := range snapshot(t, tmpSettings) {
		found := false
		for _, b := range beforeTmp {
			if b == p {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("opening pages wrote %s", p)
		}
	}
}

// The client constructors reject an unconfigured server URL instead of
// dialing it: headless page opens stay offline.
func TestNewRejectsBareURL(t *testing.T) {
	if _, err := accessrequests.New("notaurl", ""); err == nil {
		t.Error("New(notaurl) = nil, want a scheme-and-host error")
	}
	if _, err := accessrequests.New("", ""); err == nil {
		t.Error("New(empty) = nil, want an error")
	}
}
