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
  `conversationStore` interface declared in `chatpanel` (`tabbed.go`).
- **garnish `app/chatprofiles`** — the four profiles (assistant,
  planning, design-intake, wiki). A profile's `Tools` returns an
  `llmchat.ToolSource`: omni's tools narrowed by `llmchat.Only`,
  combined first-wins with the action tools when the profile offers
  actions.

## The chat panel and its profile

`cards.TicketChatPanel` is the chat on two pages: the designer's
side-panel Chat tab (`Chat1`), which is a **planning** chat, and the
Designs page's New design sheet (`designs-chat`), which is a
**design-intake** chat. Every other panel is the ordinary assistant.
Unbound, the panel runs `omnichat.Service` as its default session
backend: the service binds one `llmchat.Session` to omni's `/v1`,
reads the transcript and model turn through `omnichat.Store`, and
runs tools from omni's `/mcp` as the signed-in person together with
the application's action tools (`llmchat.NewActionSource`), so sends,
stop and clear travel the widget's service path. The approver is the
hosted chat's approval card: a call that does not qualify to run
unasked — a write, or a read-only tool not owned by omni, mci or
search — asks first, one call at a time, carrying the tool name, a
one-line summary and the full arguments as detail. The panel
receives the application's action registry (`SetActionRegistry`,
wired from `HostEnv.Commands` in `Designer.RegisterCommands`): a
panel with no registry offers no action tools.

### Setting the profile in a glimmer file

The panel's profile is chosen at development time by the page it sits
on, in that page's glimmer file, and nowhere else — no setting,
environment variable or menu changes it at run time. The panel is
registered in glimmer's catalog from garnish
(`cards/ticket_chat_panel_register.go`, following FontCard's
`font_card_variants.go`) with one enum Feature, `Profile`, whose
options are `chatprofiles.All()` (value the profile name, label the
profile label, default `assistant`), and one variant per profile —
`Assistant`, `Planning`, `DesignIntake`, `Wiki` — each a single
override of `Profile`. A page applies one directly after
constructing the panel, which is how the designer writes it back:

```go
Chat1 := cards.NewTicketChatPanel("Chat1")
catalog.ApplyVariant(Chat1, "TicketChatPanel", "Planning")
```

`designer.glimmer.go` applies `Planning` to `Chat1`;
`designs.glimmer.go` applies `DesignIntake` to `designs-chat`. In
code the same is `SetProfile(name)` / `Profile()`: `""` and an
unknown name are the assistant. Setting a profile only records the
name and rewires the session backend — it never phones the chat
plugin, so building a page starts no network call. The panel stays
on sourcetrip's catalog path, not its opaque project-widget path,
so the variant line survives a designer save
(`registerTicketChatPanel` in `app/projectwidgets`).

### When a profile is in force

The assistant has no tier and is always in force. A profile with a
tier (`planning`, `design-intake`) is in force only while the chat
plugin's last `chat.models` reply lists that tier
(`chatbackend.HasTier`). Before any reply has arrived, and whenever
the reply does not list the tier, the panel behaves exactly as the
assistant: a deployment whose plugin has no strong tier
(production) sees today's chat on both pages. One method
(`effectiveProfile`) holds the decision; the service, the dropdowns,
the backend and the placeholder all read it. The replies that
update it are the ones the panel already fetches — before each
built-in turn, on first composer activity, and on New chat, opening
a session or switching backend — never a fetch of its own.

The service follows the profile in force: its `Tier` becomes
`omnichat.Service.SetDefaultModel("strong")` (no model named),
`System` (`""` is `chatbackend.SystemPrompt`), `MaxSteps` (0 is
`llmchat.DefaultMaxSteps`, twelve) and `Tools`:
`profile.Tools(omni, actions)`, where `actions` is the registry's
action source, or nil without a registry. The assistant builds the
service the panel has always run: no tier, the model from the Model
dropdown, the package prompt and step limit, omni's tools combined
first-wins with the actions. `planning` offers the application's
actions; `design-intake` and `wiki` offer none, even with a
registry. The built-in service builds one `omnichat.Service` per
endpoint, credential and profile in force; when the decision changes
between two messages — the first reply listing the tier, or the
tier disappearing — the next message gets a new service that
carries the conversation over through `Open`, so the conversation
continues in the same conversation ticket.

While a tier profile is in force the composer shows no Model
dropdown and no Backend dropdown, and the backend is built in
whatever was picked before: switching to the harness does nothing,
since the harness has no seats. If the decision moves the backend
(the tier appearing while the harness was picked), the panel clears
and starts a new session, as a switch from the dropdown does. The
unbound placeholder says what the chat is for: "Describe an
Epic…" for `planning`, "Describe a new design…" for
`design-intake`, "Ask the wiki…" for `wiki`, otherwise "Ask about
the project…".

