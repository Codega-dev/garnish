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
// **invariant:** a local file is replaced only while it has exactly the version
// that was fetched, merged or given up, checked in the same step as the
// replacement (Config.Swap).
// **invariant:** the state file says what is about to happen before it happens,
// so a stop at any moment, and an answer that never came, are understood later.
// **invariant:** a send without an answer is looked up by the id in its commit's subject
// before anything is made of what the server has now. Whether it landed is known, or a
// person is asked; it is never guessed.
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
// Known limits, all of a lost answer. A merge that makes the draft equal to the main version
// leaves no commit that git.log names, so the person is asked although it landed. When the
// first commit of a new draft only removes files, and that draft is discarded before its
// answer comes, the deletion counts as never sent.
package projectsync
