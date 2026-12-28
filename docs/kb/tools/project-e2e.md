# project-e2e

`cmd/project-e2e` proves projects in the browser build against a real omni server
with its auth, git and wiki plugins: the [sync engine](../pages/project-sync.md) from
Go, and the published web app in Chromium.

## How to run

From garnish's folder:

```
export OMNI_E2E_DATABASE_URL=postgres://...   # may create databases there
export PLAYWRIGHT=.../node_modules/playwright # an installed one; garnish has none
go run ./cmd/project-e2e -shots /some/folder
```

| Flag | |
|---|---|
| `-omni ../omni` | omni's checkout |
| `-garnish .` | the garnish checkout whose web app is built and published |
| `-app folder` | a built web app instead, from `scripts/build-webapp.sh` |
| `-run pattern` | which steps of the sync engine, as `go test -run` takes them; `""` for none |
| `-browser pattern` | which steps in the browser, by name; `""` for none |
| `-shots folder` | for pictures, made when it is not there |
| `-keep` | the server stays after the steps, for up to 35 minutes, and the command to run browser steps again is printed |

`CHROMIUM` names a browser when Playwright's own is not installed. omni takes
its database from a local Postgres with or without TimescaleDB; one in Docker is
enough:

```
docker run -d --name garnish-e2e-pg --tmpfs /var/lib/postgresql/data \
  -e POSTGRES_PASSWORD=postgres -p 127.0.0.1:55439:5432 timescale/timescaledb:latest-pg16
```

The server is up after half a minute. The engine's steps take one to four minutes, those
in the browser about ten: some wait for the app's look at the server, once a minute. The
omni checkout has to be [new enough](../pages/server-projects.md#what-the-server-needs).

## What it does

1. Builds omni's end-to-end test with `testdata/hold_test.go.txt` laid over it, the
   engine's tests and the web app, at the same time. No checkout is written to.
2. That test sets a server up from nothing and holds it: a repository with wiki pages
   and the projects of `testdata/repo`, `tides` (a picture, a file over 5 MiB, a
   `.gitignore`, a variant) and `berths`. Rita has the role git_reader; Eli, Emma and Pat
   have git_writer, and the grant `subscribe channel:git.changed`, without which the app
   learns of others' work by asking once a minute; Olga has none.
3. `TestReal` (`app/projectsync/real_test.go`, build tag `wikireal`) runs the engine
   with `NewHTTPRemote`: hundreds of files with timings, the largest message, a
   restart of omni, two people in one draft, publishing, a reader, somebody signed
   out, a lost folder, a lost answer.
4. The web app is published with `omni app publish`, so it runs from the server's own
   address under its Content-Security-Policy.
5. `browser/steps.mjs` drives it. A step has browsers and drafts of its own, so four
   run at once; those that need the newest draft or the whole server run alone, after the
   others. What happened is read from the bare repository and from the app's file
   system in the page, not from the picture. Step 18 is in the dark theme, which the
   command writes to `dark.json` (`PROJECT_E2E_DARK`), for its pictures.

`internal/realomni` starts and ends omni's test, for this and [wiki-e2e](wiki-e2e.md).

## When a button moves

The app is one canvas, so steps click at places. All are in `browser/places.mjs`. Read
them off the pictures of a run with `-keep`. What a person does with them (open a
project, edit, save, publish) is in `browser/app.mjs`.

Do not wait a fixed time for the server: a click beside a dialog that is still small
closes it. `answered` waits until the app has what it asked the git plugin.

A step fails when the program logs an error, the policy refuses something, or the
server refuses a request that is not in the list of the expected ones (`REFUSED`).

## Reads and writes

Pictures go to `-shots`. Everything else is in a temporary folder and goes with the
program, as do the server, its databases and the browser, also after Ctrl-C. The
people's keys are in files only their owner can read. Local ports only.