## One turn, step by step

1. Create the conversation on first use, titled from the first
   message. The plugin writes the comments and turn rows;
   `omnichat.Service.Respond` creates the conversation, publishes
   it and sets the `X-Omni-Conversation` header, and the client
   writes neither user nor tool rows itself.
2. Start a turn with the service's default model when it has one
   (a tier profile, and then no model), else the model from the
   request context when it names one; the system prompt; the tool
   list; the person's text and attachments on the first turn of
   the message. The tool list is read once per message, sorted by
   name, and the same slice goes out on every round of the message
   (`chatbackend.SortedTools` around the profile's source, since
   `llmchat.Session` reads the list once per `Respond` and reuses
   it): a provider's prompt cache matches a request prefix byte
   for byte, and the tool list is part of that prefix, so a source
   that lists in a different order each call would miss the cache
   every round.
3. While the turn streams, `llmchat.Session` sinks a chunk whose
   `Rows` are this turn's rows so far: thinking, assistant text,
   and one tool row per call with status `running`, `done` or
   `error`. The row ids are the session's own (`llmchat-…`), so
   every chunk updates the same widget rows.
4. The watch is the `/v1` SSE stream itself: `llmchat.Session`
   reads the stream to completion, sinking accumulated rows as
   deltas arrive; there is no separate turn-row subscription or
   two-second refetch, because the stream carries the turn. A
   missed delta cannot stall a turn — the stream ends only with
   the turn.
5. When a round ends with tool calls, `llmchat.Session.runTool`
   runs each call in order: it asks the approver unless the tool
   is read-only and owned by omni, mci or search (see
   "Approvals"), calls the tool, and keeps its result in the
   session history. The results of all the calls travel with the
   next round's request, in call order, as `tool` messages.
6. End when a round has no tool calls. An unknown tool name or
   arguments that are not valid JSON become an error tool result,
   not a failure of the turn — and neither is a tool error or a
   decline: the model reads the result and corrects itself.
7. The step limit ends the message with a "Step limit reached."
   system row; when the context is cancelled, `omnichat.Service`
   stops the saved turn (`chat.conversation.stop`) and returns
   the context error.

The plugin writes the person's comment and attachments, each tool
result's comment and turn row, the reply comment and every turn
row; a person has read and subscribe on turn rows, never write.
Results produced but not sent because the turn ended first (step
limit or cancel) stay in the `llmchat.Session` history and travel
with the next `Respond` — the next message's first round — so
nothing the model ran is lost.

`llmchat.Session.runTool` records how each call ended in its tool
row's `Meta["status"]` from the branch it took — never from the
result text — as `done`, `error` or `declined`; the store writes
the same outcome to the turn row:

| what happened | status |
|---|---|
| the tool source ran the call and reported no error | `done` |
| the tool source reported an error (error flag or returned error) | `error` |
| the tool name is not in the session's tool list | `error` |
| the arguments are not valid JSON | `error` |
| the person declined the call | `declined` |

`omnichat.Service.Open` returns the stored transcript as
`[]inputs.ChatMessage` rows, so a panel can show an earlier
session.

## Sources under an answer

A search tool's result may end with the search plugin's GLFM
sources list: a `## Sources` line, a blank line, then an ordered
list. The answer itself carries no list, so the chat shows one
under the final answer without changing the stored comment:
`chatbackend.SourcesSection` merges the lists from every tool
result of the turn (entries kept verbatim in first-seen order,
repeats dropped, numbered from 1) and `chatbackend.WithSources`
appends that section to the answer unless it is empty or the
answer already has a `## Sources` line. The built-in gate and
`chatpanel.Panel` wrap the sink in `chatbackend.TurnSink`, which
re-sinks the last chunk with the augmented answer when the turn
ends normally; stopped and error turns get nothing. Loading
applies the same rule over the stored transcript through
`chatbackend.AugmentLoaded` — tool rows since the last `user` row
feed the next assistant row with no tool calls — so a reloaded
session shows the same list.

## Approvals

A tool runs without asking only when the server marks it read-only
and omni attributes it (`_meta` `omni/owner`) to a trusted owner:
`omni`, `mci` or `search` — a constant in omni's `omnichat`
(`trustedOwners` in `omnichat.NewToolSource`), not a setting.
Every other call asks the person first, one call at a time, in
turn order: summary plus full arguments in, allow or deny out.
Read-only tools owned by another plugin or with no reported owner
ask (an older omni reports no owners, so every tool asks), and a
tool that is not read-only always asks — never trusting the name.
A denial is not a failure: `llmchat.Session` keeps it as the
call's result and the turn continues, so the model can try another
way or say so.

