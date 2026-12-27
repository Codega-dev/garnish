# garnish / pages / chat loop

The loop that answers in the Chat tab: it ties omni's chat plugin (the
transcript and the model turn) to omni's `/mcp` tools, running as the
signed-in person, in the client. The model call and the transcript live
in omni; the loop lives here because the client already holds the
person's credential, and it is the only place that can run the
application's own actions. It is `app/chatloop`, a package with no
user-interface code in it — tested entirely against fakes — that
implements glimmer's `ChatService`.

<!-- Repo-side source for the server page garnish/pages/chat-loop.md.
     Edit HERE and push with kbupload. -->

## The parts

Four small seams, each faked in tests:

- `Store` — a conversation ticket's transcript: its `TicketComments`
  rows, the `TicketCommentTurns` row beside each model or tool comment,
  and its `TicketAttachments`. `CreateSession` calls
  `chat.conversation.create` with the title and returns its `ticket_id`.
  `Get`, `List` and `Watch` read comments, turn rows and attachments: a
  message is a comment, its facts are the turn row with that
  `commentId`, and a comment without a turn row is a person's message (a
  done `user` row); the thread is ordered by `turn`, a comment without
  one placed by `createdAt`; while the turn row is `streaming` its
  `draftBody` is the content, afterwards the comment's `body`; and files
  are `TicketAttachments` rows whose name is the `Files` row's. `Row.ID`
  is the comment id, `Row.SessionID` the ticket id and `Row.Seq` the
  turn. `Watch` subscribes to the turn rows' events and to the channel
  `chat.<ticket_id>`, refetching each changed comment, and keeps the
  same ordering, duplicate, reconnect and slow-receiver rules as before.
- `Model` — the three handlers: `chat.models`, `chat.turn.start`
  (returns at once with the `message_id` — the reply comment's id —
  while the worker fills the turn row in place), `chat.turn.stop`.
  `StartTurn` takes one `TurnRequest`: `SessionID` (the ticket id),
  `Model` ("" is the server default), `Tier` ("" is the default seat,
  `strong` asks for the strong seat), `System`, `Tools`, `Content`,
  `Attachments` and `ToolResults` (`CallID`, `Name`, `Text`, `Outcome`).
  On the wire `chat.turn.start` sends `ticket_id`, `content`,
  `attachments` (`file_id`, `name`, `mime`) and `tool_results`
  (`tool_call_id`, `tool_name`, `output`, `outcome`), and never
  `session_id`; `chat.turn.stop` sends `ticket_id` and `message_id`. A
  tier and a model are exclusive: with a tier set the wire carries
  `tier` and no `model`, and the plugin's configuration says which model
  the seat runs — the client never names it. Without a tier no `tier`
  key is sent. `chat.models` reports the configured seats as
  `ModelList.Tiers` (an older plugin sends none, read as an empty list);
  `HasTier("strong")` asks whether the strong seat is configured.
