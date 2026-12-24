package pages

import (
	"context"
	"sort"
	"strings"
	"sync"

	"example.com/garnish/app/fontstore"
	"example.com/garnish/app/localfonts"
	"example.com/garnish/app/notify"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

const (
	localFontFooterLabel = "Use fonts from this computer"
	localFontBlockedText = "Fonts on this computer are blocked for this site. You can allow them in the browser's site settings."
)

// localFontsClient is the client pickers consult; tests replace it.
var localFontsClient = localfonts.Default

// mergedFontNames returns design names first, then installed families
// alphabetically, each name once (case-insensitive comparison).
func mergedFontNames(design, installed []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, n := range design {
		k := strings.ToLower(n)
		if !seen[k] {
			seen[k] = true
			out = append(out, n)
		}
	}
	sorted := append([]string(nil), installed...)
	sort.Strings(sorted)
	for _, n := range sorted {
		k := strings.ToLower(n)
		if !seen[k] {
			seen[k] = true
			out = append(out, n)
		}
	}
	return out
}

// localFontsState tracks permission and installed families for one page.
type localFontsState struct {
	client *localfonts.Client
	notify notify.Func

	mu       sync.Mutex
	state    localfonts.Permission
	families []string
	pickers  []*inputs.FontPicker
	attached map[*inputs.FontPicker]bool
	changes  core.Publisher[data.Change[string]]
}

func newLocalFontsState(client *localfonts.Client, notifyFn notify.Func) *localFontsState {
	return &localFontsState{client: client, notify: notifyFn, attached: map[*inputs.FontPicker]bool{}}
}

// start reads only the permission state; when granted it loads the
// installed families in the background. It never shows a prompt.
func (s *localFontsState) start() {
	p, err := s.client.Permission(context.Background())
	if err != nil {
		s.mu.Lock()
		s.state = localfonts.PermissionDenied
		s.mu.Unlock()
		s.refreshFooters()
		return
	}
	s.mu.Lock()
	s.state = p
	s.mu.Unlock()
	if p == localfonts.PermissionGranted {
		go s.loadFamilies()
	}
	s.refreshFooters()
}

func (s *localFontsState) loadFamilies() {
	fams, err := s.client.Families(context.Background())
	if err != nil {
		return
	}
	s.mu.Lock()
	s.families = fams
	pickers := append([]*inputs.FontPicker(nil), s.pickers...)
	s.mu.Unlock()
	for _, fp := range pickers {
		fp.SetOptions(mergedFontNames(fp.Options(), fams))
	}
	s.changes.Publish(data.Change[string]{Kind: data.ChangeReload})
}

// refreshOptions re-applies the installed families to every attached
// picker, preserving each picker's current design options.
func (s *localFontsState) refreshOptions() {
	s.mu.Lock()
	fams := append([]string(nil), s.families...)
	pickers := append([]*inputs.FontPicker(nil), s.pickers...)
	s.mu.Unlock()
	for _, fp := range pickers {
		if len(fams) > 0 {
			fp.SetOptions(mergedFontNames(fp.Options(), fams))
		}
	}
}

func (s *localFontsState) attach(fp *inputs.FontPicker) {
	if fp == nil {
		return
	}
	s.mu.Lock()
	if s.attached[fp] {
		s.mu.Unlock()
		return
	}
	s.attached[fp] = true
	s.pickers = append(s.pickers, fp)
	s.mu.Unlock()
	fp.SubscribeFooterAction(func() { s.request() })
	s.updateFooter(fp)
}

func (s *localFontsState) updateFooter(fp *inputs.FontPicker) {
	s.mu.Lock()
	state := s.state
	s.mu.Unlock()
	if s.client.Supported() && state == localfonts.PermissionPrompt {
		fp.SetFooterAction(localFontFooterLabel)
	} else {
		fp.SetFooterAction("")
	}
}

func (s *localFontsState) refreshFooters() {
	s.mu.Lock()
	pickers := append([]*inputs.FontPicker(nil), s.pickers...)
	s.mu.Unlock()
	for _, fp := range pickers {
		s.updateFooter(fp)
	}
}

// request shows the permission prompt. On refusal it shows one toast
// and removes the footer action.
func (s *localFontsState) request() {
	go func() {
		p, err := s.client.Request(context.Background())
		if err != nil {
			p = localfonts.PermissionDenied
		}
		s.mu.Lock()
		s.state = p
		s.mu.Unlock()
		if p == localfonts.PermissionDenied {
			s.notify.Warning("localfonts", localFontBlockedText)
		}
		if p == localfonts.PermissionGranted {
			s.loadFamilies()
		}
		s.refreshFooters()
	}()
}

// requestSync is the testable synchronous form of request.
func (s *localFontsState) requestSync() {
	p, err := s.client.Request(context.Background())
	if err != nil {
		p = localfonts.PermissionDenied
	}
	s.mu.Lock()
	s.state = p
	s.mu.Unlock()
	if p == localfonts.PermissionDenied {
		s.notify.Warning("localfonts", localFontBlockedText)
	}
	if p == localfonts.PermissionGranted {
		s.loadFamilies()
	}
	s.refreshFooters()
}

// combinedFontSource merges a design-font source with installed families.
type combinedFontSource struct {
	base    *fontstore.Source
	state   *localFontsState
	changes core.Publisher[data.Change[string]]
}

func newCombinedFontSource(base *fontstore.Source, state *localFontsState) *combinedFontSource {
	c := &combinedFontSource{base: base, state: state}
	state.changes.Subscribe(func(data.Change[string]) {
		c.changes.Publish(data.Change[string]{Kind: data.ChangeReload})
	})
	return c
}

func (c *combinedFontSource) Changes() *core.Publisher[data.Change[string]] { return &c.changes }

func (c *combinedFontSource) Query(filter string, offset, limit int, done func(data.Page[string], error)) {
	if c.base == nil {
		done(data.Page[string]{Items: nil, Total: 0}, nil)
		return
	}
	c.base.Query(filter, offset, limit, func(p data.Page[string], err error) {
		if err != nil {
			done(p, err)
			return
		}
		c.state.mu.Lock()
		fams := append([]string(nil), c.state.families...)
		c.state.mu.Unlock()
		installed := fams[:0]
		for _, f := range fams {
			if filter == "" || strings.Contains(strings.ToLower(f), strings.ToLower(filter)) {
				installed = append(installed, f)
			}
		}
		merged := mergedFontNames(p.Items, installed)
		if offset < len(merged) {
			end := offset + limit
			if end > len(merged) {
				end = len(merged)
			}
			merged = merged[offset:end]
		} else {
			merged = nil
		}
		done(data.Page[string]{Items: merged, Total: len(merged)}, nil)
	})
}

var _ data.QuerySource[string] = (*combinedFontSource)(nil)
