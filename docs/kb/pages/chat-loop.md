# Chat loop

The built-in chat tab is not a garnish loop any more. Garnish owns
the panel, the profile table and the adapter to omni; glimmer owns
the turn loop; omni owns the conversation store and the /v1 and /mcp
servers. Thread mode (a bound ticket) and harness mode (mci, through
`app/chatclient`) are unchanged.

## What each side owns

- **glimmer `llmchat`** — the turn loop: `llmchat.Session` runs one
  conversation against an OpenAI-compatible /v1 server, streaming
  rounds, running tool calls, asking the approver before a tool that
  needs approval, and sinking accumulated rows. `llmchat.Client`
  reads the model list. `llmchat.NewActionSource` exposes the
  application's action registry as tools; `llmchat.Only` narrows a
  source and `llmchat.Combine` merges sources first-wins.
- **omni `omnichat`** — one `omnichat.Service` per chat tab, bound
  to one `llmchat.Session`. It creates and opens conversations
  (`ConversationID`, `SubscribeConversationOpened`, `Open`, `Reset`),
  sets the `X-Omni-Conversation` header, stops the saved turn when
  the context is cancelled, and uploads image attachments through
  the transport. `omnichat.Store` reads and writes conversations
  (list, open tabs, rename, archive, load). `omnichat.NewToolSource`
  is omni's /mcp tools; `omnichat.Models` reads the model list.
- **garnish `app/chatbackend`** — the adapter: `chatbackend.Config`
  makes garnish's `gql.Client` (and the upload to the files folder
  `chat`) an `omnichat.Transport`. It also keeps the chat-plugin
  status lookup (`FetchPluginStatus`) and the one remaining use of
  the `chat.models` handler, reading only its `tiers` list
  (`ModelsTiers`).
- **garnish `cards.TicketChatPanel`** — the gate around one
  `omnichat.Service` per panel. It keeps the sign-in and
  chat-plugin gates (not signed in, plugin not installed, not
  ready, not connected) and builds the service from the profile in
  force: system text, step limit, tools, and the hosted `Chat` as
  approver. `cards.ChatTabsPanel` uses `omnichat.Store` for open
  tabs, the history menu, rename and archive, through a small
  `sessionStore` interface declared in `cards`.
- **garnish `app/chatprofiles`** — the four profiles (assistant,
  planning, design-intake, wiki). A profile's `Tools` returns an
  `llmchat.ToolSource`: omni's tools narrowed by `llmchat.Only`,
  combined first-wins with the action tools when the profile offers
  actions.

## One turn

The panel fetches the model list and the plugin's tiers before a
turn (and on first composer activity, new chat, opening a session
and switching backend), passing the list to `Chat.SetModels`.
Without a profile tier in force the picker shows and the person's
choice (model and effort) is sent; the Backend dropdown stays a
`SetDropdowns` picker. The service then runs the turn: the model
answers from the tools, tool calls run through /mcp or the action
registry, and approvals go through the Chat's approval card. Pressing
Stop cancels the context; the service stops the saved turn itself.
Closing a tab does not stop a turn.

## Profiles and the strong tier

A profile's `Tier` of `strong` means: the service's default model is
`strong` and no picker is shown. Such a profile is in force only
while the plugin reports the strong tier (read through
`app/chatbackend`); otherwise the panel behaves as the assistant.
A tier profile always runs built in. The placeholder texts follow
the profile in force.

## Attachments and the tickets strip

The attach menu and file picker stay. An image goes to the service
as a `ChatAttachment` (the service uploads it); a text file's
content goes into the message text. The tickets strip reads
`Meta["filed"]` from transcript rows (`chattickets.MetaFiled` and
`omnichat.MetaFiled` are the same key), filled for a live turn and
for an opened conversation alike.

## ChatTabsPanel: chat sessions as tabs

`cards.ChatTabsPanel` is a thin host with no chat logic of its own: every
tab is a whole `TicketChatPanel` in built-in mode (`SetHostedInTabs(true)`),
so the model picker, the tickets strip, the turn, tool approval and
attachments are the tab panel's, unchanged. The host only keys tabs to
conversation ids, persists which are open where, and rebuilds the
history menu. Like `TicketChatPanel`, background results reach widgets only
through a `pendingUI` channel drained by `Update` on the UI goroutine, and
at least one tab is always open.

The host carries the chat profile (`SetProfile` / `Profile()`), the scope
key the open tabs are stored under (`SetScope` / `Scope()`), the action
registry and the file picker — each applied to the open tabs and to every
tab opened later — and forwards every tab's ticket-open signal through
`SubscribeTicketOpenRequested`. `Start()` restores the scope's open tabs,
then fills the history menu; calling it again does nothing. Changing the
scope while started closes every tab without marking its session closed
and restores the new scope's tabs.

