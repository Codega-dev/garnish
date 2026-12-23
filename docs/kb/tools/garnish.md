# garnish

`cmd/garnish` is the garnish application entry point: the WYSIWYG designer
window. It builds `pages.MainPage` and runs it in the native Ebiten window.

## How to run

```
go run ./cmd/garnish
```

## Data it reads and writes

- Reads the project's `.glimmer.go` files and writes them as the user saves
  (through the Designer page).
- Reads and writes `appsettings` (server URL and data token) and the
  per-project session (active page, document and chat tab) under the user's
  configuration directory.
- Connects to the omni server for data-backed pages when signed in.
- Takes no server binary of its own; it runs offline for local pages and the
  designer.
