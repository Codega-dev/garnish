# hand-drawing: garnish composes, glimmer paints

The `hand-drawing` conformance rule enforces the drawing boundary: glimmer
widgets do the painting, garnish composes them. A decorative panel gets a
styled child widget, never a `Draw` body.

## What counts as drawing

For the **Consumer tier** (garnish's `widgets/`, `cards/`, `pages/`), every
one of these is a Blocking finding:

- **Per-pixel rasterization** — `X.Set(x, y, c)` / `X.SetRGBA(x, y, c)`.
  Banned in the Framework tier too: curves rasterize through the render AA
  primitives (`DrawRoundedFilled` / `DrawArc` / …), never a per-pixel mask.
- **`render.Draw*`** — calls into glimmer's drawing helpers from garnish
  code (the file must import `glimmer/render`).
- **`vector.*`** — calls into ebiten's vector package (the file must import
  it).
- **ebiten paint methods** — `Fill`, `DrawImage`, `DrawTriangles`,
  `DrawRectShader`, `DrawTrianglesShader`, `WritePixels`, matched by selector
  name on a `*ebiten.Image`.
- **`canvas.Surface` painting methods** — the way glimmer actually draws:
  `FillRect`, `Stroke`, `DrawImageRect`, `DrawImageRectTinted`, `DrawText`,
  `DrawSurface`, `DrawSurfaceAlpha`, `DrawSurfaceClipped`, `DrawSurfaceScaled`.
  Matched by selector name, but only in a file that imports
  `glimmer/canvas` — the names are less distinctive than the ebiten ones, so
  the import requirement keeps false positives out.

The finding message for the canvas methods names the seam: garnish must not
draw — compose glimmer widgets; if an affordance needs painting, add the
widget to glimmer.

For the **Framework tier** (glimmer), only per-pixel writes are banned;
widgets paint through `canvas.Surface` by design.

## What does not count as drawing

- **Delegating `Draw`** — a `Draw(s canvas.Surface)` body that only calls
  `child.Draw(s)` (and `Children()`) composes; it does not paint.
- **Surface views and metrics** — `s.SubSurface(...)`, `s.Bounds()`,
  `s.NewLayer(...)`, `s.Clear()`, `s.NewFace(...)` clip, measure or allocate;
  they write no pixels and are not flagged.
- **Widget composition** — constructors, `SetStyle`, layout calls, and
  everything else the glimmer catalog offers.

## Exemptions

Two files are exempt from `hand-drawing` (`conformance/config_default.go`):

- **`widgets/canvas.go`** — the designer canvas is a legitimate compositor:
  it blits the document being edited onto the screen. That is compositing a
  foreign surface, not a widget repainting itself.
- **`pages/theme_panel.go`** — pre-existing direct drawing in a garnish page
  (the font-preview rows call `render.DrawFontPreview`). Marked MIGRATE: lift
  the affordance into a glimmer widget when it is generic; domain-specific
  painting may stay as a garnish widget.

`TestExemptionsAreNotStale` (full tier) checks the lists in both directions —
an exemption that no longer excuses anything fails the gate, so each entry
must keep covering a live violation.

## Gate

`go build ./... && go vet ./... && go test -short ./...`, then
`go test ./conformance/...` once without `-short`. The rule is registered
Blocking; `docs/kb/conventions.md` lists hand-drawing as a hard gate
alongside hand-compose.
