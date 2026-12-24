# garnish / pages / theme

The Theme page is the full-page theme editor reached from the main navigation
rail. `ThemePage` (`pages/theme_page.go`, laid out by
`pages/theme_page.glimmer.go`) declares every editable token as a widget with
a stable id, so the designer can arrange the page while `populate` wires each
control to `app/themestate`. Edits preview live and persist through the theme
store.

<!-- Repo-side source for the server page garnish/pages/theme.md.
     Edit HERE and push with kbupload. -->

## What the user can do

- Edit the colour scheme: the colour-role tiles (`wireColorEdits`) and the
  categorical ramp, which can be reset per slot (`resetCategoricalSlot`).
- Edit the UI and Editor text-style scales: each role's FontCard family,
  rem, weight, spacing, colour and preview sample (`installTypoCards`,
  `installEditorTypoCards`, `wireFontCard`). Font pickers list bundled and
  catalog fonts; picking a non-bundled family downloads and registers it
  before the choice is written (`wireFontPickerStore`, `SetFonts`).
- Use fonts installed on the computer (`app/localfonts`, `pages/localfonts.go`):
  when the browser offers `queryLocalFonts` and permission is still prompt,
  every picker shows the footer action "Use fonts from this computer".
  Activating it asks for permission. Once granted, installed families are
  merged into every picker after the design fonts, alphabetically and without
  case-insensitive duplicates; typing filters both. Picking an installed
  family stores its name in the theme like any other family pick and renders
  it in its own face; the choice is not sent anywhere. When permission is
  denied the action is absent, and a refusal shows one toast: "Fonts on this
  computer are blocked for this site. You can allow them in the browser's site
  settings."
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
- Installed family names and font bytes through `app/localfonts`. At start
  only the permission state is read (never a prompt); if it is granted the
  installed list loads in the background and open pages update without a
  reload. Font bytes and family names are never sent to a server, logged or
  written to storage. For a family with an on-demand asset (`fonts.AssetPath`)
  a local copy is used only when it is a variable font with a `wght` axis, so
  a design renders the same on every machine; otherwise the asset downloads.
  A family without an asset uses its installed upright file closest to
  regular weight and registers its italic file when present. An unreadable or
  unparseable local file is skipped and the download is tried when there is
  one.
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
  the fallback face until the font arrives. A theme that names an installed
  family shows the fallback face on a computer that does not have it, as for
  any unknown family. A refused local-fonts prompt shows the blocked toast
  once and removes the footer action. Out-of-range numeric edits are clamped
  or ignored by the token setter rather than writing invalid tokens.
