# garnish / pages / wikipage

`wikipage` is a complete wiki client over omni's wiki plugin: the pages in an
explorer and editor tabs ([docpage](docpage.md) on `app/wikifs`), and a bar for
the draft being edited. An application imports it without the designer. garnish
mounts it as its [Wiki page](wiki.md).

<!-- Repo-side source for the server page garnish/pages/wikipage.md.
     Edit HERE and push with kbupload. -->

## Using it

```go
p := wikipage.New(wikipage.Options{Notify: notifyFn, Routes: &wikipage.Routes{}})
p.Wire(wikipage.Binding{Endpoint: endpoint, Token: token,
    Viewer: wikipage.Viewer{ID: viewerID, Name: name},
    Relay: &gqlrelay.Relay{Exec: client, Endpoint: endpoint, APIKey: token}})
```

The page asks the server for nothing before it is first shown, or before an
address or `OpenHref` opens a page of it. `Retarget` moves it to another server
or person: everything starts afresh, so a host calls `Leave` first, which asks about
unsaved text and comments. A new token for the same person on the same server keeps the
tabs. A binding with no token means nobody is signed in: the page asks for nothing,
keeps its tabs, and an address waits until there is a token.

A host that takes the page away with unsaved text in it reads `Docs().UnsavedTexts` first
and gives each to `BringBack` later, which opens the draft it was written in.

Most hosts let package `wikipage/wikihost` do that, as garnish's own page does:

```go
h := wikihost.Wire(p, gql.New(endpoint, token), wikihost.Options{Notify: notifyFn, Refused: signIn})
```

It asks the server who the token is and binds the page to that person, brings the
co-editing relay, and tells by `Retarget` whether a new token is the same person's.
`Refused` runs when the server takes the token no more (a call was answered 401 and
the server says the same when asked who it is). The host then has the person sign in;
their text waits in the tabs. `Update` runs once a frame.

