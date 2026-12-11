# Design process for this project

glimmer is a Go UI framework where every screen is a composition of widgets.
A page design is therefore a *composition of components*, not a painting.
These process rules exist so that every design maps 1:1 onto widgets that can
be implemented.

## Component-first rule

Any element that repeats in a layout — cards in a grid, rows in a list,
tiles, chips in a group — is a component, because it will be implemented as a
single glimmer widget.

When a design calls for a repeated element:

1. **First design the repeated element standalone**, as its own deliverable:
   - every variant and state it needs (default / hover / selected / disabled)
   - the data fields it binds (title, subtitle, icon, metric, timestamp, …)
   - which color tokens and which shape role it uses
   - its minimum legible size
2. **Then show the page composition**: the layout with real instances of that
   component placed in it — the same component repeated, varying only in
   bound data, never in structure or styling.

Never design a page with N hand-drawn, subtly different instances. The
instances must be visibly the same component, or it cannot be extracted into
a widget.

## New components are proposals

When a design needs a component that does not exist in
`specs/primitives.md`, deliver it as a **proposal**: a standalone component
spec (per the rule above) clearly marked as new. Proposals live under
`proposals/` in this project until the widget is implemented, at which point
a generated card of the real rendering replaces them.

Do not modify files under `foundations/`, `components/`, `patterns/`, or
`specs/` — those are generated from the glimmer codebase and any edit will be
overwritten by the next sync. New work goes in `proposals/`.

## Deliverable checklist for a page design

- Every element on the page names the widget (or proposal) it is an instance of.
- Every color names its token role; every dimension names its metric token.
- Repeated elements reference one component definition.
- States shown where they matter (hover/selected/disabled) using state layers.
- Anything that cannot function in the shown state is absent, not disabled.