A created session keys its tab: when the person has not renamed the tab it
takes the session's title, otherwise theirs wins and is stored with
`Rename`. The session is marked open with the scope and one more
than the highest order the panel has used. Closing a tab closes its panel
and, when it has a key, marks its session closed; when no tab is left a
fresh `New chat` tab opens. The history menu lists the recent sessions
(title, or `Untitled`), then `Archive this chat…` (with the archive icon
when the active theme has one, and no icon otherwise) when the active tab
has a key; picking a session opens it (loading the stored transcript and
marking it open) or selects its tab when already open. A double-click on
a tab opens the `Rename chat` dialog (the tab's title selected, `Cancel` /
`Rename` primary, Enter submits); `Rename` sets the tab's title and
stores it when the tab has a key. `Archive this chat…` asks first
(`Archive this chat?` / `It leaves your list. Its messages are kept.` /
`Cancel` / `Archive`), then archives the conversation and closes the tab
without marking it closed, refreshing the history menu as before. A
failed store call shows on the tab it concerns; a failed Start or history
fetch shows on the active tab.

The session store is `omnichat.Store` over `chatbackend.Config`: `List`
(the recent sessions, newest first) and `ListOpen` (one scope, in tab
order) read the person's conversations; `SetOpen` and `Rename` update a
conversation's open state and title; `Archive` moves it to `archived`,
refused while a turn is streaming. The first `List` for a person in one
run calls `chat.conversations.import` once and waits for it, so old chats
are in the list. The panel keeps a small `sessionStore` interface over
those calls so tests can substitute a fake.

The panel is registered in glimmer's catalog from garnish
(`cards/chat_tabs_panel_register.go`) exactly like `TicketChatPanel` —
empty Category, the `Profile` feature, the `Assistant`, `Planning`,
`DesignIntake` and `Wiki` variants — and `app/projectwidgets.registerChatTabsPanel`
checks it resolves to that cards entry, so the variant line survives a
designer save.

### A chat in another application

The package `chatpanel` reaches no designer package. `Tabbed` takes a factory for its
tabs, and `Panel` is the tab for a program that is not garnish: one conversation through
an `omnichat.Service` over glimmer's `llmchat`, with no choice of a model, no tickets strip and no pictures.
`Wiki` is `Tabbed` around `Panel` with the `Wiki` profile, under the scope `wiki`, so the
same conversations are open in garnish's Wiki page and in another wiki client. A card
that asks for leave says what a wiki tool does in words, where garnish's shows the call.

`Offered` asks `omnichat.Models` as the person. No plugin, one that is not ready and a person
without the role are all a no, and the application then shows no button and no error.

### The assistant's controls

Typing `/` lists the registry's available actions in both backends: in
built-in mode the popup lists the actions, in harness mode the actions
first, then mci's commands (glimmer's chat merges the two). A `/id`
line naming an available action runs locally through the registry —
never through the service — so chat doubles as one more action surface.

When no tier profile is in force, a "Backend" composer dropdown switches
to the dev harness (mci), the path developers use to reach the Claude
Code and opencode harnesses. It is offered only while mci is attached;
with mci absent there is no dropdown and the panel stays built in.
Switching backends clears the panel and starts a new session. The
harness keeps the mci session flow (open/send over `mci.chat.*`, the
session thread, the "File as ticket", "Compact" and "Commands…" menu
with the mci completion supplier, listed after the registry's own `/`
actions); the built-in menu offers "New chat" plus the person's ten most
recent sessions, newest first by title — picking one loads its stored
transcript with `omnichat.Service.Open` and continues that session.
glimmer's chat has no menu-open hook, so the list is fetched when the
menu is installed (switching to built in, "New chat", opening a session)
and refetched after every built-in turn.

When no tier profile is in force, a Model picker is filled from
`/v1/models`, defaulting to the plugin's default, and its value reaches
the turn through the request context; with one model there is no
dropdown. Thread mode (a bound ticket) is unchanged and ignores the
profile: it renders the ticket thread, posts plain comments, detaches
the service, shows no dropdown and keeps its "Ask about this ticket."
placeholder. With no token off loopback the panel keeps the "Sign in to
chat" line; when the models fetch fails, the panel reads the `chat` row
off `plugins` (`chatbackend.FetchPluginStatus`) and prints one line
naming the row's `status` and `statusMessage`, and sends nothing: not
installed for this group when there is no row; "can't answer yet"
followed by the `PluginStatusLine` rendering (the Plugins page's, e.g.
`needs-schema — CHAT_API_KEY is not set; …`) when the status is not
ready; not connected to the server when the row is ready but
disconnected; and the models error text when the row is ready and
connected, or when the row cannot be read.

