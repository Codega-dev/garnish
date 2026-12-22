# garnish / pages / settings

The Settings page is garnish's app-settings form, persisted through the
appsettings store (`settings.json` under the user's config directory).
It holds connection config only: the data server URL (a desktop-only
control; in the browser the server is the page's own origin), the
per-user API key minted by SSO, and the codegen schema path
the Designer emits to. Schema preview/apply lives on the UML page, next
to the diagram it pushes; model routing lives server-side, so this page
offers no model controls.

<!-- Repo-side source for the server page garnish/pages/settings.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## Credentials

- **API key** — the SSO credential, the only credential garnish sends to
  omni.
  While set, the page shows a signed-in line and a sign-out action that
  clears the key; the action hides when there is nothing to clear. It is
  never prefilled or echoed: the field shows the configured state in its
  placeholder only, and typing replaces the value wholesale. Clearing the
  key flips the shell back to the sign-in gate on the next frame poll.
  Operator rights come from the signed-in person holding `system_admin`:
  schema apply and plugin approval run as that person.
- **Google Fonts API key** — optional, stored beside the API key in
  `settings.json` as `googleFontsAPIKey`. The page has no control for it:
  set it by editing that file. It is native-only (the browser build does
  not persist it). When it is set, the desktop designer fetches the full
  Google Fonts catalog at startup, on top of the bundled fonts.

Every edit writes the whole settings file immediately, so the form and
the on-disk file agree. Because the file holds the API key, the native
build writes it with mode `0600` inside its `garnish` configuration
directory created with mode `0700`; an existing file or directory with
wider permissions is tightened on the next save. Windows restricts access
through the per-user profile directory rather than mode bits.

## In the browser

In the browser the data server is the origin the page was served from
plus `/query`, always. The server URL and schema path controls are
hidden there: the server is the page's own origin and the schema path
is a local file path. The API key and the ask-first
switch persist in localStorage (`garnish_apikey`,
`garnish_prefs`); the schema path and view
directories are not persisted in the browser.

## No migration

The fields keep their names (`apiKey`), so existing
`settings.json` files need no migration: a leftover operator-token
line is ignored on load and dropped on the next save, and the browser
copy of the retired key is deleted on load. With no key set, the
designer starts at the sign-in gate and data panels stay hidden until
sign-in.
