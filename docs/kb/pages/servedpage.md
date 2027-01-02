# garnish / pages / servedpage

`app/servedpage` shows a page that a plugin of an omni server, or the server itself, serves as
a glimmer file: in an application that is not the designer, and without the designer in it.

<!-- Repo-side source for the server page garnish/pages/servedpage.md.
     Edit HERE and push with kbupload. -->

A plugin declares its pages with `plugin.ServeViewsDescribe` (`../omni/docs/kb/plugins/views.md`).
The designer's own reader, `app/views` with `cards.GlimmerView`, turns such a file into the
designer's document. This one builds the widgets straight from glimmer's catalog, and a test
holds the two to the same tree. Change a page by drawing it in the designer or by writing the
file.

```go
var words = servedpage.NewVocabulary("Label", "Container", "Checkbox", "Button", "Tree")

servedpage.Open("tasks", servedpage.Options{
	Owner: "tasks", Words: words, Call: call,
	Commands: servedpage.Commands{"open": func(a servedpage.Args) { goTo(a.Text("href")) }},
}, func(view *servedpage.View) { slot.SetContent(view) })
```

`Open` always gives a view. Where there is no page to show, because the owner does not answer,
is older than the page, or sends one that cannot be read, the view says which of these it is,
in words for the person, and "Try again" asks once more and gives the next view. With a command
`close` it has a button for that too. `View.Missing` tells such a view from a page. `Source` and
`New` are its two halves, for a host that has the source from elsewhere.

`call` posts to `/plugin/<handler>` under the person's own key, and runs its answer in the
goroutine of the user interface. The server decides whether the person may call it.

- **Vocabulary**: which widgets and named values the application's pages may use. What a page
  has beyond that is left out of it, logged, and listed by `View.Gaps`.
- **Lists**, **Records**, **Wires**: see the package's doc comment and `bindings.go`. In short: a
  Tree is filled by a handler, window by window; the handler's other columns go into labels and
  other properties; a signal runs `refresh`, a command of the host (`open`, `close`, `message`,
  or one of its own), or a handler of the page's owner. `Confirm` asks the person first, with
  the host's `Options.Confirm`.
- **The selected row**: a record with `Selected` shows the columns of the row selected in its
  list, and an argument with `Widget` and `Column` passes one of them.
- **A list for a property**: a column that is an array sets a property that is one, such as the
  `Descriptions` of a RadioButton.
- **Slots**: a container that the host fills with a part it makes (`Options.Slots`), such as a
  comparison of two texts, for what a page cannot draw. It is filled again when its arguments
  change.
- **Cards**: a list whose `Target` is a container names in `Card` the widget in it that is made
  for every row. What is bound to a widget in the card is bound in each one. The cards of rows
  that stay are kept over a refresh, so an opened one stays open and what is typed in one is
  not lost. They are kept too when the list cannot be read; the card of a row that moves past
  others is made again. `Once` sets a property the
  first time only, `Lazy` asks for a list once it is shown, and the command `toggle` shows and
  hides widgets.
- **A list that waits**: with `Needs` nothing is asked while an argument is empty, such as the
  words of a search. Every list has the columns `asking` and `answered`, to show that something
  is on its way and to put away the answer to another question.
- **A list that grows**: `First` rows at first, and `More` with each command `more`; the column
  `left` is how many are missing.
- **Rows from a row**: a list in a card may have its rows from a `Column` of the card's row.
- **Choices**: a list whose `Target` is a ComboBox offers its rows: the label is read, the key
  is the value. `SelectFirst` picks the first where nothing is picked.
- **Marked text**: a column `{"text": …, "marks": [[from, to], …]}` shows its marks bold.
- **A chart of points**: a list whose `Target` is a Scatter3D reads its handler to the end, in
  windows, and starts again when `version` changes on the way. A row's record has `x`, `y` and
  `z`; `group` names one of the answer's `groups`. A list with `Of` has the rows selected in the
  chart, so what is selected can be listed as cards beside it. The commands `unselect` (`list`,
  and `key` for one), `mark` (`list`, `x`, `y`, `z`, `radius`, `label`; without a place it takes
  the mark away) and `overview` (`list`) act on the chart.
- **A list for its columns alone**: a container as `Target` without a `Card` shows no rows; its
  handler's columns go where records put them.
- **`Follow`** asks a list again when one of its arguments changes: a column of another list, or
  a parameter that the host changes in the map it gave (`Options.Params`).
- **Narrow windows**: the containers named in `Stack` have their parts side by side in a wide
  page and one below the other in one as narrow as a phone's. A card can be one of them.
- **What a command answers**: `Answer` names it for records and arguments, and `Then` lists
  the commands that follow in place of asking all lists again: `refresh` and `more` with the
  ids of lists, `clear` with those of fields, and any other command, such as opening what was
  made: an argument with `Answer` takes a column of the handler's answer.
