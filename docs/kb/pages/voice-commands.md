# garnish / pages / voice commands

Hold the voice key, speak one command about the page you are looking
at, release: garnish transcribes the hold, resolves what you pointed
at, asks the model one structured question, and applies the answer to
the designer canvas. The voice key is the system-wide hotkey where the
platform has one, and the in-app `F8` hold key everywhere else — see
*The voice key* below. The on-screen surface is the rail's Voice entry —
it lights while the command records, the outcome arrives as a caption
toast, and a click opens the command history; see *The rail surface*
below. The pipeline is `app/voicecmd` — a controller
that holds the recording state and nothing else, every collaborator a
seam, every surface call on the UI goroutine, everything it has to
tell the person an `Event`. It is dev-only like the rest of the mci
surfaces: the controller is built only while mci is present, because
only mci answers the command. The transcriber is `app/voice` (a
recording in, a timed transcript out); the question goes through
`chatclient.AskForm` under the tool `voice.command`.

## The voice key

Two keys drive the same controller. The **system-wide hotkey**
(`voice.Hotkey`: Win+H, or Ctrl+Win+H when the OS reserves it)
registers only on a platform that has one — Windows — and only while
mci is present. The **in-app hold key** is `F8`: a key-down that is
not a repeat and carries no modifiers starts the recording, the
key-up ends it — on every platform, whenever a controller exists. The
browser has no system hotkey and that is not an error: F8 is the
voice key there, and the entry's tooltip names the key the person
actually releases.

The F8 handlers sit on the shell root, so the key works wherever focus
is; a widget that handled F8 itself would win, and none does. Key
events arrive on the UI goroutine, but the controller's `KeyDown` and
`KeyUp` block until their publishes reach the UI thread — so the
handlers hand the calls to a worker that keeps their order, the same
rendezvous the hotkey's message-loop goroutine waits on.

## The rail surface

The Voice entry is a mic **action entry** on the main rail — an
`AddActionTab` between the spacer and the menu — found by the id that
`AddActionTab` synthesises from its label, `main-rail_action_Voice`, so
never by rail position. It lives and dies with the controller: hidden
at boot, shown by the first presence delivery that finds mci present,
hidden again when mci goes. The hide is the rail header button's own
visibility — `SetTabHidden`, the same mechanism the four mci tabs use —
so a hidden entry takes no space, gets no input and is skipped by
keyboard navigation, and the hide clears the listening light. Its
tooltip names the keys that talk and what a click opens — `Voice
commands: hold F8 to talk, click for history` — with the system
hotkey joining the text where the platform has one (`F8 or Win+H`).

The entry's **selected treatment is the listening indicator**: a
`Listening` event lights the mic and swaps the tooltip to `Listening:
release F8 to send`; a `Thinking` event keeps the light on, swaps the
glyph for the theme's registered sync icon — a progress glyph, not the
mic — and posts the heard sentence as an info caption (`Heard: <Heard>`)
when the event carries one. Any other event puts the light and the mic
glyph back. The status line carries no voice text.

Each outcome arrives as one **caption toast** on the page's voice toast
list (`voice-toasts`, a `NotificationList` in the Toasts variant — one
item at a time, bottom centre): title `Voice`, the sentence the
controller said, dismissible — and a failed command's caption reads
`Voice: <error>`, the controller's own error words, at error severity.
A new caption retires the showing one first, the list's own
one-at-a-time discipline. The edits kind carries the **Undo** action; tapping it
runs the `edit.undo` verb through the same command path Ctrl+Z uses —
the focused widget as the caller, so a focus-aware handler resolves it
the same way — and the undo's own canvas mutation retires the toast
through a watch registered after the edit landed, so the watch only
ever sees later changes: a document moved by any hand has ended the
offer. The chat kind carries **Open**, which opens the history
popover on the session's thread.

