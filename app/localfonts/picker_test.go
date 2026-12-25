package localfonts

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/notify"
	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

type fakeLocalBackend struct {
	mu        sync.Mutex
	supported bool
	perm      Permission
	requests  int
	fonts     []Font
	files     map[string][]byte
	requested chan struct{}
}

func (f *fakeLocalBackend) Supported() bool { return f.supported }

func (f *fakeLocalBackend) Permission(context.Context) (Permission, error) {
	if !f.supported {
		return PermissionDenied, ErrUnavailable
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.perm, nil
}

func (f *fakeLocalBackend) Request(context.Context) (Permission, error) {
	if !f.supported {
		return PermissionDenied, ErrUnavailable
	}
	f.mu.Lock()
	f.requests++
	perm := f.perm
	ch := f.requested
	f.mu.Unlock()
	if ch != nil {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	return perm, nil
}

func (f *fakeLocalBackend) Fonts(context.Context) ([]Font, error) {
	if !f.supported {
		return nil, ErrUnavailable
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Font(nil), f.fonts...), nil
}

func (f *fakeLocalBackend) File(_ context.Context, ft Font) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.files[ft.FullName], nil
}

func (f *fakeLocalBackend) setPerm(p Permission) {
	f.mu.Lock()
	f.perm = p
	f.mu.Unlock()
}

func (f *fakeLocalBackend) requestCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.requests
}

// fakeDesignSource is a QuerySource over a fixed design-family list.
type fakeDesignSource struct {
	names   []string
	changes core.Publisher[data.Change[string]]
}

func (f *fakeDesignSource) Changes() *core.Publisher[data.Change[string]] { return &f.changes }

func (f *fakeDesignSource) Query(filter string, offset, limit int, done func(data.Page[string], error)) {
	q := strings.ToLower(filter)
	var match []string
	for _, n := range f.names {
		if q == "" || strings.Contains(strings.ToLower(n), q) {
			match = append(match, n)
		}
	}
	total := len(match)
	if offset < 0 {
		offset = 0
	}
	if offset >= total {
		done(data.Page[string]{Total: total}, nil)
		return
	}
	end := total
	if limit >= 0 && limit < total-offset {
		end = offset + limit
	}
	done(data.Page[string]{Items: match[offset:end], Total: total}, nil)
}

func TestFooterActionOnlyPrompt(t *testing.T) {
	for _, tc := range []struct {
		supported bool
		perm      Permission
		want      bool
	}{
		{true, PermissionPrompt, true},
		{true, PermissionGranted, false},
		{true, PermissionDenied, false},
		{false, PermissionPrompt, false},
	} {
		fb := &fakeLocalBackend{supported: tc.supported, perm: tc.perm}
		s := NewPickerState(NewClient(fb), nil)
		s.Start()
		fp := inputs.NewFontPicker("fp")
		s.Attach(fp)
		if (fp.FooterAction() != "") != tc.want {
			t.Errorf("supported=%v perm=%v footer=%q want present=%v", tc.supported, tc.perm, fp.FooterAction(), tc.want)
		}
		if tc.want && fp.FooterAction() != localFontFooterLabel {
			t.Errorf("footer label = %q, want %q", fp.FooterAction(), localFontFooterLabel)
		}
	}
}

func TestDesktopDefaultShowsNoFooter(t *testing.T) {
	s := NewPickerState(Default, nil)
	s.Start()
	fp := inputs.NewFontPicker("fp")
	s.Attach(fp)
	if fp.FooterAction() != "" {
		t.Fatalf("desktop build shows footer action %q", fp.FooterAction())
	}
}

func TestFooterActivationMakesOneRequest(t *testing.T) {
	fb := &fakeLocalBackend{supported: true, perm: PermissionPrompt, requested: make(chan struct{}, 1)}
	s := NewPickerState(NewClient(fb), nil)
	s.Start()
	fp := inputs.NewFontPicker("fp")
	s.Attach(fp)
	if fp.FooterAction() != localFontFooterLabel {
		t.Fatalf("footer missing at prompt: %q", fp.FooterAction())
	}
	handler := s.footers[fp]
	if handler == nil {
		t.Fatal("no footer handler registered with the picker")
	}
	fb.setPerm(PermissionGranted)
	handler()
	select {
	case <-fb.requested:
	case <-time.After(2 * time.Second):
		t.Fatal("activating the footer made no request")
	}
	testwait.Until(t, 2*time.Second, "footer to clear after grant", func() bool {
		return fp.FooterAction() == ""
	})
	if got := fb.requestCount(); got != 1 {
		t.Fatalf("requests=%d want 1", got)
	}
}

