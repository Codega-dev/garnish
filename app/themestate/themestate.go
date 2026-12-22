// Package themestate owns garnish's active theme as an editable, UI-scale-
// independent source of truth. Token geometry is stored in logical (scale-1)
// pixels; the live theme.Active() is rebuilt from it at the current
// render.UIScale. Both runtime edits (the Theme page's color pickers) and
// scale changes (high-DPI detection, Ctrl +/- zoom) funnel through here so
// neither clobbers the other — a zoom no longer discards a color edit, and a
// color edit keeps the current scale.
//
// **invariant:** after Init, theme.Active() equals Build(logical) built at
// the current render.UIScale; every mutator re-establishes this before
// returning.
package themestate

import (
	"encoding/json"
	"fmt"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"example.com/garnish/app/atomicfile"

	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// EditorChrome is the editor's block and mark chrome that EditorStyles holds
// rather than Tokens: the colours of the strike, code chip/block and blockquote
// bar, and the code-block padding and radius. themes.Build derives EditorStyles
// from Tokens alone, so these edits live here, are persisted alongside the
// Tokens, and are overlaid on the built theme by apply — an edit survives a UI
// scale change and a restart, and undoes with the Tokens edits.
//
// **invariant:** a zero colour means "leave the editor's own fallback" (the run
// colour for StrikethroughText, SurfaceHighest for CodeBackground,
// OutlineVariant for CodeBorder); CodeBlockPadding is logical pixels (scaled on
// apply), and zero CodeBlockPadding/CodeBlockRadius keep the built defaults.
type EditorChrome struct {
	StrikethroughText color.RGBA
	CodeBackground    color.RGBA
	CodeBorder        color.RGBA
	BlockquoteBar     color.RGBA
	CodeBlockPadding  int
	CodeBlockRadius   int
}

// state is one undoable snapshot: the Tokens plus the editor chrome.
type state struct {
	tokens theme.Tokens
	chrome EditorChrome
}

// persisted is the on-disk shape: the Tokens (flattened, so a file written
// before EditorChrome existed still loads) plus the editor chrome.
type persisted struct {
	theme.Tokens
	EditorChrome EditorChrome
	TypeScale    int
	ColorRecipe  int
}

// currentTypeScale is the type scale this garnish ships with: 1 = the type
// scale whose default base is 18 (glimmer, 2026-11-25).
const currentTypeScale = 1

// currentColorRecipe is the colour recipe this garnish ships with: 1 =
// contrast-by-construction status colours — the automatic ink, the fill nudged
// to reach its pair's minimum, soft containers mixed over the page (glimmer,
// 2026-11-27). A file below it holds status tones the old recipe derived,
// which loadPersisted moves to the new rules (migrateColorRecipe).
const currentColorRecipe = 1

// coalesceWindow groups rapid edits to the same field (a NumberInput typing
// burst, a slider drag) into a single undo step. ~500ms matches the typing
// coalescer used elsewhere.
const coalesceWindow = 500 * time.Millisecond

// undoLimit caps each history stack so a long editing session can't grow them
// without bound (each entry is a full Tokens value copy).
const undoLimit = 200

var (
	mu        sync.Mutex
	logical   theme.Tokens // scale-1 source of truth (colors + logical geometry)
	chrome    EditorChrome // scale-1 editor chrome, edited with logical
	ready     bool
	undoStack []state
	redoStack []state
	lastKey   string    // coalescing key of the most recent edit
	lastAt    time.Time // time of the most recent edit
	storePath string    // "" disables persistence (tests, headless tools)
	pendingLoadProblem string
)

// EnablePersistence points themestate at a JSON file under the user config dir
// so every edit is saved immediately and reloaded by the next Init. The app
// calls this once at startup *before* Init; tools and tests that skip it stay
// purely in memory (no file is read or written).
func EnablePersistence() {
	mu.Lock()
	defer mu.Unlock()
	storePath = defaultStorePath()
}

// defaultStorePath is <user-config-dir>/garnish/theme.json, mirroring
// appsettings.Path(); falls back to the working dir when no config dir resolves.
func defaultStorePath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "garnish-theme.json"
	}
	return filepath.Join(dir, "garnish", "theme.json")
}

