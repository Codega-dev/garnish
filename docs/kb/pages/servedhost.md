# garnish / pages / servedhost

`servedhost` shows a page that a plugin of an omni server, or the server itself, serves, as a
screen of an application. [servedpage](servedpage.md) reads the page; this package does what
each such screen needs besides: it asks for the page and calls its handlers as the person
signed in, asks them before a command that wants it, copies text and shows messages.

<!-- Repo-side source for the server page garnish/pages/servedhost.md.
     Edit HERE and push with kbupload. -->

```go
screen := servedhost.New("stock", servedhost.Options{
	Owner: "stock", Kind: "stock_list", Words: words,
	Client: func() *gql.Client { return gql.New(endpoint, token) },
	Post: host.Post, Notify: notes.Notify,
	Commands: servedpage.Commands{"close": func(servedpage.Args) { showHome() }},
})
```

- **Owner** is a plugin's name, or `servedpage.Core` for the server's own pages.
- **No page to show**: when the server is older, the plugin is not there, or the application
  cannot read the page, the screen says so with a button that asks again, and one that closes it
  where there is a command `close` ([servedpage](servedpage.md)). `Missing` tells the application.
- **Commands** beside `copy` (`text`), `message` and `save` are the application's.
- **Subscribe** brings the messages of the server's channels, for the lists that are asked again
  after one (`On`). Without it such a page says so in its gaps, and the person asks again. What it
  is given to run (`heard`) has to run in the goroutine of the user interface.
- **Files**: a page can ask for a file and give one ([servedpage](servedpage.md)). The one asked
  for may have 5 MB (`MaxFile`): omni gives a plugin requests of 8 MB at most, and the file is in
  one in base64. A larger one is refused before anything is sent. The one given may have 16 MB
  (`MaxSave`). In the browser it is a download; on the desktop the person chooses the folder, and
  no file there is written over (`app/savefile`). An application that shows pages without this
  screen has both with `PickFile` and `File`.
- An answer that comes while nobody is signed in shows nothing. It is given to the page once the same
  person is signed in again with the same key, and is dropped for anybody else. One that comes after the screen was
  closed shows nothing; what the person changed last, and waited for it, is sent then.
- `Gaps` is for a test: what a page has that the application's vocabulary has not. It takes the
  application to give `Subscribe`.
- **Fit** has a page be as high as what is in it, for a part of a longer screen.

## Several pages on one screen

What somebody looks after is often the business of several plugins. `NewSections` puts a page
of each below the other under one title, with one arrow back and one button that asks
everything again; the application only says which pages, in which order:

```go
screen := servedhost.NewSections("shop", "The shop", home, []servedhost.Options{
	{Owner: "stock", Kind: "stock_summary", ...},
	{Owner: "orders", Kind: "order_log", ...},
})
```

A page that its owner does not have, or does not give to this person, takes no place. When that
is so of all of them, the first says so.
