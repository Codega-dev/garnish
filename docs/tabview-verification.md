# Tab rail (action menus + spacers + kind toggle) — visual verification

Each section pairs an expected state with a screenshot in `shots/` and
the user-visible step that produced it. Read the **What to check**
bullets against the rendered image; any mismatch is the bug.
Intermediate states are documented (not just the final happy path) so
a regression in one step is caught before it compounds.

Screenshots are produced by `cmd/widget-shots` — each `garnish-tab-rail-*`
shot is a small in-memory scene (no live designer, no real mouse) that
stages the doc + canvas / inspector / Connect surface for the step.
Regenerate after editing scenes with `go run ./cmd/widget-shots`.

The reference flow:

1. Drop a `SidebarTabs` on an empty canvas.
2. Add three tabs.
3. Convert the second tab to a **Spacer**.
4. Convert the third tab to an **Action (menu / settings)**.
5. Add three menu items to that action.
6. Wire the first menu item in the Connect tab.
7. Save → check the emitted `.glimmer.go` body.
8. Re-open the project → confirm everything is preserved.

The visual chrome lives in two glimmer packages
([`containers.TabView` / `SidebarTabs`](../../glimmer/containers)
and [`inputs.ButtonGroup`](../../glimmer/inputs/buttongroup.go))
plus garnish's [`inspector_tab_header.go`](../pages/inspector_tab_header.go)
+ [`canvas_hooks.go`](../widgets/canvas_hooks.go). When a step's expected
state doesn't match, those are the files to grep.

---

## 1. Empty SidebarTabs dropped on canvas

### garnish-tab-rail-empty

![garnish-tab-rail-empty](shots/garnish-tab-rail-empty.png)


**Setup:** drag-drop the `SidebarTabs` palette entry onto an empty canvas.

**What to check:**

- The rail occupies the left 160 dp of the dropped widget, with a 1 dp
  `OutlineVariant` divider on its right edge.
- An empty content area sits to the right of the rail.
- A `+` affordance is anchored at the *bottom of the rail* (not the top
  and not the side) — `TabView.addButtonRect` derives it from
  `tv.group.Bounds().Bottom() + group.Gap`. If it's elsewhere, the
  group's bounds aren't getting set in `layoutVertical`.

---

## 2. Three tabs added

### garnish-tab-rail-three-tabs

![garnish-tab-rail-three-tabs](shots/garnish-tab-rail-three-tabs.png)


**Setup:** click the rail's `+` three times.

**What to check:**

- Three rows in the rail labelled `TAB 1`, `TAB 2`, `TAB 3` (vertical
  rails uppercase labels per M3 nav-rail spec — `tv.Vertical` is the
  on-switch in `AddTab`).
- The first row carries a 3 dp Primary vertical bar on the rail's right
  edge — the active-tab indicator.
- The `+` stays just below the third row (still anchored to
  `tv.group.Bounds().Bottom()`).
- The content area on the right is an empty `Container` belonging to
  the active tab.

---

## 3. Click tab 2's header → inspector pane

### garnish-tab-rail-tab-inspector

![garnish-tab-rail-tab-inspector](shots/garnish-tab-rail-tab-inspector.png)


**Setup:** click the `TAB 2` header on the canvas (not the content area).

**What to check:**

- Inspector header reads `SidebarTabs — tab 1` (rail index, zero-based).
- `kind` dropdown is set to **Tab**.
- `label` text input shows `Tab 2` (original casing — uppercase only
  applies to the rendered button).
- `icon` autocomplete is empty.
- Below the icon row is a one-line hint: `Content: Container
  (Container2) — click inside the tab to edit.`
- Connect tab (separate panel) shows the `SidebarTabs` source with its
  `TabChanged(int)` signal — that's the parent's catalog signal, not
  the content `Container`'s. If Connect is blank, `refreshConnector`
  isn't routing the synthetic tab-header selection through
  `SelectedNode`.

---

## 4. Flip tab 2's kind to Spacer

### garnish-tab-rail-spacer-applied

![garnish-tab-rail-spacer-applied](shots/garnish-tab-rail-spacer-applied.png)