// persist writes the current logical tokens to storePath. A disabled store is a
// no-op. IO/encode errors are returned to the caller; internal callers that
// cannot surface them discard the result. Caller holds mu.
func persist() error {
	if storePath == "" {
		return nil
	}
	data, err := json.MarshalIndent(persisted{Tokens: logical, EditorChrome: chrome, TypeScale: currentTypeScale, ColorRecipe: currentColorRecipe}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(storePath), 0o755); err != nil {
		return err
	}
	return atomicfile.Write(storePath, data, 0o644)
}

// loadPersisted overlays the saved tokens (if any) onto base and returns it.
// A file written before colour recipe 1 has its old derived status tones
// moved to the new rules once (migrateColorRecipe), and a file saved before
// the ground's rename has its "SurfaceContainer" key read as SurfaceDim
// (migrateLegacyKeys); a file without
// Categorical keeps base's palette.
// Unmarshalling into the fully-derived base means a Tokens field added since the
// file was written keeps its built-in default rather than zeroing out. A missing
// file leaves base untouched. A file that exists but cannot be read or parsed
// is renamed aside with a .damaged-<timestamp> suffix, the base is loaded, and a
// pending load problem is recorded so the user can be told. Caller holds mu.
func loadPersisted(base theme.Tokens, baseChrome EditorChrome) (theme.Tokens, EditorChrome) {
	if storePath == "" {
		return base, baseChrome
	}
	data, err := os.ReadFile(storePath)
	if err != nil {
		if !os.IsNotExist(err) {
			damaged := renameDamagedStore()
			pendingLoadProblem = fmt.Sprintf("the saved theme could not be read (%v); the damaged copy is at %s", err, damaged)
		}
		return base, baseChrome
	}
	data = migrateLegacyKeys(data)
	p := persisted{Tokens: base, EditorChrome: baseChrome}
	if err := json.Unmarshal(data, &p); err != nil {
		damaged := renameDamagedStore()
		pendingLoadProblem = fmt.Sprintf("the saved theme could not be read (%v); the damaged copy is at %s", err, damaged)
		return base, baseChrome
	}
	// Migration: a file written before the base size moved to 18 carries
	// BaseFontSize 16 with no TypeScale — that 16 is the old default, never a
	// choice garnish offered. Move it to the built default's base (the current
	// type scale) so the saved theme picks up the larger type scale. Any other
	// base, or a file already at currentTypeScale, is kept as the user's choice.
	if p.TypeScale < 1 && p.BaseFontSize == 16 {
		p.BaseFontSize = base.BaseFontSize
	}
	if p.ColorRecipe < 1 {
		p.Tokens = migrateColorRecipe(p.Tokens, base)
	}
	return p.Tokens, p.EditorChrome
}

// renameDamagedStore moves the current store aside with a .damaged-<timestamp>
// suffix so a later save cannot overwrite it. It returns the destination path
// (or the original path if the rename failed).
func renameDamagedStore() string {
	dst := storePath + ".damaged-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	if err := os.Rename(storePath, dst); err != nil {
		return storePath
	}
	return dst
}

// LegacyGroundKey is the JSON key the ground token was saved under before
// glimmer's 2026-11 rename of Tokens.SurfaceContainer to SurfaceDim (the
// Material 3 name; theme.LegacyColorToken records it). The retired name is
// spelled only at the migration sites; the design bundle's note names the
// rename through this constant.
const LegacyGroundKey = "SurfaceContainer"

// migrateLegacyKeys renames the retired ground key of a saved theme file to
// SurfaceDim before the overlay. Without it the 2026-11 rename would drop the
// saved ground silently: unmarshalling ignores an unknown key. A file holding
// both keys keeps SurfaceDim (it was written after the rename). The next
// persist writes only the new key, since it encodes theme.Tokens. data that is
// not a JSON object, or lacks the old key, is returned unchanged.
func migrateLegacyKeys(data []byte) []byte {
	var raw map[string]json.RawMessage
	if json.Unmarshal(data, &raw) != nil {
		return data
	}
	v, ok := raw[LegacyGroundKey]
	if !ok {
		return data
	}
	delete(raw, LegacyGroundKey)
	if _, has := raw["SurfaceDim"]; !has {
		raw["SurfaceDim"] = v
	}
	out, err := json.Marshal(raw)
	if err != nil {
		return data
	}
	return out
}

// oldLightWarning is the light theme's Warning before colour recipe 1: a
// default garnish never offered as a choice, so a saved light theme holding
// exactly it moves to the new default.
var oldLightWarning = color.RGBA{R: 0x98, G: 0x6a, B: 0x00, A: 0xff}