A host with a header of its own leads into the page with `OpenSearch`, the
[search](#search) of the pages, `OpenAnswers`, the answers to a list of questions, `Find`,
a dialog that goes to a page by its title or address, `OpenHome` for the front page,
`OpenDrafts` for the list of drafts and `OpenProblems` for
[what is wrong in the wiki](#the-problems-of-the-whole-wiki). `DraftsShown` and
`SearchShown` say whether that is what shows, for a link in the header that marks
where the person is.

## What the host supplies

| Option | What it is for | Without it |
|---|---|---|
| `Notify` | passing messages | none show |
| `ChatPanel`, or `OfferChat` once the host knows | the "Ask the wiki" drawer | no button |
| `OwnChatButton` | the host has a button of its own for that drawer, which calls `ToggleChat` and shows by `ChatShown` | the page has one in its bar or menu |
| `Routes` | an address for every page | no addresses |
| `ServedView` | draws the plugin's own screen of a draft's signatures | the page's own, with the same ids and commands |
| `SigningProof` | has the person sign in again and answers the proof (`signin.Prove`) | Sign is off and says why |
| `App` | the name under which a person's choices are kept (`app/userstore`) | "garnish" |
| `SaveFile` | keeps a PDF or a data file | a folder to choose, or a download in the browser (`app/savefile`) |
| `AsSite` | published pages are read as on a web site ([As a web site](#as-a-web-site)) | the bar and the tabs of a draft |
| `ConfigureExplorer`, `ConfigureMarkdown` | the look of the list of pages and of a page's editor ([Its look](#its-look)) | garnish's own |
| `Labels` | the words above the list, on its first row and where no page is open | Pages, Home, a hint |

Nothing is needed for [the plugin's pages](#the-plugins-pages).

The person is always the `Viewer` of the binding: comments and co-edits carry
their id. With no id comments cannot be written, and nobody else's is used. The
person's own name is asked of the server when the host does not give it. Other
people's names come from the plugin with each review (`people`) and draft
(`creator_name`), so nobody needs a grant to read accounts. An account without a name
is shown as Unnamed person. An id the plugin does not name (the account is gone, or the
plugin is from before it sent names) is shown as Somebody.

A host that learns only from the server whether there is a chat calls `OfferChat`, with
nil to take it away. The panel is dropped, and its conversation with it, when another
person is bound.

## The plugin's pages

Most of what shows beside the wiki's pages is served by omni's wiki plugin and drawn by
[servedpage](servedpage.md): the problems, a page's history, the guides, the dialogs of a
draft (publish, rename, assign, its changes, the questions of a sync), what of a guide to
print, the list of drafts, the languages and the search. What each shows and what can be
done in it is the plugin's to say
([omni's page](../../../../omni/docs/kb/plugins/wiki/wiki.md)); wikipage gives it a dialog
or the place of the pages, and carries out its commands. The kinds, their parameters, the
commands and the slots are in the package's documentation (`wikipage/doc.go`).

- **A server that does not have a page**, because the plugin is older or the role may not
  read its pages, is told of in the page's place: what is missing and who can help, Try
  again, and Close, which leads back. Opening the drafts, the languages or the search again
  asks again. The wiki's pages themselves need none of these.
- `TestThePluginsPages` reads every kind from the omni beside garnish and fails for a
  widget, property, command or slot that wikipage does not have.

## As a web site

An application whose people read more than they write sets `Options.AsSite`. Published
pages are then read as on a web site:

- one page at a time, without tabs: a page that opens takes the place of the last one;
- above it buttons for PDF, History and Edit, and for people who may edit the page's
  owner, which is `owner` in its settings. PDF asks which is meant when the page is in a
  guide. On a phone Edit stays, and the ⋮ menu has the other two;
- no choice of drafts, no state and no problems of the page: those are for who edits.

A draft has the bar and the tabs described below. The option says which controls show and
no more; colours, corners and distances are the theme's.

## Its look

Colours, corners and type come from the application's theme. For what differs beyond that
the application registers a variant of the widget and applies it in the hook:

```go
catalog.RegisterVariant(catalog.Variant{Base: "FileExplorer", Name: "Page menu",
    FieldOverrides: []catalog.FieldOverride{
        {Field: "HideIcons", Value: true},  // every row is a page
        {Field: "CaretFolds", Value: true}, // a click on a name opens its page and never folds
    }})

opts.ConfigureExplorer = func(fe *files.FileExplorer) {
    _ = catalog.ApplyVariant(fe, "FileExplorer", "Page menu")
}
opts.ConfigureMarkdown = func(m docpage.MarkdownSetup) {
    m.Editor.SetVariant(theme.EditorPage) // the text fills the pane, without mat and frame
}
```

The hooks run each time the list is bound and for each page that opens, after the page's
own settings. They are for the look: what the page has set on the widgets must stay.

## Page history

History lists what the page has been, newest first: of the published pages one row for
each publish, with its message and who wrote it, and in a draft the draft's own saves
before those. A row says the page's own version (`version` in its settings) when it had
one. The newest hundred are listed, and a note says when there are more. For the row
picked the dialog shows what changed, and:

- **Open** shows the page as it was, drawn as in its tab, under a notice that says so. The
  text is that version's; a picture beside the page is the one there is now.
- **PDF** saves the one the wiki keeps of that version. A PDF that belongs to no version,
  such as one imported from before the wiki, has a row of its own.
- **Restore…**, for who may edit, puts that text into the draft shown, or into a new one
  from the published pages, and opens it. Nothing is published by it. A text from long ago
  is restored with its errors, such as links to pages that have moved, and the message
  says how many there are to fix.

The version the page has now has no Restore. With a plugin that does not answer versions
of texts only the changes show.

## On a phone

In a window narrower than `core.BreakpointSm` one part of the page shows at a time
(see [docpage](docpage.md)), and:

- the dialogs take the width there is;
- the choice of languages is a picture without a name, and beside Publish it is in the ⋮
  menu;
- the state of the draft and the problems of the page are in a row below the bar;
- "Ask the wiki" is in the ⋮ menu, so that the draft's name keeps its room. The chat
  covers the page, with a button that closes it, and a link to a page closes it too.

## Languages

A wiki with a folder per language
([omni's rules](../../../../omni/docs/kb/plugins/wiki/wiki.md#languages)) is shown in one
at a time. The bar has a button that names it, and its menu the others, each in itself;
in a wiki with one language there is no button.

- **The page list** is the language's own, without its folder. A new page or a move to
  the top goes into that folder. A page nobody translated is not listed.
- **Switching** takes the page in front along: to its translation, or to the default
  language's page when there is none, and the bar says so. Unsaved text stays in its tab,
  and a draft stays open.
- **A page in another language than the chosen one**, reached by a link or an address,
  says so and offers its translation when there is one. The list stays as it is.
- **An older translation** (its source changed after it did) says so in the bar, and in
  the menu of languages.
- **The choice** is remembered on this computer or in this browser. Until there is one the
  browser's or the system's preferred languages count, then the wiki's default.
- **Links** are offered without the language where they lead to the page without it, so
  that a translated page can keep them.

The languages of a page are asked for once it is in front (`wiki.languages`), and not at
all in a wiki with one. A role from before that handler loses the notices and, on
switching, the way to the translation: the front page of the language is shown then.

### How the translations stand

"Languages…" in the menu of a wiki with more than one, for who may edit, shows the
default language's files in the place of the pages (the plugin's page `languages`, below
the heading of `languages_pane.go`), with a chip for
each other language: green up to date, amber out of date, gray not translated, red failed.
A folder's chip has the worst of what is in it, and folders with nothing to do start
closed. The list is of the published pages or of a draft, which is chosen above it, and
looking at another draft's closes no page. A host opens it with `OpenLanguages`, asks
`LanguagesShown` and `HasLanguages` for its own button, and its address is
`#/?view=languages`, with `&draft=<id>` for a draft's.

- **A page's chip** opens a menu: the state in words with why it failed, the translation,
  Translate, and "It is up to date" for an old one that somebody has read.
- **Translate** says for a folder, a language and the wiki how many are missing and how
  many old, and offers to make only the missing. The server does it
  ([omni's rules](../../../../omni/docs/kb/plugins/wiki/wiki.md#translating)) and saves
  each to the draft, or to the person's own draft "Translations" when the published pages
  show. The buttons are there only when the server has a model.
- **Progress** (`translate.go`) is in the list and, for the person who started it, in the
  bar over every page, also after the wiki was closed and opened again. Cancel keeps what
  is saved. At the end the message names the first pages that failed or need a look.
- **Guidance** opens the page that tells the translator how to write a language, or
  starts one in a draft.
- **Publish** says how many translations of the pages the draft changes are missing or
  out of date, and offers to translate them first. It holds nothing up.
- **invariant:** what is in the place of the pages is one thing: the list of drafts, this
  one, or the pages (`Page.pane`, set by `showPane` alone).

## Guides

In a wiki with guide files
([omni's rules](../../../../omni/docs/kb/plugins/wiki/wiki.md#guide-files)) the page list
is the guides: their sections and pages in their order, in the language shown.

- **A section with a page of its own** opens it, as a folder does. A page that is in the
  list twice opens from both rows, and the one that was clicked is marked.
- **In a draft** a last row, "Not in a guide", has the other pages in their folders.
  Readers get to those by a search, a link or an address.
- **What a guide has stays where it is.** Its sections cannot be renamed, moved or
  deleted in the page list, and a page in a guide can be deleted there but not moved: the
  guide names it by its file. The page says so, and where a guide is changed.
- **A new page** made in a section goes beside the section's first page, and is not in
  the guide until its file has it. The dialog says so.
- **Guides… in the ⋮ menu** lists the guides with the lines of each that need a look, and
  in a draft makes and deletes them. A new guide gets a page of its own, with the person as
  its owner. Deleting a guide deletes no page.
- **Save "..." as PDF…** in the menu prints each guide that has the page in front, as it is
  saved, in the language shown.
- **invariant:** the rows of a guide have paths of their own (`app/wikifs/guides.go`).
  None reaches the server, a save or a tab: `WikiFS.RowPage` and `RowFolder` turn them
  into pages and folders first.

### Changing a guide

A guide file opens in a tab of its own (`GuidePane`), as an outline of its sections and
pages with their titles, folders and what is wrong with a line: no such file, a second page
for one section, or a language without the page. "Show first" goes from one to the next.

- Rows are dragged, or moved with Alt and an arrow, the buttons or the row's menu. Pages
  and folders are dragged in from the page list, or chosen with Pages.
- The star makes a page its section's own. Guide settings opens the guide's own page.
- **invariant:** the text is the guide. The outline is read from it (`app/guideoutline`),
  and each change of the outline is one change of the text, which keeps its comments and
  empty lines and is one step to undo. Saving, unsaved work, checks and co-editing are
  those of any page.
- "Edit as text" shows that text, and is remembered. A text that is no outline shows as
  text whatever was chosen, with the line that is wrong.

### Printing a part

A page, folder or guide whose own page has `partial: true` asks what of it to print: the
pages of a guide by its sections, or the headings of a page. When pages that stay link to
some that go, the links are listed before the PDF is made, with a way to put those back or
to take the others out too. Without `partial`, or when the server cannot list the parts,
the whole prints as before.

A publish that the server holds because a guide's own page does not say what changed
([omni's setting](../../../../omni/docs/kb/plugins/wiki/wiki.md#guide-files)) lists those
pages in the bar, and can go on without.

## Several repositories

A wiki plugin may show several repositories, each with people of its own
([omni's rules](../../../../omni/docs/kb/plugins/wiki/wiki.md#several-repositories)). The
page asks for them with `wiki.repos` (`repos.go`) and shows one at a time:

- **The picker** above the list of pages names the repository and offers the others the
  person may read. With one there is no picker, and a server from before `wiki.repos` has
  one. Somebody who loses the right to the one that is open stays there, with what they
  typed. The bar says so and leads to one that is left (`lostRepo`).
- **Switching** asks about unsaved text first, leaves the draft and the tabs behind, and
  opens the front page of the other. What a person may do, the languages, the drafts and
  the co-editing are the other's from then on. The conversation with "Ask the wiki" stays.
- **The list of drafts** has a tab for each repository of the picker, with the number of its
  drafts.
- **Addresses** of the first repository are as in a wiki of one. Those of another start
  with its name: `#/runbooks/guides/setup/`. A page links to another repository with such
  an address, and `OpenHref` takes it as `/runbooks/guides/setup/`. Links without a name
  stay in their repository, so pages move from a wiki of one unchanged.
- A person who may not read the first starts in the first that they may read.

A host uses `Repos`, `Repo`, `OpenRepo` and, for a Drafts button that is right wherever
the person is, `MayEdit`.

- **invariant:** every call of the backend names the repository it was made for
  (`WikiFS.SetRepo`), so an answer that comes after a switch is never taken for the
  other's, and no save goes to another repository than the text came from.

## Drafts

Published pages are read only. Edit asks for a draft to open or a new one.
Changing the draft changes the explorer, every read, every write and the
co-editing channel in one place (`Page.useRef`), after the question about unsaved
text. After a publish or a discard the published pages show again and the
draft's tabs are closed. When somebody else did it, the draft stays in front under its
name, with its tabs and a notice that it is gone, until the person opens another or the
published pages. What is open then and does something to that draft closes
(`Page.closeAbout`): the Publish dialog, the signatures, a question about it, the ⋮ menu.
In the list of drafts a message says why. The question about unsaved text before leaving
stays. A comment on a draft whose row goes before it was sent (`DraftTalk.keep`) is in a
message, which goes when another person signs in.

"Drafts…" shows the open drafts in the place of the pages: the plugin's page `draft_list`,
below a heading with New draft and the choice of a repository (`drafts_list.go`). There a
draft is opened, at a page it changes: the one that was in front if it is one of them, else
the first. Publish opens its dialog, Discard asks first, and both stay in the list. A
publication that is refused leads to the page, whose bar has the reasons. Renaming keeps the
draft's id, so every link to it still works; "Copy link" copies the address of the draft in
the list, where the application has addresses.

What the page shows of a file (`ChangedFile`, the text with what changed marked) and the
comments on the draft (`DraftTalk`) are wikipage's, in the page's slots. In a comment "@"
offers people; one that is picked is stored as `[@Name](user:<id>)`, as in a ticket.

In a draft, "Changes on this page…" in the ⋮ menu shows the page in front in the same way,
whole and with its unsaved text.

The pages stay open behind the list, with their unsaved text: opening another draft asks
about it, as anywhere, and the button beside the title leads back to them.

## Search

"Search the pages…" shows the search in the place of the pages: the plugin's page `search`
(`search.go`). It looks through the published pages in the language they are read in, by
one or several of three ways, each with its own results:

| Way | Finds | Needs |
|---|---|---|
| By meaning | what somebody means, in other words too; the closest places first | the plugin's search repository, and the search plugin's `search_user` role |
| By word | whole words in any case; `*text*` inside longer words too. A page lists the sections the words are in | nothing |
| By title | a part of a title or an address | nothing |

The page offers what the person may use (`wiki.search.options`) and no more. The ways somebody chose are remembered. In a wiki with guide files a second
choice keeps the search to some guides, or to the pages in none. In a wiki of several
repositories the search is in the one that is shown, and another can be chosen in it: the
same words are looked for there.

When the server has a model, a search by meaning also gets an answer, with the places it
rests on. The card says when an answer may be incomplete, and when the pages do not say:
such a question is noted for the writers (`wiki.search.feedback`), once. "Report these
results…" sends a comment to the same table.

A result opens at its heading, and Back leads to the results as they were. A search is an
address: `#/?view=search&q=<words>&by=smart+word+title&in=<guide>`.

### Answers to a list of questions

"Answer a list…" opens the plugin's page `answer_sheet` (`#/?view=answers`, `served_sheet.go`):
a card for each question, from a CSV file, pasted or typed, with its answer and the pages that
it rests on. The list is on the server, for the person, and what it can do is the plugin's
(`../omni/docs/kb/plugins/wiki/wiki.md`, "The list of questions"). The Page gives the parameter
`lang` and the command `close`, which leads back to the search, and has the file dialogs. On a
server whose wiki plugin has no such page, it says so. What is typed just before the person goes
on to another repository is still sent, to the list it was typed in.

## Reading

Back and Forward show a page from where it was left. A link starts at the top of the page,
or at the heading it names.

The explorer marks the row of the page in front. When a page comes to the front by a
link, an address or a search, the folders down to its row open and the list scrolls to
it. That happens once for each page, so a folder that somebody closes stays closed. A folder that has only its own page
lists nothing, so its row has no caret. Times show in the person's own zone,
and the page history names who wrote each version.

What a person may do comes from `wiki.access`. Until it answers, and when it
fails, the page is read only and says why. It is advice: a refusal by the server
shows as one.

A wiki whose store the plugin only reads (its server backend) has no drafts, history or
image handler. The page is then read only, and images beside a page are read from the
Files store by name.

The published listing and its search leave hidden pages out, as `wiki.tree` does; a
hidden page opens by its address. In a draft hidden pages are listed dimmed.

The bar shows what stands between the draft and its publication: errors, missing
signatures, pending suggestions and the time it is set to be published at, the suggestions with their number once every page that has any is
open (the server counts both halves of a replacement, a page counts one). What it says of errors includes the page in
front as it stands, which is what the badge beside it counts: errors in unsaved
text, or older ones that are published already and do not stop the draft. A page
that is read again is checked again and keeps its count until then. A refused publish lists the pages at fault,
and each opens. One refused for suggestions goes to the first of them.

### Publishing

Publish saves first, after asking, and opens a dialog (the plugin's page `draft_publish`)
that says what the server would refuse now
(`wiki.draft.publish_check`): errors, suggested edits and missing signatures, with a row
for each page that opens it. They keep Publish off. Three things are the publisher's to
decide:

- where the server allows it, a tick publishes pages short of signatures as a minor
  correction, which keeps the signatures the published ones have;
- when the change log of a guide says nothing of the change, a tick publishes without an
  entry. A minor correction owes none;
- "At a set time" schedules the draft (`wiki.draft.schedule`), where the server can. The
  dialog of a scheduled draft opens at its time, to change or cancel it; editors who do
  not publish cancel it in the ⋮ menu.

It also names what goes along: open comments, which are gone with the draft, and
translations that stay as they are. The dialog only advises: when the check fails it can be
published all the same, and a refusal shows in the bar.

### Changes from the published pages, and back

"Bring in published changes" in the ⋮ menu, or beside a publish that met a conflict,
merges what was published since into the draft (`wiki.draft.sync`, `syncing.go`). Where
both changed the same text the draft keeps its own and the published text is a suggestion
beside it. What cannot be one, such as a setting or a page deleted on one side, a dialog
asks about.

"Changes in this draft…" lists the files the draft changes. A change can be undone there,
and a deleted page brought back (`wiki.draft.revert`).

## Saving

Save and Save all go out as one `wiki.save_many`. Typed text leaves a tab only
after a save that succeeded, or after the person chose to drop it.

- **Somebody changed the page first.** The text stays, with an offer to merge or
  to show theirs. A merge starts from the version the text was written from. A
  place both sides changed holds both texts until one is taken, and the page is
  not sent while any is left.
- **The change would add errors.** They are listed above the page.
- **The page was deleted.** It can be saved as a new page.

An open page follows the draft: a change by somebody else loads when nothing was
typed here, and shows as a notice when something was. A co-editor's save arrives
through co-editing instead.

## Data files

A wiki can hold data beside its pages: `.json`, `.yaml`, `.yml`, `.csv` and `.txt`
([omni's rules](../../../../omni/docs/kb/plugins/wiki/wiki.md#data-files)).

- **In a draft** they are in the list, in their folder after its pages, and open as plain
  text. They are saved, renamed, moved and deleted as pages are, and links to them follow.
  A rename keeps the kind of file unless another data ending is typed. The published list
  has none.
- **A save of a `.json` file** indents it by two spaces and changes nothing else: numbers
  and the order of keys stay as written. Text that is not JSON is marked where it breaks,
  stays as typed, and the server refuses it. An empty file is fine.
- **A link to one** opens it in a tab for somebody who is editing, and downloads it for
  everybody else.
- **Somebody else saved it first**: their text can be loaded, or yours saved over it.
  Nothing is merged, since plain text cannot show both sides.
- A plugin from before data files lists none, and a link to one says there is no file.

New data files are not made here; they come with the repository.

A link to an **attachment**, a file that is no text (a PDF, a picture, a document, a
recording, an archive), downloads it for everybody, and so does its address: the browser
keeps it as a download, and the desktop asks for the folder. The application never opens
it. The kinds are those of `wikifs.IsAttachment`, which the plugin gives out, up to 50 MB.
An attachment is in no list. A page whose name ends like one opens as a page.

## Comments and suggested edits

Only drafts have them (`wiki.review.*`; the rules are
[omni's](../../../../omni/docs/kb/plugins/wiki/wiki.md#comments-and-suggested-edits)).
How the page keeps them in step is docpage's
([Comments and suggestions](docpage.md#comments-and-suggestions)); here the store is
the draft.

- An editor's changes go through `wiki.review.write`, a reader's through
  `wiki.review.comment`. A reader in a draft comments, answers, and closes or removes
  their own threads, on text they cannot change. The published pages have no margin.
- The margin opens with the first comment or suggestion, or with the Comments button: in
  the toolbar for an editor, in the bar for a reader.
- A save of a page carries what changed in its review in the same `wiki.save_many`.
  With `review_error` the pages are saved and the reviews are sent until they are too.
- An "@" in a comment or an answer offers the wiki's people (`wiki.people`), to whoever has
  that grant. An editor picked in a new comment is told by mail, where the plugin sends any;
  about an answer it sends none.
- A comment, answer or suggestion by somebody else reaches an open page with the
  `wiki.changed` event.
- A page that moves takes its comments along. When the save could not move them they
  are sent after it, and the page counts as unsaved until they have arrived.
- Leaving a draft or the page with comments that cannot be stored asks first, and so does leaving
  with a comment that is still being written beside a page.

## Live updates

Changes by others arrive with `wiki.changed`. When the server refuses the subscription
(which is final until the page has another server or person), it cannot be held, or
the event about a save made here does not come within a few seconds, the bar says that
live updates are off. The page then looks for changes itself when a page comes to the
front and after each save.

Co-editing needs a grant on `doc.wiki.*`, which editors and publishers have. A reader
opens no such session. Without the grant drafts are edited alone.

## Editing

- **Checks** run on the server as the person types (`wiki.validate` with the
  unsaved text), with quick fixes. They are off while reading.
- **Page settings** are a form from `wiki.meta_schema`. Keys it does not know stay
  as they are, byte for byte.
- **Links** complete to pages and headings, and are inserted as clean URLs. One that the
  list of pages does not answer (another language's page, a file that ends in its
  language) is asked of the server, which knows the wiki's rules: when it is followed,
  or in the link dialog once the target stays as it is. A link is asked about once until
  the pages change, and none is asked about because a page opens.
- **Images** are stored first and inserted when that is done, with the name the
  wiki gave them; see [Images](#images).
- **New pages** ask for a title; the server names the file, or the person does, with
  "File name", where a "/" makes folders. A name has to do on every system: no `:` or `?`,
  no dot in front, none that Windows keeps for itself. It cannot be the address of another
  page, and a folder that is there keeps its spelling. A folder that the new page is the
  first in gets a page of its own in the same save, so that it has a title in the list.
- **New presentation**, in the menu and above the page list, asks the same way and makes
  a deck with one slide; see [Presentations](#presentations).
- **A page that the draft deletes** says so in its place, right after and at its address
  later, with Restore, which brings it back as it is published. Links to it that were taken
  out with it stay out. The old address of a page that only moved leads to where it is now.
  The question before a delete says that only what is published can be restored, and of a
  page that is only in the draft that it cannot be undone.
- **Rename, move and delete** list the links into the page and change them in the
  same save. A signed page, or one whose images lie beside it, does not move.

## The problems of the whole wiki

While a page is edited the bar has its problems. "Problems in the wiki…" in the ⋮ menu, for
people who may edit, lists those of every page: of the published pages, or of the draft
that is open. It is for what nobody edits just now, such as a page that came by git or one
whose link leads to a page that is gone. The errors are listed, and the warnings with a
tick; a click opens the page.

## Presentations

A deck of slides (a `.ss` file) is a page: it is in the page list with an icon of its own, and is linked,
found, saved, renamed and moved as one. It opens as [slides](docpage.md#slides).

- Its address is that of any page, `#/talks/tour/`. When a markdown page has that one the
  deck's keeps the ending, `#/talks/tour.ss`. `#slide-2` behind either is the second slide,
  and a link to a deck completes to its slides.
- What the server finds in a deck is marked in the text, at its line, with the quick fixes.
- A picture that is chosen or pasted while editing is stored as a page's is, and then put
  on the slide. The deck's settings have its position in the menu.
- It is read aloud in the language of its folder.
- Save as PDF makes one sheet of each slide, with every callout shown.

## Help with writing

A page that may be edited has up to three more buttons in its toolbar. One that cannot
work does not show.

- **Dictate** (⇧⌘V or Ctrl+Shift+V) types what the person says at the caret, as
  the server's transcription wrote it down: no model changes it. The same keys or the
  button end the recording, and Esc drops it. The place is marked until the text is
  there, and stays with its words while the person goes on writing. The keys work in the
  page's plain text fields too. It shows where this device can record and `chat.models`
  says `voice`.
- **Improve the selected text** has the server's model write it better (`wiki.improve`).
  It shows when `wiki.access` says `improve` and the server has a model.
- **Link the pages the selected text names** links the titles of other pages
  (`wiki.autolink`). It needs no model.

- **invariant:** a better version and links are only suggested: each change is a
  suggested edit of the person who asked, to accept or reject. An answer about a text
  that has changed since is dropped.
- What a suggestion cannot say, such as a change in a table, a picture or code, is left
  out, and the message says how many there were.
- The microphone is package `app/dictation`, for any text field.
- **A web build must serve the microphone's worklet**, `app/voice/voice-capture.js`, as
  `voice-capture.<first 12 digits of its SHA-256>.js` beside `index.html`.

## Images

No grant on the Files store is needed: images travel by short links the plugin answers
([omni's page](../../../../omni/docs/kb/plugins/wiki/wiki.md)).

- **Showing one:** `wiki.image.read` answers a link, which is read at once. A link that
  is over or refused is asked for again, once. An image that a co-editor puts in is
  read when it arrives.
- **Adding one** (pasted, dropped, or a file chosen with the Image button or with
  Replace… in the image dialog; a browser asks with its own chooser): `wiki.image.upload`
  answers a link, the bytes go there, and `wiki.image.save` commits them. When the
  plugin does not accept the upload it is sent once more. Several go one at a time and
  stand in the page in their order. One that takes the place of an image kept inside
  the page, or of a missing one that is selected, replaces it.
- **invariant:** a link goes with no credential, is used once, and is in no field, log
  or message.
- **When it fails** nothing is inserted. The picture stays while the page is open, and
  the bar offers to try again or to leave it out.
- PNG, JPEG, GIF, WebP and BMP up to 25 MiB are taken, told by their content. SVG and
  anything else is refused in words before a request is made. The file picker of
  glimmer's editor still lists SVG files.
- A plugin from before links, or a role without the new handler, gets the picture
  through the Files store as before, which takes a grant there.

## PDFs

Save as PDF asks the plugin for a page as it is saved (`wiki.pdf`), and reads it by the
short link in the answer; no grant on the Files store or on groups is needed. That is
the normal way, because the plugin's PDF has the wiki's branding and the signatures, and
is the archived file when a published page has one. The page draws a PDF itself only for
text that is not saved, and when the server cannot make one.

## Addresses

`#/<folder>/<page>/`, `#/<folder>/`, `#/`, a heading after `#`, and a draft as
`?draft=<id>` before it. `Routes.Prefix` puts them under a part of their own
(`#/wiki/…`) through the application's router, and leaves every other address
alone; while another page of the application is in front, the address stays that
page's. The list of drafts is `#/?view=drafts` (`#/wiki/?view=drafts`), the languages'
`?view=languages`, a search `?view=search` and the answers to a list `?view=answers`: a "?" in the name
of a page is escaped, so none can have that address. `#/?view=drafts&draft=<id>` opens the list
with the details of that draft. Without a prefix the wiki owns all of them. `#/wiki/<slug>` works either
way. An address or a link that the wiki's `_redirects` lead into another repository opens
the page there. An address that leads nowhere says so, and offers to find or create a page.

## Signing

`wiki.sign` needs a signing proof: a word of the server that the person signed in just
now, for one call. **Sign** asks what is about to be signed, then has the host's
`SigningProof` get one, and sends it in the `X-Omni-Signing-Proof` header of that call.
Most hosts use `signin.Prove`:

```go
SigningProof: func(done func(string, error)) func() {
    return signin.Prove(signin.ProofRequest{App: "mywiki", Origin: origin, Key: key, Connection: connection}, done)
},
```

It has the person sign in again at the identity provider, in the system's browser or, for
an application in the browser, in a window of its own, so the page and its text stay. The
page the application is loaded from needs the few lines of script that `app/signin`'s
package comment asks for; riki's `web/index.html` has them. The server's list of allowed
redirects has to name that page, as for signing in. A code by email is not offered.

- While it waits the dialog says so and has **Stop waiting**. Nothing can tell that the
  person closed the window: at some providers an open one looks closed to the page.
- When the dialog was closed meanwhile, a message says how it ended.
- Until the signatures have been read again after a change, their buttons are off.
- **invariant:** a proof is used once and kept nowhere. One that came after Stop waiting,
  or for another person or server, is dropped.

Without `SigningProof` Sign is off and says why; the state, withdrawing and asking for
signatures work. garnish itself leaves it unset.

Somebody a page names whose account has no name cannot sign. The dialog says so
(`cannot_sign`) with Sign off, so nobody signs in again for nothing.

## See also

- [docpage](docpage.md) — the document page inside.
- [Wiki](wiki.md) — garnish's page, a host of this one.
- [wiki-e2e](../tools/wiki-e2e.md) — runs this page against a real omni server.
