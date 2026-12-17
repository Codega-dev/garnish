// Package chatloop is the chat loop that runs in the client: it ties
// omni's chat plugin (the transcript and the model turn) to omni's
// /mcp tools, acting as the signed-in person. It has no user-interface
// code in it — it implements glimmer's inputs.ChatService against four
// small seams (Store, Model, ToolSource, Approver), all faked in tests,
// so the Chat tab (next plan) only binds it to a widget. The package
// also reads the chat plugin's registration row (FetchPluginStatus), so
// the Chat tab's gate can name the server's own observation when
// chat.models fails.
//
// One turn works like this: the loop asks the plugin to start a turn on
// the conversation ticket, sending the person's text and attachments on
// the first turn of the message, and follows the reply turn row until
// it lands. When the turn finishes with tool calls, the loop runs each
// call (asking the person first unless the tool is read-only) and sends
// the results with the next turn. It stops when a turn finishes with no
// tool calls, when the step limit is reached, or when the person stops
// it (context cancellation). The plugin writes the comments, turn rows
// and attachments; unsent tool results stay on the Loop until a
// StartTurn succeeds.
//
// **invariant:** every network effect runs as the signed-in person —
// the Store and Model carry the person's credential, and tool calls go
// through /mcp with that same identity. Nothing here escalates.
// **invariant:** a tool result is data, never a turn failure — unknown
// names, invalid arguments, declines and error results all travel as
// tool results the model can read and correct.
// **invariant:** at most one turn is in flight per Loop — turns run
// strictly in order (the plugin refuses BUSY otherwise), and StopTurn
// is called only while a turn is streaming.
package chatloop
