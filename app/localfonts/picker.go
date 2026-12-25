package localfonts

import (
	"context"
	"sort"
	"strings"
	"sync"

	"example.com/garnish/app/fonts"
	"example.com/garnish/app/fontstore"
	"example.com/garnish/app/notify"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

const (
	localFontFooterLabel = "Use fonts from this computer"
	localFontBlockedText = "Fonts on this computer are blocked for this site. You can allow them in the browser's site settings."
)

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
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := strings.ToLower(sorted[i]), strings.ToLower(sorted[j])
		if a != b {
			return a < b
		}
		return sorted[i] < sorted[j]
	})
	for _, n := range sorted {
		k := strings.ToLower(n)
		if !seen[k] {
			seen[k] = true
			out = append(out, n)
		}
	}
	return out
}

// PickerState tracks permission and installed families for the font pickers of
// one page: which of them offer "Use fonts from this computer", and the
// installed names they list once permission is granted.
//
// **invariant:** Start never prompts; only the footer action, which a person
// activates, asks for permission.
type PickerState struct {
	client *Client
	notify notify.Func

	mu       sync.Mutex
	state    Permission
	families []string
	pickers  []*inputs.FontPicker
	attached map[*inputs.FontPicker]bool
	footers  map[*inputs.FontPicker]func()
	changes  core.Publisher[data.Change[string]]
}

// NewPickerState returns the state for one page's pickers over client. notifyFn
// carries the one toast a refusal shows.
func NewPickerState(client *Client, notifyFn notify.Func) *PickerState {
	return &PickerState{
		client:   client,
		notify:   notifyFn,
		attached: map[*inputs.FontPicker]bool{},
		footers:  map[*inputs.FontPicker]func(){},
	}
}

// Start reads only the permission state; when granted it loads the
// installed families in the background. It never shows a prompt.
func (s *PickerState) Start() {
	p, err := s.client.Permission(context.Background())
	if err != nil {
		s.mu.Lock()
		s.state = PermissionDenied
		s.mu.Unlock()
		s.refreshFooters()
		return
	}
	s.mu.Lock()
	s.state = p
	s.mu.Unlock()
	if p == PermissionGranted {
		go s.loadFamilies()
	}
	s.refreshFooters()
}

// SetNotify replaces the sink the refusal toast goes through.
func (s *PickerState) SetNotify(fn notify.Func) { s.notify = fn }

func (s *PickerState) loadFamilies() {
	fams, err := s.client.Families(context.Background())
	if err != nil {
		return
	}
	s.mu.Lock()
	s.families = fams
	pickers := append([]*inputs.FontPicker(nil), s.pickers...)
	s.mu.Unlock()
	for _, fp := range pickers {
		if fp.HasSource() {
			continue
		}
		fp.SetOptions(mergedFontNames(fp.Options(), fams))
	}
	s.changes.Publish(data.Change[string]{Kind: data.ChangeReload})
}

// Attach adds fp to the page's pickers: it gets the footer action while
// permission is still to be asked, and the installed families once granted.
// Attaching a picker twice, or a nil one, does nothing.
func (s *PickerState) Attach(fp *inputs.FontPicker) {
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
	handler := func() { go s.request() }
	s.footers[fp] = handler
	s.mu.Unlock()
	BindFooter(fp, handler)
	s.updateFooter(fp)
}

func (s *PickerState) updateFooter(fp *inputs.FontPicker) {
	s.mu.Lock()
	state := s.state
	s.mu.Unlock()
	if s.client.Supported() && state == PermissionPrompt {
		fp.SetFooterAction(localFontFooterLabel)
	} else {
		fp.SetFooterAction("")
	}
}

func (s *PickerState) refreshFooters() {
	s.mu.Lock()
	pickers := append([]*inputs.FontPicker(nil), s.pickers...)
	s.mu.Unlock()
	for _, fp := range pickers {
		s.updateFooter(fp)
	}
}

