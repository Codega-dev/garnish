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
`Meta["filed"]` from transcript rows (`ticketchat.MetaFiled` and
`omnichat.MetaFiled` are the same key), filled for a live turn and
for an opened conversation alike.