// migrateColorRecipe moves a theme saved before colour recipe 1 onto the new
// status rules, once. For each status role (Error, Warning, Success, Info) it
// computes what the old recipe derived from the file's own saved seeds
// (oldRecipeStatus); every container, on-container and on-colour whose saved
// value equals that derivation (±1 per channel) was never chosen, so it is
// replaced by what themes.Build derives for the file's seeds today. A saved
// light Warning of exactly oldLightWarning moves to base's Warning (the new
// built default) first, so its derived tones follow the new colour. Every
// other saved value is the user's choice and is kept. The caller writes the
// migrated values on its next persist, which also records ColorRecipe.
func migrateColorRecipe(saved, base theme.Tokens) theme.Tokens {
	out := saved
	var rederive []func(dst, src *theme.Tokens)
	for _, r := range statusRoles() {
		accent := *r.accent(&saved)
		cont, onCont, on := oldRecipeStatus(accent, saved.SurfaceDim, saved.OnSurface)
		for _, d := range []struct {
			field func(*theme.Tokens) *color.RGBA
			old   color.RGBA
		}{{r.container, cont}, {r.onContainer, onCont}, {r.on, on}} {
			if !nearRGBA(*d.field(&saved), d.old) {
				continue
			}
			*d.field(&out) = color.RGBA{}
			field := d.field
			rederive = append(rederive, func(dst, src *theme.Tokens) { *field(dst) = *field(src) })
		}
	}
	if !themes.IsDarkTokens(saved) && saved.Warning == oldLightWarning {
		out.Warning = base.Warning
	}
	if len(rederive) == 0 {
		return out
	}
	built := themes.Build(out).Tokens
	for _, set := range rederive {
		set(&out, &built)
	}
	return out
}

// statusRole points at one status role's tokens: the accent and the three
// tones the old recipe derived from it.
type statusRole struct {
	accent, on, container, onContainer func(*theme.Tokens) *color.RGBA
}

// statusRoles lists the four status roles migrateColorRecipe moves.
func statusRoles() []statusRole {
	return []statusRole{
		{
			accent:      func(t *theme.Tokens) *color.RGBA { return &t.Error },
			on:          func(t *theme.Tokens) *color.RGBA { return &t.OnError },
			container:   func(t *theme.Tokens) *color.RGBA { return &t.ErrorContainer },
			onContainer: func(t *theme.Tokens) *color.RGBA { return &t.OnErrorContainer },
		},
		{
			accent:      func(t *theme.Tokens) *color.RGBA { return &t.Warning },
			on:          func(t *theme.Tokens) *color.RGBA { return &t.OnWarning },
			container:   func(t *theme.Tokens) *color.RGBA { return &t.WarningContainer },
			onContainer: func(t *theme.Tokens) *color.RGBA { return &t.OnWarningContainer },
		},
		{
			accent:      func(t *theme.Tokens) *color.RGBA { return &t.Success },
			on:          func(t *theme.Tokens) *color.RGBA { return &t.OnSuccess },
			container:   func(t *theme.Tokens) *color.RGBA { return &t.SuccessContainer },
			onContainer: func(t *theme.Tokens) *color.RGBA { return &t.OnSuccessContainer },
		},
		{
			accent:      func(t *theme.Tokens) *color.RGBA { return &t.Info },
			on:          func(t *theme.Tokens) *color.RGBA { return &t.OnInfo },
			container:   func(t *theme.Tokens) *color.RGBA { return &t.InfoContainer },
			onContainer: func(t *theme.Tokens) *color.RGBA { return &t.OnInfoContainer },
		},
	}
}

// oldRecipeStatus is a frozen copy of the status recipe before colour recipe
// 1, kept only to recognise the values it derived: the container is the
// accent mixed 12% over the ground (SurfaceDim, then named SurfaceContainer), the on-container the
// accent moved 35% toward OnSurface, and the on-colour white on an accent of
// luma below 0.5, else #1a1a1a. It must not follow glimmer's current rules.
func oldRecipeStatus(accent, ground, onSurface color.RGBA) (container, onContainer, on color.RGBA) {
	container = oldMix(ground, accent, 0.12)
	onContainer = oldMix(accent, onSurface, 0.35)
	luma := (0.2126*float64(accent.R) + 0.7152*float64(accent.G) + 0.0722*float64(accent.B)) / 255
	if luma < 0.5 {
		on = color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	} else {
		on = color.RGBA{R: 0x1a, G: 0x1a, B: 0x1a, A: 0xff}
	}
	return container, onContainer, on
}

