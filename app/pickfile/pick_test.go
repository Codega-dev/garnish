//go:build !js

package pickfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/overlay"
)

type got struct {
	name, data, err string
}

// choose has the person open the file name of their home, "" for none.
func choose(t *testing.T, name string, most int64) (got, bool) {
	t.Helper()
	out := make(chan got, 1)
	Read(core.NewBaseWidget("host"), Ask{Title: "Open a list", Endings: []string{".csv"}, Most: most}, func(do func()) { do() },
		func(name string, data []byte, err error) {
			g := got{name: name, data: string(data)}
			if err != nil {
				g.err = err.Error()
			}
			out <- g
		})
	for _, o := range overlay.Widgets() {
		in, ok := core.FindByID(o, "pick-file.name").(*inputs.TextInput)
		if !ok {
			continue
		}
		button := "pick-file.cancel"
		if name != "" {
			in.SetText(name)
			button = "pick-file.open"
		}
		core.FindByID(o, button).(*inputs.Button).TriggerClick()
		if name == "" {
			break
		}
		select {
		case g := <-out:
			return g, true
		case <-time.After(5 * time.Second):
			t.Fatal("no answer")
		}
	}
	select {
	case g := <-out:
		return g, true
	default:
		return got{}, false
	}
}

func TestRead(t *testing.T) {
	d := dispatch.NewDispatcher()
	d.AttachOverlayLayer(overlay.NewLayer())
	was := dispatch.SetActiveDispatcher(d)
	t.Cleanup(func() { dispatch.SetActiveDispatcher(was) })
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if err := os.WriteFile(filepath.Join(home, "list.csv"), []byte("0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	if g, _ := choose(t, "list.csv", 10); g != (got{"list.csv", "0123456789", ""}) {
		t.Errorf("read %+v", g)
	}
	if g, _ := choose(t, "list.csv", 9); g != (got{"list.csv", "", "it is larger than 0 KB"}) {
		t.Errorf("one that is too large: %+v", g)
	}
	if g, some := choose(t, "", 10); some {
		t.Errorf("read %+v, and nothing was chosen", g)
	}
}

// Without endings the dialog has no choice without a name.
func TestFilters(t *testing.T) {
	for _, c := range []struct {
		endings []string
		labels  string
	}{{nil, "All files (*)"}, {[]string{".csv", ".txt"}, "*.csv *.txt|All files (*)"}} {
		var labels []string
		for _, f := range filters(c.endings) {
			labels = append(labels, f.Label)
		}
		if got := strings.Join(labels, "|"); got != c.labels {
			t.Errorf("%v: the choices are %q, want %q", c.endings, got, c.labels)
		}
	}
}

func TestOpen(t *testing.T) {
	at := filepath.Join(t.TempDir(), "list.csv")
	if _, err := open(at); err == nil {
		t.Error("a file that is not there opens")
	}
	if _, err := open(filepath.Dir(at)); err == nil {
		t.Error("a folder opens")
	}
	if err := os.WriteFile(at, []byte("012"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := open(at)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte("0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	if data, err := c.read(); err != nil || string(data) != "012" {
		t.Errorf("one that grew after it was measured: %q, %v", data, err)
	}
}
