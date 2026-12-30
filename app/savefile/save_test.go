//go:build !js

package savefile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/overlay"
)

func TestName(t *testing.T) {
	for name, want := range map[string]string{
		"answers.csv":             "answers.csv",
		"Plan: the yard/2026.pdf": "Plan- the yard-2026.pdf",
		"../../.ssh/config":       "-..-.ssh-config",
		`..\up\autoexec.bat`:      "-up-autoexec.bat",
		"/etc/passwd":             "-etc-passwd",
		".profile":                "profile",
		"list\x00\n\x1b[2J.csv":   "list[2J.csv",
		"list\u202ecsv.exe":       "listcsv.exe", // would show as "listexe.csv"
		"\xff\xfe.txt":            "txt",
		"":                        "file",
		" .. ":                    "file",
		"con.txt":                 "_con.txt",
		"nul":                     "_nul",
		"COM1.tar.gz":             "_COM1.tar.gz",
		"Zürich – 計画.csv":         "Zürich – 計画.csv",
		"a  .csv":                 "a.csv",
	} {
		if got := Name(name); got != want {
			t.Errorf("%q is %q, want %q", name, got, want)
		}
	}
	long := Name(strings.Repeat("ü", 300) + ".csv")
	if len(long) > nameMost || !strings.HasSuffix(long, "ü.csv") {
		t.Errorf("a long name is %q, of %d bytes", long, len(long))
	}
	if long = Name("a." + strings.Repeat("b", 900)); len(long) != nameMost {
		t.Errorf("a name with a long ending has %d bytes", len(long))
	}
}

// press presses the button of the dialog that is open.
func press(t *testing.T, id string) {
	t.Helper()
	for _, o := range overlay.Widgets() {
		if b, ok := core.FindByID(o, "save-file."+id).(*inputs.Button); ok {
			if !b.Enabled {
				t.Fatalf("the button %s is off", id)
			}
			b.TriggerClick()
			return
		}
	}
	t.Fatal("no dialog is open")
}

// A file goes into the folder that the person says, and never over one that is there.
func TestSave(t *testing.T) {
	d := dispatch.NewDispatcher()
	d.AttachOverlayLayer(overlay.NewLayer())
	was := dispatch.SetActiveDispatcher(d)
	t.Cleanup(func() { dispatch.SetActiveDispatcher(was) })
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(home, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	var as []string
	save := func(name, text string) {
		Save(core.NewBaseWidget("host"), name, []byte(text), func(name string, err error) {
			if err != nil {
				t.Error(err)
			}
			as = append(as, name)
		})
	}
	save("list.csv", "first")
	if left, _ := os.ReadDir(home); len(left) > 0 {
		t.Fatalf("%v is there before the person agreed", left)
	}
	press(t, "open")
	save("../list.csv", "second")
	press(t, "open")
	save("list.csv", "third")
	press(t, "open")
	save("list.csv", "no")
	press(t, "cancel")
	if got := strings.Join(as, "|"); got != "list.csv|-list.csv|list (2).csv" {
		t.Errorf("saved as %s", got)
	}
	if got := read("list.csv") + "|" + read("-list.csv") + "|" + read("list (2).csv"); got != "first|second|third" {
		t.Errorf("the files have %s", got)
	}
	if left, _ := os.ReadDir(home); len(left) != 3 {
		t.Errorf("there are %v", left)
	}
}

func TestSave_NoSuchFolder(t *testing.T) {
	as, err := write(filepath.Join(t.TempDir(), "gone"), "list.csv", nil)
	if as != "list.csv" || err == nil || strings.Contains(err.Error(), "gone") {
		t.Errorf("saved as %q: %v", as, err)
	}
}