- **On**: the channels after whose messages a list is asked again (`Options.Subscribe`). The host
  runs what it is given for that in the goroutine of the user interface.
- **Title** (with `{param}`) and **Width** (`sm`, `md`, `lg`) are for a host that shows the page
  in a dialog.
- A list's handler gets `zone`, the name of the person's time zone (`Europe/Paris`), since it
  writes the times. It is `""` when the system does not say, which the server takes for UTC.
- **Arguments** have names, and come from a constant, a widget, the clicked row, a column
  of a list's last answer (`List` and `Column`), or a parameter of the host.
- **Forms**: `Once` lets a handler fill in a field the first time, and leaves it to the person
  after that. A time is RFC 3339 both ways; an argument that no value was given for is left
  out.
- **A table's columns** may come with the answer (`columns`: title, field, `chip`, `stretch`),
  for one that depends on the data. A chip's cell is an object `{ label, color, tip, … }`; the
  signal `RowAction` is a click on one, with the cell's fields before the row's.
- **What runs** on the server is followed with `again`, the seconds after which the list is
  asked again. A list whose answer is the same stands still, and rows that the person opened or
  closed stay so. It stops with the answer that leaves `again` out, not with a question that failed, and while the page is not on
  the screen.
- **`Wait`** on a wire holds it until nothing more came for so many milliseconds, for a field
  that is typed in. Until the server has what was typed, and longer when it refuses it, no list
  writes over the field, and what the person presses next waits for it. So a page may keep what
  is typed on the server and ask its lists again meanwhile.
- **Two changes of one field** reach its handlers one after another, with `Wait` or without: the
  second is sent once the first is answered, so a slow answer never leaves the older one on the
  server. Of those that wait only the last is sent, unless they are about different rows. What the
  person presses goes after those that wait. The same goes for changes of two fields where one
  sends what is in the other too, to the same handler (a form that is sent as a whole).
- **What is typed stays** also in a text field without such a wire, for as long as the list says
  the same of it as before, or cannot be asked. A card that somebody types in is not made again
  when its row moves among others that can move instead. When a list has other arguments, or
  another row of it is selected, the field shows what it holds now; what was typed until then
  goes to the server first, and so it does when the page is closed. What was pressed before that
  goes after it, and not at all when the server refuses what was typed. So a host runs the answer
  of a call also after `Close`; it changes nothing on the screen any more. One that can hear of no
  answer any more closes the page and answers with `{}` at once: then what waits is sent.
- **What a column sets** runs no wire: a signal is something that the person did.
- **A file for a handler**: an argument with `File`, the endings it may have, asks the person for
  a file, and the handler gets `{ name, data }`, `data` in base64. When they choose none, nothing
  is run. A page has one file for one command, after a press, and only for a handler of its owner.
  The person can choose a file with another ending, so the handler looks at what it gets.
  `{"SenderID": "load", "Signal": "Clicked", "Command": "tasks.load", "Args": [{"Name": "file", "File": ".csv"}]}`
- **An answer as a file**: the command `save` gives the person a file with a `name`, from `text`
  or, for one that is no text, from `data` in base64. It follows a handler:
  `"Command": "tasks.file", "Then": [{"Command": "save", "Args": [{"Name": "name", "Answer": "name"}, {"Name": "text", "Answer": "csv"}]}]`
  The host makes the name one that every system can have, without folders. As a file is asked for,
  one is given after a press only, never after a `…Changed` signal, which also comes when a list
  selects its first row.
- **`Menu`** has the person choose
  what a wire does; an entry is there `When` its argument holds something, and one without a
  command is a line to read.
- **The keyboard** goes to the first text field that `toggle` shows, and a host that opens a
  page to fill in calls `View.Focus`.
- **Boxes to tick**: a row's `checked` ticks its box in a Tree whose `Selection` is
  `selection.Multi`. The Tree's outputs `checked` and `unchecked` are the rows' keys, for a
  handler that answers how the boxes stand after a tick: a folder's is for all that is in it.
  It selects nothing.
- **The row selected first**: a row's `selected` makes it the list's selected one until the person
  selects another. In a Tree with boxes that ticks nothing: records and arguments have its columns.
- Commands of the page's own: `refresh`, `toggle`, `more`, `clear`, `set` (`widget`,
  `property`, `value`), and `expand`, which opens or closes the clicked row of a Tree.
  `refresh` asks the lists whose ids it gets without a name, or all; its arguments with a name
  go to the lists' handlers that once (what a button does to what is listed).
- The owner may be `omni` (`servedpage.Core`): the server's own pages.

An application that gives such a page a screen of its own takes it with
[servedhost](servedhost.md), which has the calls, the question before a command and the messages.

A page has no expressions. What to show, in which words and in which order, is the handler's
work, which a test of the plugin covers.
