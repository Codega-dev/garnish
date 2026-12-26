# garnish / pages / auth

Sign-in is Google SSO through omni's OIDC flow, which exists in both
builds: natively a loopback listener opens the system browser, and in a
browser build a same-tab redirect, so `DesktopAuthSupported` is true in
both. "Sign in with Google" opens the
browser, omni mints a per-user API key, and the app stores it as
`apiKey` in the app settings. No login form is built here; the flow
routes through the existing SSO pages (`pages/auth.go`).

<!-- Repo-side source for the server page garnish/pages/auth.md.
     Edit HERE and push with kbupload. -->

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

## Native sign-in callback

The flow is package `app/signin`, which any application on garnish's packages can use
(`signin.Start`); `app/userstore` keeps small values such as the key for one that has no
settings of garnish's kind.

On the native (loopback) build, `signin.Start` binds a one-shot listener on
`127.0.0.1:0` and opens the browser at omni's `/auth/<connection>/login` with
`redirect=http://127.0.0.1:<port>/cb/<nonce>`, where `<nonce>` is a fresh
random value (at least 128 bits from `crypto/rand`, URL-safe) generated per
attempt. Only a request to that exact `/cb/<nonce>` path carrying a non-empty
`token` completes the sign-in; any other path (including bare `/cb`) answers
404 and cannot cancel the attempt. The listener checks the `Host` header
against its own `127.0.0.1:<port>` to block DNS rebinding.

On success the attempt finishes with the token and the callback answers
`303 See Other` to `/done/<nonce>` on the same listener, which serves the
"You're signed in" page with no token in its URL; both responses carry
`Cache-Control: no-store` and `Referrer-Policy: no-referrer`. The listener
stays up long enough to serve that follow-up page and otherwise keeps the
existing five-minute overall timeout.

## Web sign-in callback

In the browser build the omni OAuth callback returns to the app with the
minted key in the URL fragment (`#token=…`), which never reaches the
server. The page script stores it only when this tab started the sign-in
(the per-tab `garnish_sso_attempt` flag in `sessionStorage` is set);
a `#token=` arriving without that flag is scrubbed from the URL and is not
stored, so a shared link cannot replace the viewer's key. A `?token=`
query parameter is ignored and scrubbed. A sign-in button in the running app sets
the same flag (`signin.Start`). An application with text that is not saved asks for
`KeepPage`: the sign-in then has a window of its own, and the page script there stores
the key and closes it. garnish does not. External links open with
`noopener,noreferrer`.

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