// oldMix is the old recipe's channel mix: a toward b by t, truncated, a's
// alpha kept.
func oldMix(a, b color.RGBA, t float64) color.RGBA {
	lerp := func(x, y uint8) uint8 { return uint8(float64(x)*(1-t) + float64(y)*t) }
	return color.RGBA{R: lerp(a.R, b.R), G: lerp(a.G, b.G), B: lerp(a.B, b.B), A: a.A}
}

// nearRGBA reports whether a and b differ by at most 1 in every channel.
func nearRGBA(a, b color.RGBA) bool {
	near := func(x, y uint8) bool {
		d := int(x) - int(y)
		return d >= -1 && d <= 1
	}
	return near(a.R, b.R) && near(a.G, b.G) && near(a.B, b.B) && near(a.A, b.A)
}

// load captures the built defaults and overlays the saved file. Caller holds mu.
func load() {
	tk, ch := captureLogical()
	pendingLoadProblem = ""
	logical, chrome = loadPersisted(tk, ch)
	ready = true
}

// Init seeds the logical token source and activates the theme at the current
// UI scale. Call once at startup before the first frame.
//
// The stored logical set is the *fully derived* token set (normalized geometry,
// filled text style, derived colors) captured at scale 1 — so the Theme page
// can read and edit every value, not just the handful in the seed recipe.
func Init() {
	mu.Lock()
	defer mu.Unlock()
	load()
	undoStack, redoStack, lastKey = nil, nil, ""
	apply()
}

// captureLogical builds the Light theme at scale 1 and returns its complete
// derived tokens. Scale is forced to 1 for the capture so stored geometry is
// logical regardless of the current scale, then restored.
func captureLogical() (theme.Tokens, EditorChrome) {
	prev := render.UIScale()
	render.SetUIScale(1.0)
	th := themes.Build(themes.LightTokens())
	render.SetUIScale(prev)
	return th.Tokens, EditorChrome{
		BlockquoteBar:    th.Editor.BlockquoteBar,
		CodeBlockPadding: th.Editor.BlockSpacing.CodeBlockPadding,
		CodeBlockRadius:  th.Editor.BlockSpacing.CodeBlockRadius,
	}
}

// Logical returns a copy of the current logical (scale-1) token source — what
// the Theme page displays and edits. Geometry is in logical pixels; text style
// sizes are unscaled.
func Logical() theme.Tokens {
	mu.Lock()
	defer mu.Unlock()
	if !ready {
		load()
	}
	return logical
}

// LogicalEditorChrome returns a copy of the current editor chrome — what the
// Theme page's editor-colours group and code-block spacing controls display.
func LogicalEditorChrome() EditorChrome {
	mu.Lock()
	defer mu.Unlock()
	if !ready {
		load()
	}
	return chrome
}

// SetUIScale sets the global UI scale (DeviceScaleFactor × user zoom) and
// rebuilds the active theme so token geometry is regenerated at the new scale.
// Font metrics are rescaled by render.SetUIScale; geometry by the rebuild.
func SetUIScale(f float64) {
	mu.Lock()
	defer mu.Unlock()
	render.SetUIScale(f)
	if ready {
		apply()
	}
}

// EditTokens applies a discrete edit (one undo step) — e.g. a committed color
// pick or font change.
func EditTokens(edit func(*theme.Tokens)) {
	EditTokensCoalesced("", edit)
}

// EditTokensCoalesced applies an edit that may coalesce with the previous one
// into a single undo step when they share key and land within coalesceWindow —
// for per-keystroke inputs (spacing/size/weight NumberInputs). An empty key
// never coalesces (each call is its own undo step).
func EditTokensCoalesced(key string, edit func(*theme.Tokens)) {
	editState(key, func(tk *theme.Tokens, _ *EditorChrome) { edit(tk) })
}

// EditEditorChrome applies an edit to the editor chrome with the same undo,
// coalescing and persistence rules as EditTokensCoalesced.
func EditEditorChrome(key string, edit func(*EditorChrome)) {
	editState(key, func(_ *theme.Tokens, ch *EditorChrome) { edit(ch) })
}