// request shows the permission prompt. On refusal it shows one toast
// and removes the footer action. It runs off the UI goroutine (the
// footer action handler starts it in a goroutine).
func (s *PickerState) request() {
	p, err := s.client.Request(context.Background())
	if err != nil {
		p = PermissionDenied
	}
	s.mu.Lock()
	s.state = p
	s.mu.Unlock()
	if p == PermissionDenied {
		s.notify.Warning("localfonts", localFontBlockedText)
	}
	if p == PermissionGranted {
		s.loadFamilies()
	}
	s.refreshFooters()
}

// CombinedSource merges a design-font source with installed families.
//
// **invariant:** a name is listed once, design families first.
type CombinedSource struct {
	base    data.QuerySource[string]
	state   *PickerState
	changes core.Publisher[data.Change[string]]
}

// combinedAllLimit asks the wrapped source for its whole matching list so
// the merge can page over design and installed families together.
const combinedAllLimit = 1 << 30

// NewCombinedSource returns base's families followed by the installed ones in
// state.
func NewCombinedSource(base data.QuerySource[string], state *PickerState) *CombinedSource {
	c := &CombinedSource{base: base, state: state}
	state.changes.Subscribe(func(data.Change[string]) {
		c.changes.Publish(data.Change[string]{Kind: data.ChangeReload})
	})
	return c
}

// Changes reports a reload when the installed families arrive.
func (c *CombinedSource) Changes() *core.Publisher[data.Change[string]] { return &c.changes }

// Query merges the design source's matches with the installed families
// that match filter, design first then installed alphabetically, and
// pages over the merged list so Total is the merged count.
func (c *CombinedSource) Query(filter string, offset, limit int, done func(data.Page[string], error)) {
	if c.base == nil {
		done(data.Page[string]{}, nil)
		return
	}
	c.base.Query(filter, 0, combinedAllLimit, func(p data.Page[string], err error) {
		if err != nil {
			done(p, err)
			return
		}
		c.state.mu.Lock()
		fams := append([]string(nil), c.state.families...)
		c.state.mu.Unlock()
		q := strings.ToLower(filter)
		installed := make([]string, 0, len(fams))
		for _, f := range fams {
			if q == "" || strings.Contains(strings.ToLower(f), q) {
				installed = append(installed, f)
			}
		}
		merged := mergedFontNames(p.Items, installed)
		total := len(merged)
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
		done(data.Page[string]{Items: merged[offset:end], Total: total}, nil)
	})
}

var _ data.QuerySource[string] = (*CombinedSource)(nil)

// LoadInstalledFamily handles a font pick for a family the browser may hold
// locally. It reports whether it took over the pick (and will call ready).
// A family with an AssetPath uses a local file only when it is a variable
// font with a wght axis; otherwise the registry loader downloads the asset
// on first use. A family without one is taken from the installed files, and
// only when it is actually installed; catalog families that are not installed
// fall through to the download path.
func LoadInstalledFamily(client *Client, env *fontstore.Env, family string, ready func()) bool {
	if client == nil || env == nil || family == "" || !client.Supported() || env.Registry.Has(family) {
		return false
	}
	_, hasAsset := fonts.AssetPath(family)
	if !hasAsset {
		installed := false
		for _, n := range client.CachedFamilies() {
			if strings.EqualFold(n, family) {
				installed = true
				break
			}
		}
		if !installed {
			return false
		}
	}
	var download func(string) ([]byte, error)
	if !hasAsset && env.Catalog != nil && env.Cache != nil {
		download = func(f string) ([]byte, error) {
			return env.Catalog.Download(context.Background(), f, env.Cache)
		}
	}
	go func() {
		defer ready()
		if data, err := client.Load(context.Background(), family, hasAsset, download); err == nil {
			_ = env.Registry.Register(family, data)
		}
		if ib, err := client.LoadItalic(context.Background(), family, hasAsset); err == nil {
			_ = env.Registry.RegisterItalic(family, ib)
		}
	}()
	return true
}