A click on the entry toggles the **history popover**: built once,
beside the entry (the rail's submenu placement) on fixed paper — 80×88
theme grid units, wide enough for a transcript and tall enough for a
few turns — whose content swaps between two states. With a voice
session the content is the project's chat panel, a self-contained card
so the popover composes nothing by hand; the panel binds to the
session's ticket id through `OpenHarnessSession`, and the bind is
retried while the popover is open: the panel's presence probe lands
asynchronously, and a refused bind re-offers the moment the harness is
offered. With no session yet the content is the empty state — the
caption `No voice commands yet. Hold F8 and speak.`, no sample rows.

Wiring follows the wire model where it reaches: the toast list's
action tap is a wire in `Build()` like any other. The entry's click
keeps no wire form — the wire model's member form addresses ButtonGroup
buttons only, and TabView exposes no click signal — and the undo watch
targets the active canvas as selected at runtime, which no designer
wire can name; both hand-wirings carry conformance ignore directives.

![Voice control placement sheet](voice-control-sheet.png)

The sheet records the placement the owner chose: the left column — the
rail entry — is what was built, and the top-bar column is the planned
next step, a separate held plan building on this one.

## Microphone capture in the browser

The wasm build captures through `getUserMedia` and an
`AudioWorkletNode` (`app/voice/capture_js.go`; the worklet module
rides a Blob URL, so no new file is served). The audio context hands
over 32-bit float samples at its own rate — commonly 48 kHz stereo —
and `wavMono16kFloat32` converts them to the transport format: the
16 kHz mono PCM WAV the transcriber expects. When the capture ends
the track stops and everything the page allocated is released.

The page must be a secure context. Without https (localhost excepted)
there is no `navigator.mediaDevices`, and the command ends on
`voice: microphone capture needs https (or localhost) …`. The first
capture raises the browser's microphone prompt; a refusal ends it on
`voice: microphone permission was denied … — allow microphone access
for this page, then hold the voice key again`, and any other failure
of the request says so with `voice: microphone request failed …`.

## The flow, step by step

1. **Hold (KeyDown).** The start cue sounds, the recorder starts, and
   a `Listening` event lights the rail's Voice entry — the selected
   treatment on the mic is the listening indicator. From this moment
   every shell frame feeds the controller one pointer sample —
   `Update` calls
   `AddPointer(core.CursorPosition())` — timed from the recording's
   start.
2. **Release (KeyUp).** The stop cue sounds, the recorder stops. A
   recording shorter than 300 ms is a tap of the voice key: dropped,
   with no event at all. A real hold publishes `Thinking` and runs
   the command off the UI goroutine.
3. **Transcribe.** The WAV goes to the transcriber, which answers with
   the text and one `voice.Word` per word, each with its start and end
   in milliseconds from the recording's start. Nothing transcribed ends
   the command on `I could not understand that.`
4. **Resolve, on the UI goroutine.** Through the `RunOnUI` seam the
   controller takes the surface (the designer's, only while the
   designer is the shell's active page), marks the pointing words
   against the stored pointer samples, reads the pointer at release and
   the current selection, and pulls the page outline and the catalog.
5. **Ask.** One structured question: the stable system text verbatim,
   and the changing prompt — the command with its marks, what each mark
   points at, the release pointer, the selection, the outline, and the
   catalog with full fields for every marked, released and selected
   target's type. The answer is one JSON object: `kind`, `say`,
   `edits`, and the `node` a no-fit concerns.
6. **Act** — one of the four kinds below.
7. **Keep the history.** An edits, no-fit or unclear answer is noted to
   the project's chat session (a `user` row carrying the command with
   its marks, an `assistant` row carrying the one sentence); a chat
   answer sends its command text to the session instead.
8. **Finish.** The final `Event` puts the entry's light out and ends on
   a caption toast: the sentence the model said — for edits the toast
   carries the Undo action, for chat the Open — or `Voice: <error>` at
   error severity when the command failed.

## The pointer-mark rule

`this`, `that`, `these`, `those`, `here` and `there` (compared in lower
case, punctuation stripped) are pointing words. For each one, the
stored pointer sample nearest in time to the middle of the word marks
it — when that sample sits within 500 ms of the word and resolves to a
target on the surface. Marks are numbered `[1]`, `[2]`, … in word
order; a word pointing at the same target as an earlier mark reuses its
number, so "move that there to here" carries one mark, not three. The
marked word carries `[n]` in the command line the prompt shows. With no
mark, the model reads through in order: the selected widget, then the
pointer at release.

## The four answer kinds

- **edits** — the command changes this page's widgets and the catalog
  can do it. The edits apply in order through the canvas's own edit
  application (`canvasedit`): `insert`, `set_variant`, `set_field`,
  `move`, `delete`, under the undo label `Voice: <transcript>`. An
  apply error earns exactly one more ask, its prompt ending with
  `Your last answer could not be applied: ` and the error; a second
  failure ends the command on `Err`. An `ErrNeedsVariant` from the
  canvas is a no-fit in disguise and takes the no-fit path.
- **no_fit** — the command asks for a look or behaviour no listed
  widget, variant or field gives (a colour or border no variant has).
  The surface offers the variant: the node is selected, the side
  panel's Variants tab is raised, and the panel points at the node's
  widget and current variant. Nothing is created — making the variant
  is the person's move from there — and the said sentence carries the
  hint to duplicate one.
- **chat** — the command is a question, asks to change code, data, or
  anything that is not this page's widgets, or is too large for a few
  edits. The command text is sent to the project's chat session and a
  caption toast says `Sent to the chat.`, carrying the **Open** action
  that opens the history popover.
- **unclear** — the model cannot tell what is meant or what is
  pointed at. It says what it needs to know; nothing changes.

## What the system text says

The system text travels verbatim with every question — a stable prefix
the question engine can cache — and its rules are: use the nearest
thing that exists, a catalog widget first, then one of its variants,
then a listed field; never invent a widget, variant or field name, and
never use several edits to imitate a look; `say` is one short sentence
per kind (past tense for edits, what is missing for no-fit, what you
need to know for unclear, empty for chat); a marked word's mark beats
the selection, and the selection beats the release pointer; and the
command comes from speech recognition — ignore filler words and
repeated starts, and read through small mis-hearings.

## The Surface seam

`voicecmd.Surface` is the controller's whole view of a page:
`TargetAt` (what a point resolves to, and where an insert there would
go), `Selected`, `Outline`, `Catalog`, `Apply` and `OfferVariant`.
Every call runs on the UI goroutine through `RunOnUI`, and the surface
is taken once per command — the designer's implementation accumulates
the targets a command resolves so the outline can narrow around them.

Today the designer canvas implements it (`pages/designer_voice.go`):
`TargetAt` converts the window point into canvas space and reads the
widget under it (`NodeAt`) plus the insert position (`ProbeDrop`); the
outline is one line per document node, the whole document up to 400
nodes and past that the ancestors, siblings and two levels of
descendants of each target and the selection; the catalog lists every
insertable palette type and, for the requested types, every declared
field with its kind, options and current value — never the Style
group, because a spoken command reaches a look through a variant,
never through raw style. A live page is meant to be a second
implementation of the same seam. With no surface — the designer is not
the active page — the command goes to the chat session instead.

## The chat session

One session per project keeps what voice commands said and did. Its
ticket id lives in the session state (`session.ProjectState.VoiceChat`)
so it survives restarts; the session is opened on first need, and a
refusal (`no_such_session`) reopens it once. History rows are noted
with `chatclient.Note`; a chat answer is posted with
`chatclient.Send`. Its on-screen face is the history popover on the
rail's Voice entry — *The rail surface* above.

## Not built yet

- A screenshot sent when a reference cannot be resolved — a no-fit
  opens the Variants tab and nothing more.