func TestFooterRefusalToastOnceRemovesAction(t *testing.T) {
	fb := &fakeLocalBackend{supported: true, perm: PermissionPrompt, requested: make(chan struct{}, 1)}
	notes := make(chan notify.Note, 4)
	s := NewPickerState(NewClient(fb), func(n notify.Note) { notes <- n })
	s.Start()
	fp := inputs.NewFontPicker("fp")
	s.Attach(fp)
	if fp.FooterAction() != localFontFooterLabel {
		t.Fatalf("footer missing at prompt: %q", fp.FooterAction())
	}
	handler := s.footers[fp]
	if handler == nil {
		t.Fatal("no footer handler registered with the picker")
	}
	fb.setPerm(PermissionDenied)
	handler()
	select {
	case <-fb.requested:
	case <-time.After(2 * time.Second):
		t.Fatal("activating the footer made no request")
	}
	var note notify.Note
	select {
	case note = <-notes:
	case <-time.After(2 * time.Second):
		t.Fatal("refusal showed no toast")
	}
	if note.Text != localFontBlockedText {
		t.Fatalf("toast = %q want %q", note.Text, localFontBlockedText)
	}
	testwait.Until(t, 2*time.Second, "footer to clear after refusal", func() bool {
		return fp.FooterAction() == ""
	})
	select {
	case extra := <-notes:
		t.Fatalf("refusal showed an extra toast: %+v", extra)
	case <-time.After(100 * time.Millisecond):
	}
	if got := fb.requestCount(); got != 1 {
		t.Fatalf("requests=%d want 1", got)
	}
}

func TestMergedFontNamesOrderAndDedup(t *testing.T) {
	got := mergedFontNames([]string{"Zebra", "apple"}, []string{"Apple", "Banana", "zebra"})
	want := []string{"Zebra", "apple", "Banana"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}

func TestCombinedSourceOrderFilterBothAndPaging(t *testing.T) {
	fb := &fakeLocalBackend{supported: true, perm: PermissionGranted, fonts: []Font{
		{Family: "Zeta Local"},
		{Family: "Local Serif"},
		{Family: "Alpha Local"},
		{Family: "roboto flex"},
		{Family: "alpha local"}, // duplicate of Alpha Local, case-insensitive
	}}
	s := NewPickerState(NewClient(fb), nil)
	s.Start()
	testwait.Until(t, 2*time.Second, "installed families to load", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return len(s.families) == 4
	})
	base := &fakeDesignSource{names: []string{"Roboto Flex", "Local Design", "Playfair Display"}}
	src := NewCombinedSource(base, s)

	query := func(filter string, offset, limit int) data.Page[string] {
		t.Helper()
		var got data.Page[string]
		var qerr error
		src.Query(filter, offset, limit, func(p data.Page[string], err error) {
			got, qerr = p, err
		})
		if qerr != nil {
			t.Fatal(qerr)
		}
		return got
	}
	check := func(label string, got, want []string) {
		t.Helper()
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Fatalf("%s = %v, want %v", label, got, want)
		}
	}

	all := query("", 0, 100)
	check("unfiltered", all.Items, []string{"Roboto Flex", "Local Design", "Playfair Display", "Alpha Local", "Local Serif", "Zeta Local"})
	if all.Total != 6 {
		t.Fatalf("unfiltered Total = %d, want 6", all.Total)
	}

	filtered := query("local", 0, 100)
	check("filter 'local'", filtered.Items, []string{"Local Design", "Alpha Local", "Local Serif", "Zeta Local"})
	if filtered.Total != 4 {
		t.Fatalf("filtered Total = %d, want 4", filtered.Total)
	}
	filteredUpper := query("LOCAL", 0, 100)
	check("filter 'LOCAL'", filteredUpper.Items, filtered.Items)

	page2 := query("", 3, 2)
	check("page offset 3 limit 2", page2.Items, []string{"Alpha Local", "Local Serif"})
	if page2.Total != 6 {
		t.Fatalf("paged Total = %d, want 6", page2.Total)
	}
	last := query("", 5, 10)
	check("last page", last.Items, []string{"Zeta Local"})
	if last.Total != 6 {
		t.Fatalf("last Total = %d, want 6", last.Total)
	}
	past := query("", 6, 10)
	if len(past.Items) != 0 || past.Total != 6 {
		t.Fatalf("past end = %+v, want empty with Total 6", past)
	}
}

func TestCombinedPickerListsAndFiltersBoth(t *testing.T) {
	fb := &fakeLocalBackend{supported: true, perm: PermissionGranted, fonts: []Font{
		{Family: "Zeta Local"},
		{Family: "Local Serif"},
		{Family: "Alpha Local"},
		{Family: "roboto flex"},
	}}
	s := NewPickerState(NewClient(fb), nil)
	s.Start()
	testwait.Until(t, 2*time.Second, "installed families to load", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return len(s.families) == 4
	})
	base := &fakeDesignSource{names: []string{"Roboto Flex", "Local Design", "Playfair Display"}}
	fp := inputs.NewFontPicker("fp")
	fp.SetQuerySource(NewCombinedSource(base, s))

	fp.Trigger().SetText("local")
	wantFiltered := []string{"Local Design", "Alpha Local", "Local Serif", "Zeta Local"}
	testwait.Until(t, 2*time.Second, "picker to query the filter", func() bool {
		return strings.Join(fp.Options(), "|") == strings.Join(wantFiltered, "|")
	})
	if got := fp.Options(); strings.Join(got, "|") != strings.Join(wantFiltered, "|") {
		t.Fatalf("filtered picker options = %v, want %v", got, wantFiltered)
	}

	fp.Trigger().SetText("")
	wantAll := []string{"Roboto Flex", "Local Design", "Playfair Display", "Alpha Local", "Local Serif", "Zeta Local"}
	testwait.Until(t, 2*time.Second, "picker to list design then installed", func() bool {
		return strings.Join(fp.Options(), "|") == strings.Join(wantAll, "|")
	})
	if got := fp.Options(); strings.Join(got, "|") != strings.Join(wantAll, "|") {
		t.Fatalf("unfiltered picker options = %v, want %v", got, wantAll)
	}
}