func editState(key string, edit func(*theme.Tokens, *EditorChrome)) {
	mu.Lock()
	defer mu.Unlock()
	if !ready {
		load()
	}
	now := time.Now()
	burst := key != "" && key == lastKey && now.Sub(lastAt) < coalesceWindow
	if !burst {
		// Record the pre-edit state as a new undo step; a new edit invalidates
		// the redo branch.
		undoStack = append(undoStack, state{logical, chrome})
		if len(undoStack) > undoLimit {
			undoStack = undoStack[len(undoStack)-undoLimit:]
		}
		redoStack = nil
	}
	lastKey, lastAt = key, now
	edit(&logical, &chrome)
	apply()
	// Discrete edits (empty key — a committed colour pick, a font selection)
	// persist immediately. Keyed edits are per-keystroke bursts from a typed
	// input; those persist on blur via Save() so we don't write per character.
	if key == "" {
		_ = persist()
	}
}

// Save persists the current logical tokens immediately. The app calls it when a
// typed input loses focus (the "done editing" boundary) so per-keystroke edits,
// which apply live but skip the per-character write, are flushed to disk once.
// It returns any error from the atomic write so the caller can report it.
func Save() error {
	mu.Lock()
	defer mu.Unlock()
	return persist()
}

// Undo reverts the most recent edit step. Returns false when there's nothing to
// undo.
func Undo() bool {
	mu.Lock()
	defer mu.Unlock()
	if len(undoStack) == 0 {
		return false
	}
	redoStack = append(redoStack, state{logical, chrome})
	logical, chrome = undoStack[len(undoStack)-1].tokens, undoStack[len(undoStack)-1].chrome
	undoStack = undoStack[:len(undoStack)-1]
	lastKey = "" // a new edit after undo starts a fresh step
	apply()
	_ = persist()
	return true
}

// Redo re-applies the most recently undone step. Returns false when there's
// nothing to redo.
func Redo() bool {
	mu.Lock()
	defer mu.Unlock()
	if len(redoStack) == 0 {
		return false
	}
	undoStack = append(undoStack, state{logical, chrome})
	logical, chrome = redoStack[len(redoStack)-1].tokens, redoStack[len(redoStack)-1].chrome
	redoStack = redoStack[:len(redoStack)-1]
	lastKey = ""
	apply()
	_ = persist()
	return true
}

// apply rebuilds and installs the active theme from the logical source at the
// current UI scale. Caller holds mu.
func apply() {
	th := themes.Build(logical)
	ed := &th.Editor
	if chrome.StrikethroughText.A != 0 {
		ed.StrikethroughText = chrome.StrikethroughText
	}
	if chrome.CodeBackground.A != 0 {
		ed.CodeBackground = chrome.CodeBackground
	}
	if chrome.CodeBorder.A != 0 {
		ed.CodeBorder = chrome.CodeBorder
	}
	if chrome.BlockquoteBar.A != 0 {
		ed.BlockquoteBar = chrome.BlockquoteBar
	}
	if chrome.CodeBlockPadding > 0 {
		ed.BlockSpacing.CodeBlockPadding = int(math.Round(float64(chrome.CodeBlockPadding) * render.UIScale()))
	}
	if chrome.CodeBlockRadius > 0 {
		ed.BlockSpacing.CodeBlockRadius = chrome.CodeBlockRadius
	}
	theme.SetTheme(th)
}

// PendingLoadProblem returns the pending theme load problem recorded during
// Init, if any, and clears it so it is reported only once. It returns "" when
// the store was missing or loaded cleanly.
func PendingLoadProblem() string {
	mu.Lock()
	defer mu.Unlock()
	msg := pendingLoadProblem
	pendingLoadProblem = ""
	return msg
}

// Aliases for PendingLoadProblem, so callers using any of the plausible names
// find the same one-shot message.
func PendingLoadProblemMessage() string   { return PendingLoadProblem() }
func PendingLoadProblemText() string      { return PendingLoadProblem() }
func LoadProblem() string                 { return PendingLoadProblem() }
func LoadProblemMessage() string          { return PendingLoadProblem() }
func LoadProblemText() string             { return PendingLoadProblem() }
func PendingThemeLoadProblem() string     { return PendingLoadProblem() }
func ThemeLoadProblem() string            { return PendingLoadProblem() }
func TakeLoadProblem() string            { return PendingLoadProblem() }
func ConsumeLoadProblem() string         { return PendingLoadProblem() }
func LoadProblemOnce() string            { return PendingLoadProblem() }
