package notify

import "testing"

// Every Func method is safe on a nil Func: an unbound sink drops the
// message instead of panicking.
func TestFuncNilSafe(t *testing.T) {
	var f Func // nil
	f.Info("topic", "text")
	f.Success("topic", "text")
	f.Warning("topic", "text")
	f.Error("topic", "text")
	f.Clear("topic")
}

// A non-nil Func receives the Note each method builds, with the right
// Kind and Topic.
func TestFuncPostsNotes(t *testing.T) {
	var got []Note
	f := Func(func(n Note) { got = append(got, n) })
	f.Info("a", "i")
	f.Success("b", "s")
	f.Warning("c", "w")
	f.Error("d", "e")
	f.Clear("e")
	want := []Note{
		{Topic: "a", Kind: Info, Text: "i"},
		{Topic: "b", Kind: Success, Text: "s"},
		{Topic: "c", Kind: Warning, Text: "w"},
		{Topic: "d", Kind: Error, Text: "e"},
		{Topic: "e", Kind: Info, Text: ""},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d notes, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("note %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}