- `ToolSource` — omni's `/mcp` with the person's credential:
  `initialize` once, `tools/list` cached for the session (refreshed on
  demand), `tools/call`. `ReadOnly` follows `annotations.readOnlyHint`
  as the server reported it; an absent hint means the tool writes.
  `Owner` follows `_meta` `omni/owner`, empty when the server reports
  none. An `isError` result returns as text with `isError` true, so the
  model can read and correct it.
  `Combine` presents several sources as one and refuses duplicate
  names; `CombineFirstWins` lets the first source keep a clashed name
  (logged once) and serves the built-in backend's omni-plus-action pair.
  `Only(src, patterns...)` narrows a source: a pattern is an exact tool
  name or a prefix ending in `*` (no regular expressions, no negation);
  `Tools` lists only the matching tools, and a call to a hidden name is
  an error tool result ("unknown tool …: it is not in this session's
  tool list") that never reaches the wrapped source. No patterns means
  no tools.
- `Approver` — the person: `Approve(name, summary, detail)`; the loop
  asks for every call it may not run unasked (see "Approvals"), and a
  refusal becomes a tool result saying the person declined.

`Loop` holds the seams, a system prompt, a step limit (default 12), a
tier, the ticket id and any tool results produced but not yet sent.
With `Tier` set, every turn of a message sends the tier and no model,
even when the request context names one; with it empty the model comes
from the request context, as it always has.

## Action tools

Local actions reach the model as tools through `ActionSource`, built
from the application's action registry, the chat widget as the starting
scope, and a dispatch that runs the action on the UI goroutine. The tool
name is the action id with dots as underscores; the description is the
label, then the doc line; the input schema is a flat JSON object from
the parameters (string, boolean, integer, number, enum-as-string with
the option labels as allowed values, required listed). A call maps the
JSON arguments onto `action.Args` by name, runs on the UI goroutine,
and returns the result message ("done" when empty); a bad argument or an
action error is an error tool result. Every action tool reports
`ReadOnly: false`, so each call asks the person first.

The built-in backend combines the omni source with the action source
first-wins: on a name clash the omni tool keeps the name and the action
is left out, logged once.

The rule for what becomes an action tool: local effects inside the
application (opening a page, saving a file) are actions; data
operations stay out. Creating a ticket remains a call to omni's `mutate`
tool — never an action.

## The chat panel and its profile

`cards.TicketChatPanel` is the chat on two pages: the designer's
side-panel Chat tab (`Chat1`), which is a **planning** chat, and the
Designs page's New design sheet (`designs-chat`), which is a
**design-intake** chat. Every other panel is the ordinary assistant.
Unbound, the panel runs this loop as its default session backend: it
builds a `Loop` from its endpoint and credential — the transcript store
and model turn over the shared plugin transport, tools from omni's
`/mcp` as the signed-in person together with the application's action
tools — and sets it as the chat's service, so sends, stop and clear
travel the widget's service path. The approver is the hosted chat's
approval card: a call that does not qualify to run unasked — a write,
or a read-only tool not owned by omni, mci or search — asks first, one
call at a time, carrying the tool name, a one-line summary and the full
arguments as detail. The panel receives the application's action
registry (`SetActionRegistry`, wired from `HostEnv.Commands` in
`Designer.RegisterCommands`): a panel with no registry offers no action
tools.

### Setting the profile in a glimmer file

The panel's profile is chosen at development time by the page it sits
on, in that page's glimmer file, and nowhere else — no setting,
environment variable or menu changes it at run time. The panel is
registered in glimmer's catalog from garnish
(`cards/ticket_chat_panel_register.go`, following FontCard's
`font_card_variants.go`) with one enum Feature, `Profile`, whose options
are `chatprofiles.All()` (value the profile name, label the profile
label, default `assistant`), and one variant per profile — `Assistant`,
`Planning`, `DesignIntake`, `Wiki` — each a single override of `Profile`. A page
applies one directly after constructing the panel, which is how the
designer writes it back:

```go
Chat1 := cards.NewTicketChatPanel("Chat1")
catalog.ApplyVariant(Chat1, "TicketChatPanel", "Planning")
```

`designer.glimmer.go` applies `Planning` to `Chat1`;
`designs.glimmer.go` applies `DesignIntake` to `designs-chat`. In code
the same is `SetProfile(name)` / `Profile()`: `""` and an unknown name
are the assistant. Setting a profile only records the name and rewires
the session backend — it never phones the chat plugin, so building a
page starts no network call. The panel stays on sourcetrip's catalog
path, not its opaque project-widget path, so the variant line survives a
designer save (`registerTicketChatPanel` in `app/projectwidgets`).

### When a profile is in force

The assistant has no tier and is always in force. A profile with a tier
(`planning`, `design-intake`) is in force only while the chat plugin's
last `chat.models` reply lists that tier (`ModelList.HasTier`). Before
any reply has arrived, and whenever the reply does not list the tier,
the panel behaves exactly as the assistant: a deployment whose plugin
has no strong tier (production) sees today's chat on both pages. One
method (`effectiveProfile`) holds the decision; the loop, the dropdowns,
the backend and the placeholder all read it. The replies that update it
are the ones the panel already fetches — before each built-in turn, on
first composer activity, and on New chat, opening a session or
switching backend — never a fetch of its own.

The loop follows the profile in force: its `Tier`, `System` (`""` is the
package prompt), `MaxSteps` (0 is twelve) and `Tools:
profile.Tools(omni, actions)`, where `actions` is the registry's action
source, or nil without a registry. The assistant builds the loop the
panel has always run: no tier, the model from the Model dropdown, the
package prompt and step limit, omni's tools combined first-wins with the
actions. `planning` offers the application's actions; `design-intake` and
`wiki` offer none, even with a registry. The built-in service builds one loop
per endpoint, credential and profile in force; when the decision
changes between two messages — the first reply listing the tier, or the
tier disappearing — the next message gets a new loop that carries the
ticket id over, so the conversation continues in the same conversation
ticket.

While a tier profile is in force the composer shows no Model dropdown
and no Backend dropdown, and the backend is built in whatever was
picked before: switching to the harness does nothing, since the harness
has no seats. If the decision moves the backend (the tier appearing
while the harness was picked), the panel clears and starts a new
session, as a switch from the dropdown does. The unbound placeholder
says what the chat is for: "Describe an Epic…" for `planning`, "Describe
a new design…" for `design-intake`, "Ask the wiki…" for `wiki`,
otherwise "Ask about the project…".

## ChatTabsPanel: chat sessions as tabs

`cards.ChatTabsPanel` is `chatpanel.Tabbed`, which keeps conversations as tabs, around
garnish's own panel. It is a thin host with no chat logic of its own: every
tab is a whole `TicketChatPanel` in built-in mode (`SetHostedInTabs(true)`),
so the model picker, the tickets strip, the loop, tool approval and
attachments are the tab panel's, unchanged. The host only keys tabs to
conversation tickets, persists which are open where, and rebuilds the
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
`RenameSession`. The session is marked open with the scope and one more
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

The session store lists the person's conversation tickets in their
personal group — both `ListSessions` (the ten most recently updated,
newest first) and `ListOpenSessions` (one scope, in tab order) name the
group id `ensurePersonalGroup` returned in their filter and leave out
archived conversations. `SetSessionOpen` and `RenameSession` update the
`Conversations` row. `ArchiveSession` moves the ticket to `archived`; a
conversation that is `running` is refused with an error saying to stop
the reply first. The first listing for a signed-in person in one run of
garnish calls `chat.conversations.import` once and waits for it, before
the first list query, so old chats are in the list; a failure, or a
non-empty `failed`, is logged and the list is still shown. The personal
group is also looked up once per signed-in person. `NewStore` is called
many times for one person, so neither the group nor the import is per
store.

The panel is registered in glimmer's catalog from garnish
(`cards/chat_tabs_panel_register.go`) exactly like `TicketChatPanel` —
empty Category, the `Profile` feature, the `Assistant`, `Planning`,
`DesignIntake` and `Wiki` variants — and `app/projectwidgets.registerChatTabsPanel`
checks it resolves to that cards entry, so the variant line survives a
designer save.

### A chat in another application

The package `chatpanel` reaches no designer package. `Tabbed` takes a factory for its
tabs, and `Panel` is the tab for a program that is not garnish: one conversation through
the same loop and store, with no choice of a model, no tickets strip and no pictures.
`Wiki` is `Tabbed` around `Panel` with the `Wiki` profile, under the scope `wiki`, so the
same conversations are open in garnish's Wiki page and in another wiki client. A card
that asks for leave says what a wiki tool does in words, where garnish's shows the call.

`Offered` asks `chat.models` as the person. No plugin, one that is not ready and a person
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
transcript with `Loop.Load` and continues that session. glimmer's chat
has no menu-open hook, so the list is fetched when the menu is installed
(switching to built in, "New chat", opening a session) and refetched
after every built-in turn.

When no tier profile is in force, a "Model" dropdown is filled from
`chat.models`, defaulting to the plugin's default, and its value reaches
the loop through the request context; with one model there is no
dropdown. Thread mode (a bound ticket) is unchanged and ignores the
profile: it renders the ticket thread, posts plain comments, detaches
the service, shows no dropdown and keeps its "Ask about this ticket."
placeholder. With no token off loopback the panel keeps the "Sign in to
chat" line; when `chat.models` fails, the panel reads the `chat` row off
`plugins` (`chatloop.FetchPluginStatus`) and prints one line naming the
row's `status` and `statusMessage`, and sends nothing: not installed for
this group when there is no row; "can't answer yet" followed by the
`PluginStatusLine` rendering (the Plugins page's, e.g. `needs-schema —
CHAT_API_KEY is not set; …`) when the status is not ready; not connected to
the server when the row is ready but disconnected; and the `chat.models`
error text when the row is ready and connected, or when the row cannot be
read.

## One turn, step by step

1. Create the conversation ticket on first use, titled from the first
   message. The plugin writes the comments and turn rows; the client
   writes neither user nor tool rows itself.
2. Start a turn with the loop's tier when it has one (and then no
   model), else the model from the request context when it names one;
   the system prompt; the tool list; the person's text and attachments
   on the first turn of the message; and any tool results the loop is
   still holding. The tool list is read once per message, sorted by
   name, and the same slice goes out on every turn of the message: a
   provider's prompt cache matches a request prefix byte for byte, and
   the tool list is part of that prefix, so a source that lists in a
   different order each call would miss the cache every turn.
3. While the assistant turn row streams, sink a chunk whose `Rows` are
   this turn's rows so far: thinking, assistant text, and one tool row
   per call with status `running`, `done` or `error`. The row ids are
   the transcript row ids (the reply comment id, its thinking suffix,
   the model's call ids), so every chunk updates the same widget rows.
4. The watch opens one subscription to the `TicketCommentTurns` row
   events and one to `chat.<ticket_id>`, refetching the changed comment
   on each event; a two-second timer refetches while a row streams, so
   a missed event cannot stall a turn.
5. When the row lands `done` with tool calls, run each call in order:
   ask the approver unless the tool is read-only and owned by omni, mci
   or search, call the tool, keep its result and sink; the results of
   all the calls travel together in the next `StartTurn`'s
   `tool_results`, in call order, with no text.
6. End when a `done` row has no tool calls. An unknown tool name or
   arguments that are not valid JSON become an error tool result, not
   a failure of the turn — and neither is a tool error or a decline:
   the model reads the result and corrects itself.
7. Return an error when a row ends `error` (its text) or the step limit
   is reached; when the context is cancelled, call `StopTurn` and
   return the context error.

The plugin writes the person's comment and attachments, each tool
result's comment and turn row, the reply comment and every turn row; a
person has read and subscribe on turn rows, never write. Results
produced but not sent because the loop ended first (step limit, cancel
or error) stay on the `Loop` and travel with the next `StartTurn` — the
next message's first one — and are forgotten once a `StartTurn`
succeeds, so nothing the model ran is lost.

`runTool` records how each call ended in its `ToolResult.Outcome` from
the branch it took — never from the result text — as a
`chatloop.Outcome`; `GQLModel` sends it as `outcome` on the ticket
path's `tool_results` and the plugin writes it to the turn row:

| what happened | outcome |
|---|---|
| the tool source ran the call and reported no error | `ok` |
| the tool source reported an error (error flag or returned error) | `error` |
| the tool name is not in the session's tool list | `error` |
| the arguments are not valid JSON | `error` |
| the person declined the call | `declined` |

`Load` returns the stored transcript as chat messages, so a panel can
show an earlier session.

## Sources under an answer

A search tool's result may end with the search plugin's GLFM sources
list: a `## Sources` line, a blank line, then an ordered list. The
answer itself carries no list, so the chat loop shows one under the
final answer without changing the stored comment: `SourcesSection`
merges the lists from every tool result of the call (entries kept
verbatim in first-seen order, repeats dropped, numbered from 1) and
`withSources` appends that section to the answer unless it is empty or
the answer already has a `## Sources` line. `Respond` sinks the
augmented answer row; stopped and error turns get nothing. `Load`
applies the same rule over the stored transcript — tool rows since the
last `user` row feed the next assistant row with no tool calls — so a
reloaded session shows the same list.

## Approvals

A tool runs without asking only when the server marks it read-only and
omni attributes it (`_meta` `omni/owner`) to a trusted owner: `omni`,
`mci` or `search` — a constant in `app/chatloop`, not a setting. Every
other call asks the person first, one call at a time, in turn order:
summary plus full arguments in, allow or deny out. Read-only tools owned
by another plugin or with no reported owner ask (an older omni reports
no owners, so every tool asks), and a tool that is not read-only always
asks — never trusting the name. A denial is not a failure: the loop
keeps it as the call's result and the turn continues, so the model can
try another way or say so.

## The limits

Twelve turns per message (a profile in force may set its own: forty for
`planning`, twenty for `design-intake`): each `StartTurn` consumes one
step, and a turn that still wants tools past the bound ends with a
step-limit error instead of starting another. Cancellation stops the in-flight
turn and leaves the row `stopped` with the text so far; the finished
turn's tool results are never discarded, even on the turn that hits
the limit — they stay on the loop and go with the next `StartTurn`, so
the transcript never loses what ran. The system
prompt stays short and concrete: answer from the tools; use a
`search_` tool for questions about this deployment's content; before
writing to a table read `schema_guide` with page `table:<Name>`; for
tickets read page `ticket-recipes`; say plainly when a tool failed.

## Profiles

A chat is configured at development time by the page it sits on, not
by the person: the page's glimmer file applies one of the panel's
profile variants (see "The chat panel and its profile" above for how,
and for when a profile with a tier is in force). `app/chatprofiles`
declares the choices as a fixed table
in Go — nothing loads a profile from a file, a setting or the server,
and none can be registered at run time. `Get(name)` returns a copy of
one profile (the empty name is `assistant`; an unknown name reports
false) and `All()` returns copies of all four in declaration order.
A `Profile` carries `Name` (the id written in glimmer files), `Label`
(shown in the designer's inspector), `Tier`, `System` ("" is the
loop's own prompt), `ToolPatterns` (patterns for `Only`; nil is every
omni tool — the field is not called `Tools` because Go allows no field
and method of one name), `Actions` (whether the application's actions
are offered) and `MaxSteps` (0 is the default twelve). A profile names
a tier, never a model id.

`Profile.Tools(omni, actions)` builds the loop's tool source: omni's
tools narrowed by the patterns, combined first-wins with the action
source when `Actions` is set and an action source is given. The action
tools are never narrowed — the patterns name omni tools only.

- **`assistant`** ("Assistant") — ordinary chat, today's behaviour
  unchanged: the default seat with the model from the composer, the
  loop's own system prompt, every omni tool plus the application's
  actions, twelve steps. It ends when the model answers without a tool
  call.
- **`planning`** ("Planning") — the designer's Chat tab. A conversation
  on the strong seat that reads the code, discusses a change with the
  person and never edits code. Its tools are read-only ones — omni's
  search, the schema reader and guide, `query`, the mci code, context,
  directory, glob, git log and diff, glimmer and widget readers, ticket,
  task and requirements readers — plus the filing tools: program, plan
  and bug filing and ticket comments. Nothing that writes rows
  (`mutate`, `schema_apply`), applies a fix or runs tests is offered.
  The application's actions are offered. Forty steps. It ends when the
  program of plans is filed, after the person agreed to the list; with
  no filing tools present it says the development server is not
  attached.
- **`design-intake`** ("Design intake") — the Designs page's new-design
  chat. A conversation on the strong seat that helps the person describe
  a page, widget or card. Its tools are omni's search, the schema guide,
  `query` and `mutate`, the mci context, glimmer, variant and widget
  readers, the ticket readers and Designs-ticket filing; no application
  actions. Twenty steps. It ends when one Designs ticket whose
  description is the agreed brief is filed.
- **`wiki`** ("Wiki") — the wiki page's chat. A conversation on the
  default seat (no tier, so it is always in force, and the Model and
  Backend dropdowns stay as the assistant's) that answers questions
  about the organisation's wiki. Its only tools are the three the wiki
  plugin offers on omni's `/mcp`: `wiki_search`, `wiki_find_pages` and
  `wiki_get_page`; no application actions are offered, even with a
  registry. Twelve steps. Its prompt says to answer only from pages the
  tools returned in this conversation, to say plainly when the wiki
  does not cover the question, to link only with a page link a tool
  gave, and to write no sources list — the app adds the search's
  sources under the answer.

## Tickets the chat created

`TicketChatPanel` docks a `cards.ChatTickets` strip in its chat's drawer
(glimmer `Chat.SetComposerAccessory`, the slot above the composer box):
an Accordion titled "Tickets · N · M done", collapsed to that one line,
over a list of the tickets this conversation created — a state glyph,
the title as a link, a kind chip and the state per row, plan steps
nested under their plan. It is hidden while the conversation has filed
nothing. Both glimmer files declare it (`chat_tickets.glimmer.go` the
strip, `ticket_chat_panel.glimmer.go` its docking).

The ids come from the transcript, not a link query: every row's
`Meta["filed"]` (`chattickets.MetaFiled`, comma-joined ids). Two writers,
one key:

- **mci (harness backend)** stamps the `filed` column of a comment's
  `commentDetails` row; `ticketchat` maps it onto the row's Meta.
- **The built-in loop** sets it on a `mutate` tool row whose result is
  the JSON of a successful mutation: for each field of `data` named
  `create…`, the `id` of the object it holds, or of each object in a
  list it holds, in order, duplicates collapsed.
  `{"data":{"createTasks":{"id":"t1"}}}` files `t1`. A declined or
  failed call, a `[truncated …]` result, an `update…` field, an object
  with no `id`, or any tool but `mutate` files nothing. The key rides on
  every chunk that carries the row (a chunk row replaces the row's Meta
  whole) and on the rows `Load` returns for a stored session.

So a ticket shows only if the mutation selected `id`; the
`ticket-recipes` page the system prompt points at selects it in every
create recipe, but a model that leaves it out files a ticket the drawer
never lists.

The panel re-reads the ids after each built-in chunk that carries the
key, at turn end, after a stored session loads, and on the bound
source's changes; a changed list loads its tickets and their children
with `app/chattickets.Load` (ids that are not tickets drop out, roots
keep filing order), off the UI goroutine and one load at a time. While a
ticket shows, `Update` reloads every 20 seconds by comparing a timestamp
(no goroutine, no ticker), so a ticket a worker moves updates; a load
that changes nothing repaints nothing, and a load that lands after New
chat or a session switch is dropped. New chat, opening a session and
switching backend empty the strip.

A title link raises the Tickets page with that ticket open: `MainPage`
subscribes to `SubscribeTicketOpenRequested` on every `TicketChatPanel`
in its tree at boot (the designer's `Chat1` and the Designs page's
`designs-chat`); a panel mounted later is not wired.
