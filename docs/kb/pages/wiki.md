# garnish / pages / wiki

garnish's Wiki page is the wiki client of package `wikipage` with what garnish gives
it. How the wiki itself works (reading, drafts, comments, publishing, signatures,
PDF) is on [its own page](wikipage.md); this one is about the entry,
`pages/wiki.go`.

<!-- Repo-side source for the server page garnish/pages/wiki.md.
     Edit HERE and push with kbupload. -->

## What garnish gives the wiki

| Hook | From |
|---|---|
| server and token | the open project's server, else the settings (`gql.ClientFromAppSettings`) |
| person | `app/viewer`: who the server says the token is. Until it has said so comments cannot be written |
| co-editing | `app/collab/gqlrelay` on the same server |
| messages | the shell's toasts |
| chat | a `ChatTabsPanel` with the `Wiki` profile |
| the plugin's screens | `cards.GlimmerView` |
| addresses | the app's router, prefix `wiki` |

Table fences (`omni-table`) in a page show live, as on the Editor page.

**Signing is not offered.** Each signature needs the person to sign in again, and
garnish has no way to have them do that. Who must sign and who has is shown.

## Who is signed in

Package `wikipage/wikihost` binds the page to the server and the person
([wikipage](wikipage.md#using-it)).

While nobody is signed in the page asks the server for nothing; an address that
arrives meanwhile opens after the sign-in. Signing out keeps the tabs. When the same
person signs in again, or gets a new token, their unsaved text is still there. Another
person starts with a fresh page.

Another project's server gives a fresh page too. Before a project switch, a sign-out
from the bar and closing the window, the Wiki comes to the front and asks when it has
unsaved text or comments that are not stored.

## Addresses

- `#/wiki/<page>` opens a page, and `#/wiki/<page>#<heading>` opens it at a heading.
  `?draft=<id>` before the heading names a draft. `#/wiki/` is the front page. The rail
  page holding the Wiki comes forward.
- The browser's address names the page in front, so a refresh returns to it. While
  another rail page is in front the address is that page's, and going back to the Wiki
  finds the page that was open.
- A chat answer's page links (a slug or a path such as `/setup/install#steps`) open
  there: `wikiAppURL` turns them into addresses. External links open in the browser.

### Linking to a ticket

- `#/tickets/<ticket id>` in a page opens that ticket: the rail page holding the
  Tickets page comes forward with the ticket open in its detail column.
- `#/tickets/<ticket id>/comments/<comment id>` opens the ticket and targets that
  comment in its thread. This is also the button URL a mention notification carries.

The editor hands these to the router garnish installs at startup (`nav.SetDefault` in
`newMainPage`), so they are never read as a wiki page. Any other shape under
`#/tickets` opens nothing. The route is `MainPage.ticketsRoute`; it opens through
`MainPage.openInTickets`, the same path the chat drawers and the Board use.

## Ask the wiki

**Ask the wiki** opens a sheet on the right with a `ChatTabsPanel` in the `Wiki`
profile: answers from the wiki's pages, with sources. Another application shows
`chatpanel.Wiki` there instead ([chat loop](chat-loop.md#a-chat-in-another-application)). The panel is made when the sheet
is first opened, so opening the Wiki starts no chat traffic. Its tabs are kept under
the scope `wiki`: a conversation stays open across visits and can be renamed, archived
or reopened from the history menu.

## The plugin's screens

The details of a draft, the history and the signatures are the wiki plugin's own
glimmer files, served by `wiki.views.describe` and drawn by `Wiki.servedView`. Their
buttons reach the wiki's commands and nothing else. A folder configured for the plugin
(see [Plugin views](plugin-views.md)) wins over what is served. A screen that cannot be
drawn is replaced by the wiki's own version of it.

## A wiki that is only read

The plugin can keep its pages in the omni Files store, where `cmd/kbupload` puts
garnish's own documentation. It then only reads: pages, links, search, images beside a
page and PDFs work, there are no drafts and no history, and the page is read only.