## The limits

Twelve turns per message (`llmchat.DefaultMaxSteps`; a profile in
force may set its own: forty for `planning`, twenty for
`design-intake`): each round consumes one step, and a turn that
still wants tools past the bound ends with the step-limit row
instead of starting another. Cancellation stops the in-flight
turn and leaves the row `stopped` with the text so far; the
finished turn's tool results are never discarded, even on the
turn that hits the limit — they stay in the session history and
go with the next `Respond`, so the transcript never loses what
ran. The system prompt stays short and concrete
(`chatbackend.SystemPrompt`): answer from the tools; use a
`search_` tool for questions about this deployment's content;
before writing to a table read `schema_guide` with page
`table:<Name>`; for tickets read page `ticket-recipes`; say
plainly when a tool failed.

## Profiles

A chat is configured at development time by the page it sits on,
not by the person: the page's glimmer file applies one of the
panel's profile variants (see "The chat panel and its profile"
above for how, and for when a profile with a tier is in force).
`app/chatprofiles` declares the choices as a fixed table in Go —
nothing loads a profile from a file, a setting or the server,
and none can be registered at run time. `Get(name)` returns a
copy of one profile (the empty name is `assistant`; an unknown
name reports false) and `All()` returns copies of all four in
declaration order. A `Profile` carries `Name` (the id written in
glimmer files), `Label` (shown in the designer's inspector),
`Tier`, `System` ("" is `chatbackend.SystemPrompt`),
`ToolPatterns` (patterns for `llmchat.Only`; nil is every omni
tool — the field is not called `Tools` because Go allows no field
and method of one name), `Actions` (whether the application's
actions are offered) and `MaxSteps` (0 is `llmchat.DefaultMaxSteps`,
twelve). A profile names a tier, never a model id.

`Profile.Tools(omni, actions)` builds the service's tool source:
omni's tools narrowed by the patterns, combined first-wins with
the action source when `Actions` is set and an action source is
given. The action tools are never narrowed — the patterns name
omni tools only.

- **`assistant`** ("Assistant") — ordinary chat, today's behaviour
  unchanged: the default seat with the model from the composer,
  the package prompt, every omni tool plus the application's
  actions, twelve steps. It ends when the model answers without a
  tool call.
- **`planning`** ("Planning") — the designer's Chat tab. A
  conversation on the strong seat that reads the code, discusses a
  change with the person and never edits code. Its tools are
  read-only ones — omni's search, the schema reader and guide,
  `query`, the mci code, context, directory, glob, git log and
  diff, glimmer and widget readers, ticket, task and requirements
  readers — plus the filing tools: program, plan and bug filing
  and ticket comments. Nothing that writes rows (`mutate`,
  `schema_apply`), applies a fix or runs tests is offered. The
  application's actions are offered. Forty steps. It ends when the
  program of plans is filed, after the person agreed to the list;
  with no filing tools present it says the development server is
  not attached.
- **`design-intake`** ("Design intake") — the Designs page's
  new-design chat. A conversation on the strong seat that helps
  the person describe a page, widget or card. Its tools are
  omni's search, the schema guide, `query` and `mutate`, the mci
  context, glimmer, variant and widget readers, the ticket
  readers and Designs-ticket filing; no application actions.
  Twenty steps. It ends when one Designs ticket whose
  description is the agreed brief is filed.
- **`wiki`** ("Wiki") — the wiki page's chat. A conversation on
  the default seat (no tier, so it is always in force, and the
  Model and Backend dropdowns stay as the assistant's) that
  answers questions about the organisation's wiki. Its only
  tools are the three the wiki plugin offers on omni's `/mcp`:
  `wiki_search`, `wiki_find_pages` and `wiki_get_page`; no
  application actions are offered, even with a registry. Twelve
  steps. Its prompt says to answer only from pages the tools
  returned in this conversation, to say plainly when the wiki
  does not cover the question, to link only with a page link a
  tool gave, and to write no sources list — the app adds the
  search's sources under the answer.

## Attachments

The attach menu and file picker stay. An image goes to the service
as a `ChatAttachment` (`omnichat.Service` uploads it through the
transport); a text file's content goes into the message text.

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
are in the list. The panel keeps a small `conversationStore` interface over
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
  `commentDetails` row; `app/ticketchat` maps it onto the row's Meta.
- **the built-in service** (`omnichat`) stamps `Meta["filed"]` on a
  mutate tool row whose result created rows (ids read from the result's
  `data` object: every field whose value is an object or a list of
  objects carrying an `id`, in document order, duplicates collapsed),
  in `History.Rows` for a loaded conversation and in live tool results
  alike. Omni's `omnichat.filedIDs` files ids from every `data` field,
  but main's rule is create-only: garnish re-derives the key from the
  result text (`app/chatbackend.FiledIDs`, applied live by
  `chatbackend.FiledTools` and to stored rows by
  `chatbackend.NormalizeFiled`), so only `create…` fields file — see
  "Where main's chat behavior lives".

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
  loop.go): (c) pure rename for the key and `FiledIDs` reader, with
  the create-only parsing rule carried as (a). The key is
  `omnichat.MetaFiled` / `chattickets.MetaFiled`; `omnichat.filedIDs`
  (omni's `omnichat`) stamps ids from every `data` field on live tool
  results and on `History.Rows`, but main's `filedIDs` filed only
  `create…` fields. Garnish restores that rule: `app/chatbackend.FiledIDs`
  re-derives the create-only list from the result text,
  `chatbackend.FiledTools` applies it to live tool results and
  `chatbackend.NormalizeFiled` to stored rows, before the strip reads
  the key via `chattickets.FiledIDs`. (The residual difference —
  omnichat stamping the all-fields key internally — is (d): only
  omni's `omnichat.filedIDs` could be changed to create-only, and
  garnish's filter carries the rule until then.) Tests:
  `app/chatbackend` `TestFiledIDsCreateOnly`, `TestFiledToolsFiltersMutateOnly`,
  `TestNormalizeFiledReDerivesMutateRows`; `cards`
  `TestTicketChatPanel_LiveMutateRowCarriesFiledKey` (live mutate
  result with list, duplicate and update fields — update files
  nothing), `TestTicketChatPanel_StoredMutateRowCarriesFiledKey`,
  `TestTicketChatPanel_StoredSessionShowsFiledTicket`,
  `TestTicketChatPanel_TicketsSettleWindow`.
- `streamQuery` moving out of `gqlsource` into the watch (store_shared_watch.go,
  stream_test.go): (c) pure move for the helper itself — the local
  `streamQuery` is gone with the deleted package, and the
  `chat.<session>` subscription is now carried by omni's `omnichat`
  service over the `/v1` stream. The stream_test.go ordering and
  dedupe assertions on the `streamBuf` (envelopes applied in order,
  duplicates dropped, terminal envelope triggers the refetch) are
  (d): only omni's `omnichat` could carry them — its `/v1` SSE
  consumer would need the same in-order, deduping buffer and the
  terminal-envelope refetch, with tests against that consumer. See
  also the turn-row watch item below.
- Loading and saving a session (load.go): (b) already carried by
  `omnichat.Store` (`List`, `ListOpen`, `SetOpen`, `Rename`, `Archive`) and
  `omnichat.Service.Open` / `History.Rows` (omni `omnichat`).
- Sources under an answer (`SourcesSection`/`withSources`): (a) carried
  in garnish, `app/chatbackend` — `SourcesSection`, `WithSources`,
  `TurnSink` (live turns, re-sinking the final chunk) and
  `AugmentLoaded` (stored sessions), wired into `cards`' built-in gate
  and `chatpanel.Panel`. Tests: `app/chatbackend`
  `TestSourcesSectionMergesFirstSeenDedup`, `TestWithSourcesSkipsExisting`,
  `TestAugmentLoaded`, `TestTurnSinkFinishAugments`; `cards`
  `TestTicketChatPanel_SearchSourcesUnderAnswer`,
  `TestTicketChatPanel_StoredSessionShowsSources`.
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
- Sorted per-message tool list for the prompt cache: (a) carried in
  garnish, `app/chatbackend.SortedTools` — the profile's source wrapped
  so each `Tools` call returns the list sorted by name; `llmchat.Session`
  reads it once per `Respond` and reuses the same slice on every round.
  Tests: `app/chatbackend` `TestSortedTools`; `cards`
  `TestTicketChatPanel_ToolListSortedInRequests`.
- Shared turn-row watch and its batching, and the `chat.<session>` stream
  envelope, ordering and two-second refetch: (d) only omni's `omnichat`
  could carry it — the turn-row subscription plus the `chat.<session>`
  envelope subscription, reconciled against a row refetch on the terminal
  envelope with a two-second refetch while streaming. `omnichat` now streams
  over `/v1` SSE and loads history from the store; the row-watch batching
  and two-second refetch are not present there.
- `chat.turn.start`/`chat.turn.stop` wire handlers: (b) already carried by
  `omnichat.Service` (`Respond`, `Stop`) over `/v1` and `llmchat.Client`.
  The wire handlers themselves are gone: `Respond` posts to
  `/v1/chat/completions` through `llmchat.Client`, and `Stop` calls
  `chat.conversation.stop` through the transport.
