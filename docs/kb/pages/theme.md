# garnish / pages / theme

The Theme page is the full-page theme editor reached from the main navigation
rail. `ThemePage` (`pages/theme_page.go`, laid out by
`pages/theme_page.glimmer.go`) declares every editable token as a widget with
a stable id, so the designer can arrange the page while `populate` wires each
control to `app/themestate`. Edits preview live and persist through the theme
store.

<!-- Repo-side source for the server page garnish/pages/theme.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## What the user can do

- Edit the colour scheme: the colour-role tiles (`wireColorEdits`) and the
  categorical ramp, which can be reset per slot (`resetCategoricalSlot`).
- Edit the UI and Editor text-style scales: each role's FontCard family,
  rem, weight, spacing, colour and preview sample (`installTypoCards`,
  `installEditorTypoCards`, `wireFontCard`). Font pickers list bundled and
  catalog fonts; picking a non-bundled family downloads and registers it
  before the choice is written (`wireFontPickerStore`, `SetFonts`).
- Edit editor chrome colours and dimensions through `themestate`
  (`installEditorChrome`, `EditEditorChrome`).
- Adjust the advanced spacing, sizing, motion and shape tokens, including the
  three shape roles Sharp, Soft and Pill (`seedAdvancedVisuals`,
  `wireAdvancedEdits`). Edited numbers persist on blur (`persistOnBlur`).
- Undo and redo theme edits with the shared undo/redo shortcuts while focus
  is inside the Theme page (`themestate.Undo`/`themestate.Redo`, bound by
  `MainPage.bindThemeUndoRedo`).

## Data it reads and writes

- The live theme through `themestate`: `themestate.Logical()` seeds the
  current tokens and text styles, and every control writes back with
  `themestate.EditTokens`, `themestate.EditTokensCoalesced`,
  `themestate.EditEditorChrome` or the role setters; `themestate.Save` on
  blur persists.
- The saved theme, one JSON document: `<user config dir>/garnish/theme.json` on
  the desktop, the `garnish_theme` key of localStorage in the browser build,
  which has no file system (`themestate.EnablePersistence`). Both load through
  the same migrations.
- Font options and faces from `fontstore.Env` (`app/fontstore`), attached
  after the async font catalog load by `MainPage.SetFonts`; font previews use
  the env's `FaceFor`.
- Theme preview rendering calls `PreviewThemePage(root)`, which reseeds the
  page's visual tiles without editing saved tokens.

## States

- Loading: `Build` declares the page chrome and controls; `NewThemePage`
  runs `populate` to seed every declared role and advanced token from
  `themestate.Logical()`, and `SetFonts` attaches the font store when it
  arrives. Before the store is attached, bundled families still work. In
  the browser build the eight bundled design fonts are not embedded: each
  is fetched from its own origin on first use (app/fonts.AssetPath), so a
  screen that never draws in that family never downloads it.
- Empty: missing or unconfigured tokens fall back to the shipped theme
  defaults; a categorical slot reset restores its default ramp.
- Error: a saved theme that cannot be read is kept beside the store under a
  `.damaged-<timestamp>` suffix, the default theme loads, and the user is told
  once at startup; the message names the file on the desktop and no file in
  the browser. Nothing saved is not an error.
- Error: a family that is not in the bundled fonts and cannot be downloaded
  still records the choice in the family token, but its preview renders in
  the fallback face until the font arrives. Out-of-range numeric edits are
  clamped or ignored by the token setter rather than writing invalid tokens.