**Setup:** in the inspector pane from step 3, change the `kind`
dropdown to **Spacer**.

**What to check:**

- Tab 2's button disappears from the rail. The remaining rail is
  `TAB 1` at the top and `TAB 3` pushed to the *bottom* of the rail
  (the spacer's leftover-space share fills the gap).
- The spacer slot — the empty band between the two buttons — paints
  a softly-tinted rounded region with a vertical double-headed arrow
  (`display.DrawSpacerPlaceholder` in Primary at low alpha). This is
  the same chrome a free-standing `display.Spacer` shows; if it's
  missing, `TabView.Layout` isn't propagating `Designer.InDesigner`
  down to `tv.group`.
- The `+` stays inside the rail (clamped to `b.Bottom() -
  addButtonWidth`); it does NOT get pushed off-screen by the spacer.
- Inspector pane now shows only `kind` (Spacer), no label / icon /
  menu-items sections.
- `tabKinds` prop on the `SidebarTabs` node becomes
  `[tab, spacer, tab]` — visible in the dev console or via a save +
  diff.

---

## 5. Flip tab 3's kind to Action

### garnish-tab-rail-action-empty-menu

![garnish-tab-rail-action-empty-menu](shots/garnish-tab-rail-action-empty-menu.png)


**Setup:** click tab 3's header → inspector pane → set `kind` to
**Action (menu / settings)**.

**What to check:**

- Tab 3's label stays `TAB 3` (unless renamed); the active-tab indicator
  does NOT appear on it — actions never become the active destination.
- Inspector pane shows: `kind` = Action, `label`, `icon`, plus a new
  **Menu items** section with a `+ Add item` button and the hint
  `Wire each item's click in the Connect tab.`
- The "Menu items" section is initially empty (no item rows). A fresh
  empty `Container` is the action's child in `parent.Children`
  (created by `applyTabKindChange` on the tab → action flip); this is
  the host for the upcoming Button items.

---

## 6. Add three menu items + rename them

### garnish-tab-rail-action-three-items

![garnish-tab-rail-action-three-items](shots/garnish-tab-rail-action-three-items.png)


**Setup:** click `+ Add item` three times in the Menu items section;
rename the inline labels to `Profile`, `Preferences`, `Sign out`.

**What to check:**

- Three rows under Menu items. Each row is a text input bound to the
  item label plus an `✕` delete button (no "Wire" button — wiring is in
  Connect).
- Renaming an item updates per-keystroke. The first row's input shows
  `Profile`, etc.
- `+ Add item` still sits below the three rows.
- The action button on the canvas stays unchanged (the menu items are
  not rendered in the rail — they pop up at runtime via the auto-built
  `glimmer.Menu`).

---

## 7. Connect tab — per-item Clicked signals

### garnish-tab-rail-action-connect-fanout

![garnish-tab-rail-action-connect-fanout](shots/garnish-tab-rail-action-connect-fanout.png)


**Setup:** with tab 3 (the action) still selected from step 6, look at
the Connect tab panel.

**What to check:**

- Connect's source heading is the `SidebarTabs` node.
- Four signal sections in the tree:
  1. `TabChanged(int)` — the parent rail's own signal.
  2. `Tab 3 → Profile · Clicked()` — the first menu Button's `Clicked`
     fanned out by `SignalConnector.gatherSources`.
  3. `Tab 3 → Preferences · Clicked()` — likewise.
  4. `Tab 3 → Sign out · Clicked()` — likewise.
- Each section has an `Add handler…` row beneath it. Picking a handler
  for `Profile · Clicked()` stores a wire with `SenderID =
  <profile-button-node-id>`. The fanout requires `gatherSources` to
  walk action tabs' menu Containers; if those signals are missing, the
  walk isn't firing or `tabKinds` isn't set.

---

## 8. Wire `Profile · Clicked` to a page handler

### garnish-tab-rail-action-profile-wired

![garnish-tab-rail-action-profile-wired](shots/garnish-tab-rail-action-profile-wired.png)


**Setup:** in Connect, expand `Tab 3 → Profile · Clicked()` and pick a
page handler (e.g. `openProfile`) from the Add-handler combo.

**What to check:**

- The Add-handler row collapses into a handler row showing
  `openProfile()`, with the Tree's built-in `✕` revealed on hover.
- A new entry appears in the document's `Wires` array with `SenderID =
  <profile-button-id>`, `SignalName = Clicked`, `Method = openProfile`.
  (`SenderID` must be the Button's ID, NOT the SidebarTabs's ID — the
  fanout is what makes that possible.)
- The other two menu items still show their Add-handler row.

---

## 9. Save → emitted Build() body

**Setup:** save the document. Open the file in a text editor.

**What to check:** the `Build()` method ends with

```go
sidebartabs1.AddTab("Tab 1", Tab1Content)
sidebartabs1.AddSpacer()
sidebartabs1.AddMenuAction("Tab 3", []menus.MenuItem{
    {Label: "Profile", OnClick: openProfile},
    {Label: "Preferences"},
    {Label: "Sign out"},
})
```

- The `AddMenuAction` call carries the menu items inline; the
  Container that owned them in the doc is NOT emitted as a separate
  var declaration (it's purely a designer convenience).
- The wired handler shows up as `OnClick: openProfile` on the first
  item; the unwired items omit `OnClick:` entirely (not `OnClick:
  nil`). If you see `OnClick: nil`, the emitter is writing the
  fallback path instead of the per-item handler.
- An import for `github.com/ricochet2200/glimmer/menus` appears at the top
  of the file — `gowrite` marks `menus` as used when it emits
  `AddMenuAction`.

---

## 10. Re-open → all of the above survives

### garnish-tab-rail-reopened

![garnish-tab-rail-reopened](shots/garnish-tab-rail-reopened.png)


**Setup:** close the project, re-open it from scratch, click the action
tab again.

**What to check:**

- Rail composition matches step 8 (Tab 1 at top, spacer in the middle,
  Action at the bottom).
- Action's Menu items section in the inspector shows the same three
  rows with the same labels.
- Connect's `Tab 3 → Profile · Clicked()` still has the
  `openProfile()` handler row.
- Round-trip is driven by `goread`'s `synthesizeMenuContainer` parsing
  `AddMenuAction`'s slice literal into a Container with Button
  children. Missing rows on reload → goread didn't extract them; a
  `nil` OnClick after reload → handler ident lookup in
  `synthesizeMenuContainer` is broken.

---

## Failure-mode quick reference

| Symptom on canvas / inspector / Connect | First thing to check |
|---|---|
| Spacer slot is blank (no arrow chrome) | `TabView.Layout` propagating `Designer.InDesigner` to `tv.group` — added in this work but easy to revert if `Layout` is rewritten. Verify by inspecting `bg.Designer.InDesigner` in `ButtonGroup.Draw`. |
| `+` button disappears or overlaps a tab | `addButtonRect`'s anchor — should compute `tv.group.Bounds().Bottom() + group.Gap`, not `last button.Bottom()` (nil for a trailing spacer / action). |
| Trailing tab past a spacer/action isn't clickable | `headerButtonIndexAt` iterating `RailLen` (not `Stack().Count()`) — the fix lives in `widgets/canvas_hooks.go`. |
| Inspector blank after clicking action tab | `selectedTabHeader` returning `ok=false`. Check `parseTabHeaderSelID` and that `installTabSelectionHook` calls `selectTabHeader` for every rail entry. |
| Connect tab empty when an action tab is selected | `refreshConnector` is the first hop — must use `canvas.SelectedNode()` (which resolves synthetic IDs), not `Doc().FindByID(synthetic-id)`. |
| Per-item Clicked signals missing in Connect | `SignalConnector.gatherSources` not walking action menu Containers. Verify the source node's `tabKinds` prop is present and walks return Button children. |
| Saved file has no `AddMenuAction` | `gowrite` falling through to the legacy `AddActionTab` path because `node.Children[childIdx].Type != "Container"`. The action's menu Container must live in `parent.Children` at `countNonSpacerBefore(railIdx)`. |
| Menu items disappear on save+reload | `goread.synthesizeMenuContainer` not parsing the items slice literal. The `[]menus.MenuItem{...}` arg in the saved source must be a `*ast.CompositeLit` with one struct-literal element per item. |
