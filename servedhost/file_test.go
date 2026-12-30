package servedhost

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"example.com/garnish/app/savefile"
	"example.com/garnish/app/servedpage"
	"github.com/ricochet2200/glimmer/core"
)

func TestAnAnswerIsSavedAsAFile(t *testing.T) {
	var saved []string
	var fail error
	saveFile = func(_ core.Widget, name string, data []byte, done func(string, error)) {
		saved = append(saved, name+": "+string(data))
		done(strings.Replace(name, ".", " (2).", 1), fail)
	}
	t.Cleanup(func() { saveFile = savefile.Save })
	s := &shop{}
	r := open(t, s)
	r.until("the page", func() bool { return r.page.View() != nil })
	for _, c := range []struct {
		answer string
		fail   error
		file   string
		note   string
	}{
		{`{"file":"stock.csv","csv":"a,b"}`, nil, "stock.csv: a,b", "Saved stock (2).csv"},
		{`{"file":"stock.pdf","data":"JVBERg=="}`, nil, "stock.pdf: %PDF", "Saved stock (2).pdf"},
		{`{"file":"none.csv","csv":""}`, nil, "none.csv: ", "Saved none (2).csv"},
		{`{"file":"../../stock\u0000\u202e.csv","csv":"a"}`, nil, "-..-stock.csv: a", "Saved - (2)..-stock.csv"},
		{`{"file":"stock.csv","csv":"a"}`, errors.New("the disk is full"), "stock.csv: a", "stock.csv was not saved: the disk is full"},
		{`{"file":"stock.pdf","data":"?"}`, nil, "", "stock.pdf was not saved: the server did not send it whole"},
		{`{"file":"stock.csv"}`, nil, "", "stock.csv was not saved: the server sent nothing to save"},
	} {
		saved, r.notes, fail = nil, nil, c.fail
		s.mu.Lock()
		s.file = c.answer
		s.mu.Unlock()
		r.press("stock-list")
		r.until("a word about the file", func() bool { return len(r.notes) > 0 })
		if got := strings.Join(saved, "|"); got != c.file || r.notes[0].Text != c.note {
			t.Errorf("%s: saved %q and said %q, want %q and %q", c.answer, got, r.notes[0].Text, c.file, c.note)
		}
	}
}

func TestFile_TooLarge(t *testing.T) {
	most := make([]byte, MaxSave)
	in := base64.StdEncoding.EncodeToString
	for _, c := range []struct {
		what string
		args servedpage.Args
		ok   bool
	}{
		{"as text", servedpage.Args{"text": string(most)}, true},
		{"as text, one more", servedpage.Args{"text": string(most) + "a"}, false},
		{"in base64", servedpage.Args{"data": in(most)}, true},
		{"in base64, three more", servedpage.Args{"data": in(append(most, 1, 2, 3))}, false},
	} {
		if _, _, err := File(c.args); (err == nil) != c.ok {
			t.Errorf("%s: %v", c.what, err)
		}
	}
}

// The largest file that a person may choose goes into one request to a plugin, which is 8 MB.
func TestMaxFileFitsARequest(t *testing.T) {
	raw, err := json.Marshal(map[string]any{"file": map[string]any{"name": strings.Repeat("n", 255), "data": base64.StdEncoding.EncodeToString(make([]byte, MaxFile))}})
	if err != nil {
		t.Fatal(err)
	}
	if room := 8<<20 - len(raw); room < 1<<20 {
		t.Errorf("%d bytes are left for the rest of the request", room)
	}
}

// A page that asks for a file has no gap here.
func TestGaps_AFile(t *testing.T) {
	const source = `package views

type Stock struct{}

func (stock *Stock) Build() {
	load := inputs.NewButton("load", "Load")
	stock.AddChild(load)
}

const StockBindings = ` + "`" + `{"Wires": [{"SenderID": "load", "Signal": "Clicked", "Command": "stock.load", "Args": [{"Name": "file", "File": ".csv"}]}]}` + "`"
	if gaps, err := Gaps("stock", "stock", source, words); err != nil || len(gaps) > 0 {
		t.Errorf("gaps %v, %v", gaps, err)
	}
}
