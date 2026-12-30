package wikipage

import (
	"reflect"
	"strings"
	"testing"
)

func TestSheetFile(t *testing.T) {
	rows := []sheetRow{
		{Question: "Which flour, and\nhow \"hot\"?", Instructions: "In one line, please", Answer: "Rye.\n\n230 degrees.",
			Sources: []sheetSource{{Title: "Bread; rye", Path: "/baking/rye.md", Cited: true}, {Title: "Oven", Path: "/oven.md"}, {Title: "Old", Path: "/old.md", Out: true}},
			Parts:   []sheetPart{{"Which flour?", true}, {"For how long?", false}, {"Who?", false}},
			Asked:   &sheetAsked{Question: "Which flour, and\nhow \"hot\"?", Instructions: "In one line, please", Style: "Rhyme."}},
		{Question: "=1+1"},
	}
	data := writeSheet(rows, func(s sheetSource) string { return "https://wiki.example/#" + s.Path })
	if !strings.HasPrefix(string(data), "\ufeffOriginal Input,Instructions,Output,Input Sources,Cited Sources,Unanswered Questions,Sheet Instructions\n") {
		t.Errorf("header: %.120q", data)
	}
	if !strings.Contains(string(data), "Oven||oven.md||https://wiki.example/#/oven.md") || strings.Contains(string(data), "old.md") || !strings.Contains(string(data), "\n\" =1+1\",") {
		t.Errorf("file:\n%s", data)
	}
	got, err := readSheet(data, ',')
	if err != nil {
		t.Fatal(err)
	}
	want := []sheetRow{
		{Question: rows[0].Question, Instructions: rows[0].Instructions, Answer: rows[0].Answer,
			Sources: []sheetSource{{Title: "Bread, rye", Path: "/baking/rye.md", Cited: true}, {Title: "Oven", Path: "/oven.md"}},
			Parts:   []sheetPart{{Question: "For how long?"}, {Question: "Who?"}}, OnlyOpen: true, Asked: rows[0].Asked},
		{Question: "=1+1"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("read back\n%+v\nwant\n%+v", got, want)
	}
	if got[0].stale() || !got[1].stale() {
		t.Error("an answered row wants an answer, or an open one none")
	}
}

func TestSheetFile_Others(t *testing.T) {
	for name, c := range map[string]struct{ in, want string }{
		"a list":           {"When?\n\nWhere, and\r\n\"Who, or\nwhat?\",x\n", "When?|Where|Who, or\nwhat?"},
		"with a header":    {"Questions,Notes\nWhen?,now\n", "When?"},
		"an older file":    {"Original Input,Instructions,Output,Sources\nWhen?,,Now.,\n", "When?"},
		"a stray quote":    {"The 5\" one?\nWhen?\n", "The 5\" one?|When?"},
		"nothing in there": {"\n\n", ""},
	} {
		rows, err := readSheet([]byte(c.in), ',')
		var got []string
		for _, r := range rows {
			got = append(got, r.Question)
		}
		if err != nil || strings.Join(got, "|") != c.want {
			t.Errorf("%s: %q, %v, want %q", name, got, err, c.want)
		}
	}
	if got := pastedRows("When?\tnow\nWhere?\there\n"); !reflect.DeepEqual(got, []string{"When?", "Where?"}) {
		t.Errorf("pasted %q", got)
	}
	if got := pastedRows("\"One\ncell\"\n"); got != nil {
		t.Errorf("one cell became %q", got)
	}
}

func TestSheetRow_Stale(t *testing.T) {
	r := sheetRow{Question: "When? ", Sources: []sheetSource{{Title: "Oven", Path: "/oven.md"}}}
	if !r.stale() || (&sheetRow{Question: " "}).stale() || (&sheetRow{Question: "When?", Answer: "By hand."}).stale() {
		t.Error("before an answer")
	}
	a := r.ask("s")
	r.Asked, r.Question = &a, "When?"
	if r.stale() {
		t.Error("as it was asked")
	}
	r.Sources[0].Out = true
	if !r.stale() {
		t.Error("a source left out changes nothing")
	}
}
