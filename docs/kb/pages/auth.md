# garnish / pages / auth

Sign-in is Google SSO through omni's OIDC flow, which exists in both
builds: natively a loopback listener opens the system browser, and in a
browser build a same-tab redirect, so `DesktopAuthSupported` is true in
both. "Sign in with Google" opens the
browser, omni mints a per-user API key, and the app stores it as
`apiKey` in the app settings. No login form is built here; the flow
routes through the existing SSO pages (`pages/auth.go`).

<!-- Repo-side source for the server page garnish/pages/auth.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## Data traffic is per-user, never operator

The SSO-minted per-user key is the only credential garnish sends to omni:
`appsettings.DataToken()` returns `APIKey` and nothing else, so everyday
designer traffic never runs as the operator. `HasDataToken()` reports
whether a key is stored. When there is no key the designer shows a
sign-in affordance: at startup the AuthPage owns the window, and inside
the shell an embedded AuthPage gate shows while the data-bearing rail
hides (toggled with `SetVisible`, flipped back when the key is saved).

Operator rights come from the signed-in person holding `system_admin`:
schema apply and plugin approval run as that person.

## Failure and offline

Any data source that receives a 401 calls `authstate.Fail()`, which
clears the stale key and raises the re-auth signal the game loop polls;
a 401 with no key stored is left alone (offline session — SSO re-auth
would fix nothing). "Use offline" enters the shell
with no credential: local work (designer, theme editor, files) is
unaffected and data pages stay empty until the user signs in.

## The sign-in card

`AuthPage.Build` (`pages/auth_page.glimmer.go`) declares the whole card:
title, subtitle, the primary "Sign in with ..." button, "Use offline", the
status list and the email-passcode note (hidden until the server lists an
email connection). Its `// Wires` section binds the primary button to
`onPrimarySignIn` and "Use offline" to `useOffline`, so the designer's
Connect tab sees every connection on the page. `SetConnections` (from
`/auth/connections`) only toggles visibility and text: the primary button
signs in through the first OIDC connection, and with none the subtitle says
no sign-in method is configured. Extra sign-in buttons for further OIDC
connections are built dynamically from server data.

The card declares a fixed width in `Build()` (`SetFixedSize(320, 0)`, height
left to the content), so the full-width sign-in buttons span the card, not the
page. This keeps the one Filled primary inside the `button-area-budget` share
at 1000x700, in both the startup page and the gate embedded in the shell.

## The connections list and its retries

The gate fetches `/auth/connections` from `Update`. A failure keeps the
default single-button layout and is retried after 2 seconds, doubling with
each further consecutive failure to a 60-second cap. The first failure of a
streak is logged and the rest are not. A success is final: the list is never
fetched again. The gate embedded in the shell keeps running while hidden,
because glimmer updates hidden widgets, which is why the cap matters.

## States

- Loading: the connections list is fetched on update; the card shows the
  default single-button layout until it arrives.
- Empty: no OIDC connections configured shows "no sign-in method is
  configured".
- Error: a failed fetch keeps the default layout and retries with backoff.
EOF
echo done