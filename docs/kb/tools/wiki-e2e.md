# wiki-e2e

`cmd/wiki-e2e` runs the [wiki pages](../pages/wikipage.md) against a real omni server
with its auth, git and wiki plugins.

## How to run

```
go run ./cmd/wiki-e2e [-omni ../omni] [-shots folder] [-run pattern]
```

Another application on [wikipage](../pages/wikipage.md) runs its own tests on the same
server by giving a command, from its own folder:

```
go run example.com/garnish/cmd/wiki-e2e [-omni ../omni] [-shots folder] go test -tags wikireal ./...
```

The command gets this program's environment. garnish's own tests do not run then.

Once the server is up, this program writes a handoff file at
`<user cache dir>/garnish-wiki-e2e/server.json`, holding the path of the file
with the server's details in `details` and the folder for pictures of the
pages in `shots`. `wikipage/wikireal` reads it, and skips when it is absent.
It is removed when this program ends.

`-omni` is omni's checkout, defaulting to `../omni`. It takes about three
minutes. omni's side needs a Postgres server on which it may create databases, named
by `OMNI_E2E_DATABASE_URL`; its default is a local one.

## What it does

1. omni's own end-to-end test sets everything up from nothing and holds it
   (`TestWikiE2EHold`): a database, the server and its plugins, a repository with a few
   pages, and people who have signed in. Rita reads, Eli and Emma edit, Pat publishes
   and has no name. It writes where they are to a file that only its owner can read.
2. `TestRealWikiEntry` (`pages`) goes through garnish's own Wiki page, with the drafts
   screen that the plugin serves.
3. `TestRealWiki` (`wikipage`) has the four of them do the whole job of a wiki, each in
   a window with a pointer and keys of its own. omni restarts in the middle. They see
   each other's names, and a reader's PDF is the wiki's own. Eli has a list of questions
   answered by a model that is made up, once omni's search plugin is there, and Rita may
   not. Rita follows links to files that are no pages.
   Eli deletes a page and has it back. Eli discards a draft that Emma is in, and Emma
   opens another. Pat has the Publish dialog of a scheduled draft open while it is published
   elsewhere. Eli names the file of a new page.
   Eli names Emma in a comment.
   At the end the wiki gets a second language and a guide, which a reader switches
   between, follows and prints, and a second repository, which somebody who may read
   both can search. So this test is the last.

Both tests have the build tag `wikireal`, and skip when the handoff file is absent. Their steps build
on each other, so the first that fails ends the test. `wikipage/wikireal` is their way
to the server, and that of other applications.

## Reads and writes

Writes pictures of the main states to `-shots`, a folder that exists. Everything else
goes to a temporary folder, the tests' home folder included, and is deleted. omni's
processes, databases and files go when it is told to stop, and also when this program
is killed. Local ports only.

## When it finds a fault

A fault in garnish gets a test against `wikipage/wikifake` too, after the fake has been
made to do what the real server did. So the fake announces a change before it answers
the call, gives a caller the grants of a wiki role and no others, and refuses a link
that is over the way omni does.