## The tickets strip

The ids come from the transcript, not a link query: every row's
`Meta["filed"]` (`chattickets.MetaFiled`, comma-joined ids). Two writers,
one key:

- **mci (harness backend)** stamps the `filed` column of a comment's
  `commentDetails` row; `ticketchat` maps it onto the row's Meta.
- **the built-in service** (`omnichat`) stamps `Meta["filed"]` on a
  mutate tool row whose result created rows (ids read from the result's
  `data` object: every field whose name starts with `create`), in
  `History.Rows` for a loaded conversation and in live tool results alike.

The strip re-reads the ids after each built-in chunk that carries the
key, at turn end, after a stored session loads and on the bound
source's changes (a settle window re-reads each frame while a re-page
lands); a changed list loads its tickets with `chattickets.Load` (ids
that are not tickets drop out, roots first, children nested under
their parent). While the strip shows a ticket, `Update` reloads it
periodically by comparing a timestamp — no goroutine, no ticker — so a
ticket a worker moves updates; a load that changes nothing repaints
nothing. A cleared or switched transcript empties the strip.

## Where main's chat behavior lives

Main's changes to the deleted chat package after the merge base, and where each now lives:

- `ticketchat` → `chattickets` and `MetaFiled`/`FiledIDs` (filed.go, load.go,
  loop.go): (c) pure rename. The key is `omnichat.MetaFiled` /
  `chattickets.MetaFiled`; `omnichat.filedIDs` (omni's `omnichat`) extracts the
  ids from a mutate result and stamps them on live tool results and on
  `History.Rows`. Garnish's tickets strip reads it via `chattickets.FiledIDs`.
  Test: `cards` `TestTicketChatPanel_StoredSessionShowsFiledTicket`,
  `TestTicketChatPanel_TicketsSettleWindow`.
- `streamQuery` moving out of `gqlsource` into the watch (store_shared_watch.go,
  stream_test.go): (c) pure move. The `chat.<session>` subscription is now
  carried by omni's `omnichat` service over the `/v1` stream; the local
  `streamQuery` helper is gone with the deleted package.
- Loading and saving a session (load.go): (b) already carried by
  `omnichat.Store` (`List`, `ListOpen`, `SetOpen`, `Rename`, `Archive`) and
  `omnichat.Service.Open` / `History.Rows` (omni `omnichat`).
- Sources under an answer (`SourcesSection`/`withSources`): (d) only omni's
  `omnichat` or glimmer's `llmchat` could carry it — merge a search tool
  result's `## Sources` lists (first-seen order, repeats dropped, numbered
  from 1) onto the final answer row and on load, without changing the stored
  comment. Not present in `omnichat`/`llmchat` as of this merge.
- Step limit and tool results kept across a step limit or cancel: (b)
  already carried by `llmchat.Session` (`SetMaxSteps`, `DefaultMaxSteps`,
  step-limit row) and `omnichat.Service` (stops the saved turn on cancel,
  keeps tool results in the session history). Garnish sets the limit from the
  profile via `omnichat.Service.SetMaxSteps` (`cards` built-in and
  `chatpanel.Panel`).
- Read-only/trusted-owner approval rule: (b) already carried by
  `omnichat.NewToolSource` (`NeedsApproval` false only for read-only tools
  owned by `omni`, `mci` or `search`); `llmchat.Session` asks the approver
  (`llmchat.Approver`) before such calls. Garnish supplies the approver:
  `chatpanel.Approver` / `cards` built-in approver.
- Sorted per-message tool list for the prompt cache: (d) only glimmer's
  `llmchat` could carry it — read the tool list once per message, sort by
  name, and send the same slice on every round. `llmchat.Session` reads the
  list once per `Respond` today; sorting is not yet done there.
- Shared turn-row watch and its batching, and the `chat.<session>` stream
  envelope, ordering and two-second refetch: (d) only omni's `omnichat`
  could carry it — the turn-row subscription plus the `chat.<session>`
  envelope subscription, reconciled against a row refetch on the terminal
  envelope with a two-second refetch while streaming. `omnichat` now streams
  over `/v1` SSE and loads history from the store; the row-watch batching
  and two-second refetch are not present there.
- `chat.turn.start`/`chat.turn.stop` wire handlers: (b) already carried by
  `omnichat.Service` (`Respond`, `Stop`) over `/v1` and `llmchat.Client`.
