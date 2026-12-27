// Package projectsync keeps a project folder level with a draft on an omni
// server's git repository. It is what the browser build has instead of a folder
// on a disk: everything else opens, scans and saves files with os.*, and an
// Engine sends what changed and fetches what others changed. It is a small git
// client without git: a folder on whatever file system os sees, a Remote, and a
// state file outside the folder.
//
//	remote := projectsync.NewHTTPRemote(connection)
//	projects, err := projectsync.Projects(ctx, remote, "")
//	e, err := projectsync.Open(ctx, projectsync.Config{Root: …, State: …, Server: …,
//		Project: projects[0].Folder, Remote: remote, Busy: …})
//	go e.Run(ctx)
//
// Every file has a base, the server's version (a git blob id) it was last level
// with. A file whose version differs from its base has changed here; a server's
// version that differs from it has changed there; both is a merge, and what
// cannot be merged is a conflict that waits for Resolve. The main version is
// never written to but by Publish; the first change makes a draft.
//
// What stays on this machine: .git, .DS_Store, the temporary files the app's own
// writers make, and new files a .gitignore of the repository excludes
// (Status.Ignored). The server refuses the latter, and with them the commit they
// are in. A file that is on the server already is sent whatever .gitignore says.
// Links and special files are left alone and listed in Status.Unsendable.
//
// Changes too large for one message to the server go in several commits to the
// draft, in an order that leaves the draft usable after each of them, and
// Status.Waiting lists the rest until the last one is in. Publish starts only
// after that. One file too large for a message is never sent; it is Unsendable.
//
// **invariant:** no path through the engine loses a local change without the
// person choosing so (Resolve with Theirs, ResolveMissing, DiscardDraft).
// **invariant:** every write to the server names the version it replaces, and a draft
// is deleted only at the commit whose changes were listed.
// **invariant:** what a person gives up is what they were shown: Resolve and
// DiscardDraft take the word for it that Compare and PreviewDiscard gave, and refuse
// with ErrChangedAgain when it is no longer so.
// **invariant:** the sides of a conflict are files of the draft and of the main version. What
// the server's git has merged itself is never taken for one of them, and what it leaves out of
// its answer is asked about (ownTexts).
// **invariant:** a local file is replaced only while it has exactly the version
// that was fetched, merged or given up, checked in the same step as the
// replacement (Config.Swap).
// **invariant:** the state file says what is about to happen before it happens,
// so a stop at any moment, and an answer that never came, are understood later.
// **invariant:** a send without an answer is looked up by the id in its commit's subject
// before anything is made of what the server has now. Whether it landed is known, or a
// person is asked; it is never guessed. An answer to one try settles that try only: a send
// is forgotten when it is known what became of all of them.
// **invariant:** that the server has everything is proven, not concluded from there being no
// record of something else. Flush, SwitchDraft and Unsent say it only when nothing is
// unsettled (a file, a send without an answer, a removal that is due, a question) and a
// listing of the draft from after the last send showed every file as it is here.
// **invariant:** nothing here is removed from the server while a file that waits may be
// what became of it.
// **invariant:** files written together in Engine.Exclusive are sent in one commit
// that holds no half of a save, as long as what waits in their folder (a page's
// folder with the models in it) fits one and the person does not go on saving
// without a pause for seconds.
// **invariant:** an empty or missing folder is never read as "delete
// everything", see Status.Missing.
// **invariant:** a file that was written after the folder was lost, or in the place
// of one in Status.Missing, has no base: it is a conflict with the server's, never
// a new version of it. Both state files know of a loss before the engine goes on.
//
// **invariant:** an answer to a question with the main version that the server refuses is
// taken back: the question is in Status.Conflicts again.
// **invariant:** Publish never asks the plugin for a merge that its checkout of the main
// version cannot take back, for nobody could publish after that (tryPublish).
//
// Known limits, all of a lost answer. A merge that makes the draft equal to the main version
// leaves no commit of the draft that git.log names. A send that was the first change of a
// draft somebody else had made can then be looked for in vain, so the person is asked although
// it landed. (Of a draft that was made here it is known if the server has the contents that
// were sent, for nobody else could have made it.)
// When the first commit of a new draft has no content that is new to the server (it renames,
// copies or removes files), and that draft is discarded before its answer comes, the change
// counts as never sent, and goes into another draft. When such a commit is carried out twice,
// each time in a draft of its own, and the connection goes before the second one is deleted,
// that draft is left over for somebody to discard. A request that reaches the server only
// after the draft has gone on without it is no longer waited for: it counts as a change by
// somebody else, and brings back here what the person had taken back meanwhile.
//
//   - That second draft is also left over when the person's role may not call git.contains, or
//     the plugin is too old for expect_head: nothing says then that nobody has worked in it.
//   - A squash made outside the plugin drops the ids of the sends. A first change without new
//     contents that was published that way, and then taken back, counts as never sent: it goes
//     into a new draft, not over the main version.
//
// And one of git's: when the draft moves a file, and the main version has changed that file and
// also has the very same new one, git merges without a question and leaves the change out. A
// plugin that lets git take a folder for renamed (from before it merged with
// merge.directoryRenames=false) can lose a file in the same silent way.
package projectsync
