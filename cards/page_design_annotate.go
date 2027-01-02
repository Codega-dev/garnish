package cards

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"example.com/garnish/app/pagedesign"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/ticketchat"
	"example.com/garnish/app/viewer"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// This file is the annotation half of the page design view (plan 169):
// strokes over the picked alternative become targeted ticket comments.
// Strokes are resolved to widget ids and stored from day one; the model
// does not act on them in v1 — annotations are human-readable feedback
// and recorded, per the mci page-model contract: a ticket comment with one
// TicketCommentAnchors row beside it (kind, alt, target, stroke, widget_ids),
// settled by the comment's resolution.

// AnnotationScope names what a stroke points at: the whole preview of one
// alternative, or one widget of it. Anchor shape: {kind: preview|widget|board,
// alt, target} where target is the alternative id for preview and the
// widget id for widget.
type AnnotationScope struct {
	Kind   string // "preview" or "widget"
	Alt    string // picked alternative id
	Target string // alternative id (preview) or widget id (widget)
}

// PreviewScope names the whole picked alternative.
func PreviewScope(alt string) AnnotationScope {
	return AnnotationScope{Kind: "preview", Alt: alt, Target: alt}
}

// IsWidget reports whether the scope names one widget.
func (s AnnotationScope) IsWidget() bool { return s.Kind == "widget" }

// anchorMap renders the scope as the anchor's kind, alt and target.
func (s AnnotationScope) anchorMap() map[string]any {
	return map[string]any{"kind": s.Kind, "alt": s.Alt, "target": s.Target}
}

// ScopeForStroke picks the scope for a committed stroke: widget + id when
// exactly one widget is hit, else preview + alternative.
func ScopeForStroke(alt string, widgetIDs []string) AnnotationScope {
	if len(widgetIDs) == 1 {
		return AnnotationScope{Kind: "widget", Alt: alt, Target: widgetIDs[0]}
	}
	return PreviewScope(alt)
}

// AnnotationRecord is one parsed annotation comment: the ticket comment's
// id, author and body plus its anchor (scope, mark, stroke, widget ids) and
// whether the comment's resolution settled it.
type AnnotationRecord struct {
	ID        string
	Author    string
	Body      string
	Scope     AnnotationScope
	Mark      int
	Tool      inputs.OverlayTool
	Points    []inputs.Point
	WidgetIDs []string
	Resolved  bool
	at        attachment
}

// NoteRow is one open note as the Notes tab lists it: the comment id, the
// mark number, the note's text, the board id or alternative id it is on,
// and where it is in words — the board's title for a board note; for a
// page design the widget id for a widget note and "Whole preview" for a
// preview note.
type NoteRow struct {
	ID    string
	Mark  int
	Text  string
	Alt   string
	Where string
}

// annotationToolName renders a stroke tool for the anchor's stroke.
func annotationToolName(t inputs.OverlayTool) string {
	switch t {
	case inputs.ToolArrow:
		return "arrow"
	case inputs.ToolBox:
		return "box"
	default:
		return "pen"
	}
}

// parseAnnotationTool reads a stroke tool name back; unknown reads pen.
func parseAnnotationTool(name string) inputs.OverlayTool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "arrow":
		return inputs.ToolArrow
	case "box":
		return inputs.ToolBox
	default:
		return inputs.ToolPen
	}
}

// AnnotationData renders one annotation's anchor: {scope, mark, stroke
// (tool + normalised points), widget_ids}. The live poster files it as the
// comment's TicketCommentAnchors row.
func AnnotationData(scope AnnotationScope, mark int, tool inputs.OverlayTool, pts []inputs.Point, widgetIDs []string) map[string]any {
	flat := make([][]float64, 0, len(pts))
	for _, p := range pts {
		flat = append(flat, []float64{p.X, p.Y})
	}
	return map[string]any{
		"scope":      scope.anchorMap(),
		"mark":       mark,
		"stroke":     map[string]any{"tool": annotationToolName(tool), "points": flat},
		"widget_ids": append([]string(nil), widgetIDs...),
	}
}

// encodeStroke renders a stroke as the anchor's stroke column: a header
// "<tool>:<mark>;" then an SVG path over the normalised points
// ("M x y L x y ..."), so the column stays a path a viewer can draw.
func encodeStroke(tool string, mark int, points any) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "%s:%d;", tool, mark)
	flat, _ := points.([][]float64)
	for i, p := range flat {
		if len(p) < 2 {
			continue
		}
		op := "L"
		if i == 0 {
			op = "M"
		}
		if i > 0 {
			sb.WriteByte(' ')
		}
		fmt.Fprintf(&sb, "%s %s %s", op, strconv.FormatFloat(p[0], 'f', -1, 64), strconv.FormatFloat(p[1], 'f', -1, 64))
	}
	return sb.String()
}

// decodeStroke reads an anchor's stroke column back into tool, mark and
// points; an unparseable column reads as no stroke.
func decodeStroke(stroke string) (tool inputs.OverlayTool, mark int, pts []inputs.Point) {
	line, _, ok := cutStroke(stroke)
	if !ok {
		return inputs.ToolPen, 0, nil
	}
	head, path, _ := strings.Cut(line, ";")
	name, markText, _ := strings.Cut(head, ":")
	tool = parseAnnotationTool(name)
	mark, _ = strconv.Atoi(strings.TrimSpace(markText))
	f := strings.Fields(path)
	for i := 0; i+2 < len(f); i += 3 {
		x, xerr := strconv.ParseFloat(f[i+1], 64)
		y, yerr := strconv.ParseFloat(f[i+2], 64)
		if xerr != nil || yerr != nil {
			continue
		}
		pts = append(pts, inputs.Point{X: x, Y: y})
	}
	return tool, mark, pts
}

// ParseAnnotations reads the bundle's annotation comments into records from
// their anchors: scope (kind, alt, target, stroke) and widget ids, with the
// comment's resolution deciding Resolved. There are no follow-up comments to
// fold: a settled annotation is the comment itself resolved.
func ParseAnnotations(anns []pagedesign.Annotation) []AnnotationRecord {
	out := make([]AnnotationRecord, 0, len(anns))
	for _, a := range anns {
		var anchor map[string]any
		_ = json.Unmarshal(a.Data, &anchor)
		rec := AnnotationRecord{ID: a.ID, Author: a.Author, Body: a.Body}
		if scope, ok := anchor["scope"].(map[string]any); ok {
			kind, _ := scope["kind"].(string)
			alt, _ := scope["alt"].(string)
			target, _ := scope["target"].(string)
			rec.Scope = AnnotationScope{Kind: kind, Alt: alt, Target: target}
			if strings.TrimSpace(rec.Scope.Kind) == "" {
				rec.Scope.Kind = "preview"
			}
			if stroke, _ := scope["stroke"].(string); stroke != "" {
				rec.Tool, rec.Mark, rec.Points = decodeStroke(stroke)
				_, at, _ := cutStroke(stroke)
				rec.at = parseAttachment(at)
			}
		}
		switch ids := anchor["widget_ids"].(type) {
		case []any:
			for _, v := range ids {
				if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
					rec.WidgetIDs = append(rec.WidgetIDs, strings.TrimSpace(s))
				}
			}
		case string:
			rec.WidgetIDs = strings.Fields(ids)
		}
		if r, _ := anchor["resolution"].(string); strings.EqualFold(r, "resolved") {
			rec.Resolved = true
		}
		out = append(out, rec)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Mark != out[j].Mark {
			return out[i].Mark < out[j].Mark
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// parseAnnotationPoints reads stroke points as [[x y]...] pairs in 0…1.
func parseAnnotationPoints(v any) []inputs.Point {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]inputs.Point, 0, len(list))
	for _, item := range list {
		pair, ok := item.([]any)
		if !ok || len(pair) < 2 {
			continue
		}
		x, xok := pair[0].(float64)
		y, yok := pair[1].(float64)
		if !xok || !yok {
			continue
		}
		out = append(out, inputs.Point{X: x, Y: y})
	}
	return out
}

// AnnotationsForAlt returns the records pointing at one alternative.
func AnnotationsForAlt(anns []AnnotationRecord, alt string) []AnnotationRecord {
	var out []AnnotationRecord
	for _, a := range anns {
		if a.Scope.Alt == alt {
			out = append(out, a)
		}
	}
	return out
}

// StrokesForAlt rebuilds the overlay strokes of one alternative from its
// open stored notes. A settled note (removed, or settled by the round it
// went to) has no mark on the board.
func StrokesForAlt(anns []AnnotationRecord, alt string) []inputs.Stroke {
	var out []inputs.Stroke
	for _, a := range AnnotationsForAlt(anns, alt) {
		if a.Mark <= 0 || len(a.Points) == 0 || a.Resolved {
			continue
		}
		out = append(out, inputs.Stroke{
			Mark:   a.Mark,
			Tool:   a.Tool,
			Points: append([]inputs.Point(nil), a.Points...),
		})
	}
	return out
}

// ResolveStrokeWidgets maps a committed stroke's normalised points through
// the overlay's ContentRect to the live tree's coordinates and collects
// the leaf widget ids under it: for Pen and Arrow the widgets under the
// stroke's points, for Box the widgets inside or crossing the box. The
// ids come back deduplicated in discovery order.
func ResolveStrokeWidgets(tool inputs.OverlayTool, pts []inputs.Point, cr render.Rect, root core.Widget) []string {
	if root == nil || cr.W <= 0 || cr.H <= 0 || len(pts) == 0 {
		return nil
	}
	px := func(p inputs.Point) (int, int) {
		return cr.X + int(p.X*float64(cr.W)), cr.Y + int(p.Y*float64(cr.H))
	}
	var seen []string
	hit := func(id string) {
		if strings.TrimSpace(id) == "" {
			return
		}
		for _, s := range seen {
			if s == id {
				return
			}
		}
		seen = append(seen, id)
	}
	if tool == inputs.ToolBox && len(pts) >= 2 {
		x0, y0 := px(pts[0])
		x1, y1 := px(pts[len(pts)-1])
		box := render.Rect{X: min(x0, x1), Y: min(y0, y1), W: absInt(x1 - x0), H: absInt(y1 - y0)}
		for _, id := range leavesInBox(root, box) {
			hit(id)
		}
		return seen
	}
	for _, p := range pts {
		x, y := px(p)
		for _, id := range leavesAtPoint(root, x, y) {
			hit(id)
		}
	}
	return seen
}

// absInt is the integer absolute value for box corners.
func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// isAnnotationLeaf reports the widgets strokes resolve to: visible widgets
// with no children of their own — the anatomy node ids the alternative's
// source carries into construction ids.
func isAnnotationLeaf(w core.Widget) bool {
	if w == nil || w.Base() == nil || !w.Base().IsVisible() {
		return false
	}
	return len(w.Children()) == 0
}

// leavesAtPoint collects every leaf covering one live-tree point.
func leavesAtPoint(w core.Widget, x, y int) []string {
	if w == nil || w.Base() == nil || !w.Base().IsVisible() {
		return nil
	}
	b := w.Bounds()
	if x < b.X || y < b.Y || x >= b.X+b.W || y >= b.Y+b.H {
		return nil
	}
	if isAnnotationLeaf(w) {
		return []string{w.ID()}
	}
	var out []string
	for _, c := range w.Children() {
		out = append(out, leavesAtPoint(c, x, y)...)
	}
	return out
}

// leavesInBox collects every leaf whose bounds intersect the box.
func leavesInBox(w core.Widget, box render.Rect) []string {
	if w == nil || w.Base() == nil || !w.Base().IsVisible() {
		return nil
	}
	if isAnnotationLeaf(w) {
		b := w.Bounds()
		if b.X < box.X+box.W && box.X < b.X+b.W && b.Y < box.Y+box.H && box.Y < b.Y+b.H {
			return []string{w.ID()}
		}
		return nil
	}
	var out []string
	for _, c := range w.Children() {
		out = append(out, leavesInBox(c, box)...)
	}
	return out
}

// isReviewState reports whether the design is still in review: the
// DrawOverlay takes input (variant Overlay) only then, and paints the
// same strokes without input (variant ReadOnly) in every later state.
// Page designs arrive through SetTicket with the Designs state name
// ("review"); an empty state (a bundle with no state row yet) reads as
// review so annotations keep working before the first state lands.
func isReviewState(state string) bool {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "", "review", "in-review", "in review", "in_review":
		return true
	default:
		return false
	}
}

// AnnotationPoster is the ticket-comment path annotations write through.
// The live poster below posts through the same createTicketComments
// mutation the ticket thread uses, files the anchor beside it, and updates
// and resolves through updateTicketComments; tests substitute a fake.
type AnnotationPoster interface {
	// PostAnnotation writes one comment with body and its anchor (the
	// AnnotationData shape), returning the comment's id.
	PostAnnotation(ctx context.Context, ticketID, body string, anchor map[string]any) (string, error)
	// UpdateAnnotation replaces commentID's body: a stored note edited.
	UpdateAnnotation(ctx context.Context, commentID, body string) error
	// ResolveAnnotation settles commentID by setting its resolution.
	ResolveAnnotation(ctx context.Context, commentID string) error
}

// liveAnnotationPoster posts annotation comments through the shared
// ticketComments mutation, files one TicketCommentAnchors row for each, and
// resolves one by updating the comment's resolution.
type liveAnnotationPoster struct{}

func (liveAnnotationPoster) PostAnnotation(ctx context.Context, ticketID, body string, anchor map[string]any) (string, error) {
	client := gql.ClientFromAppSettings()
	groupID, err := ticketchat.ResolveGroupID(ctx, client)
	if err != nil {
		return "", err
	}
	authorID, err := resolveAnnotationAuthor(ctx, client)
	if err != nil {
		return "", err
	}
	raw, err := client.Execute(ctx,
		`mutation($in: TicketCommentsCreateInput!){ createTicketComments(input:$in){ id } }`,
		map[string]any{"in": map[string]any{
			"groupId":  groupID,
			"ticketId": ticketID,
			"authorId": authorID,
			"body":     body,
		}})
	if err != nil {
		return "", fmt.Errorf("post annotation: %w", err)
	}
	var resp struct {
		Create struct {
			ID string `json:"id"`
		} `json:"createTicketComments"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", fmt.Errorf("decode createTicketComments: %w", err)
	}
	id := strings.TrimSpace(resp.Create.ID)
	if id == "" {
		return "", fmt.Errorf("createTicketComments returned no id")
	}
	_, err = client.Execute(ctx,
		`mutation($in: TicketCommentAnchorsCreateInput!){ createTicketCommentAnchors(input:$in){ id } }`,
		map[string]any{"in": anchorInput(groupID, id, anchor)})
	if err != nil {
		return "", fmt.Errorf("anchor annotation: %w", err)
	}
	return id, nil
}

// anchorInput renders an AnnotationData anchor as the TicketCommentAnchors
// create input: kind, alt, target, the encoded stroke and the space-separated
// widget ids.
func anchorInput(groupID, commentID string, anchor map[string]any) map[string]any {
	scope, _ := anchor["scope"].(map[string]any)
	kind, _ := scope["kind"].(string)
	alt, _ := scope["alt"].(string)
	target, _ := scope["target"].(string)
	mark, _ := anchor["mark"].(int)
	in := map[string]any{
		"groupId":   groupID,
		"commentId": commentID,
		"kind":      kind,
		"alt":       alt,
		"target":    target,
	}
	if stroke, ok := anchor["stroke"].(map[string]any); ok {
		tool, _ := stroke["tool"].(string)
		at, _ := stroke["at"].(attachment)
		in["stroke"] = encodeStroke(tool, mark, stroke["points"]) + at.String()
	}
	if ids, _ := anchor["widget_ids"].([]string); len(ids) > 0 {
		in["widgetIds"] = strings.Join(ids, " ")
	}
	return in
}

func (liveAnnotationPoster) ResolveAnnotation(ctx context.Context, commentID string) error {
	_, err := gql.ClientFromAppSettings().Execute(ctx,
		`mutation($id: ID!, $in: TicketCommentsUpdateInput!){ updateTicketComments(id:$id, input:$in){ id } }`,
		map[string]any{"id": commentID, "in": map[string]any{"resolution": "resolved"}})
	if err != nil {
		return fmt.Errorf("resolve annotation: %w", err)
	}
	return nil
}

func (liveAnnotationPoster) UpdateAnnotation(ctx context.Context, commentID, body string) error {
	_, err := gql.ClientFromAppSettings().Execute(ctx,
		`mutation($id: ID!, $in: TicketCommentsUpdateInput!){ updateTicketComments(id:$id, input:$in){ id } }`,
		map[string]any{"id": commentID, "in": map[string]any{"body": body}})
	if err != nil {
		return fmt.Errorf("update annotation: %w", err)
	}
	return nil
}

// resolveAnnotationAuthor returns the signed-in viewer's user id an
// annotation posts as (app/viewer's one `{ viewer { id } }` lookup — never
// another user's id). A key with no viewer surfaces viewer.ErrNoViewer
// rather than substituting someone.
func resolveAnnotationAuthor(ctx context.Context, exec ticketchat.Executor) (string, error) {
	return viewer.ID(ctx, exec)
}

// ---- annotator wiring (shared by the page and board design views) ----

// annotationCallContext bounds one note call.
func annotationCallContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 60*time.Second)
}

// mountOverlayLocked re-parents the draw overlay into the live host after
// a clear dropped it. The overlay and its note are static children of the
// live host since the conversion (declared in Build, never removed), so
// there is nothing to re-parent; the method stays for callers.
func (v *annotator) mountOverlayLocked() {
	if v.overlay == nil || v.liveHost == nil {
		return
	}
}

// restoreOverlayStrokesLocked rebuilds the overlay's strokes for the
// picked board or alternative: its open stored notes (less those being
// removed) plus its marks not stored yet.
func (v *annotator) restoreOverlayStrokesLocked() {
	if v.overlay != nil {
		v.overlay.SetStrokes(v.overlayStrokesLocked())
	}
}

func (v *annotator) overlayStrokesLocked() []inputs.Stroke {
	places, cr := v.placesLocked(), v.overlay.ContentRect()
	var strokes []inputs.Stroke
	add := func(s inputs.Stroke, at attachment) {
		if pts, ok := at.place(s.Points, cr, places); ok {
			s.Points = pts
			strokes = append(strokes, s)
		}
	}
	for _, s := range StrokesForAlt(v.annotations, v.picked) {
		rec := v.recordByMarkLocked(s.Mark)
		switch {
		case rec == nil:
			add(s, attachment{})
		case !v.removing[rec.ID]:
			add(s, rec.at)
		}
	}
	for _, p := range v.strokes {
		if p.scope.Alt == v.picked {
			add(p.stroke, p.at)
		}
	}
	return strokes
}

// recordByMarkLocked returns the open record with mark on the picked board
// or alternative, removing or not.
func (v *annotator) recordByMarkLocked(mark int) *AnnotationRecord {
	for i := range v.annotations {
		r := &v.annotations[i]
		if r.Mark == mark && r.Scope.Alt == v.picked && !r.Resolved {
			return r
		}
	}
	return nil
}

// applyToolGroup maps the tool group selection onto the overlay tool: Pen,
// Arrow, Box, Erase. A cleared selection (-1, or anything outside the four
// tools) falls back to Select, which selects marks and passes everything
// else to the content child.
func (v *annotator) applyToolGroup(idx int) {
	v.mu.Lock()
	defer v.mu.Unlock()
	tool := inputs.ToolSelect
	switch idx {
	case 0:
		tool = inputs.ToolPen
	case 1:
		tool = inputs.ToolArrow
	case 2:
		tool = inputs.ToolBox
	case 3:
		tool = inputs.ToolErase
	}
	if v.overlay != nil {
		v.overlay.SetTool(tool)
	}
}

// onStrokeCommitted stores a drawn mark at once, with no text and no note
// box: it is resolved to widget ids and a scope (widget + id when exactly
// one widget is hit, else the whole preview or board) and posted. A click
// on the mark afterwards opens the box to write its note. Outside review
// or while a round runs no mark is taken.
func (v *annotator) onStrokeCommitted(s inputs.Stroke) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.has || v.overlay == nil {
		return
	}
	v.closeNoteLocked(true)
	if !v.noteEditableLocked() {
		v.restoreOverlayStrokesLocked()
		return
	}
	if v.pendingIndexLocked(s.Mark) >= 0 || v.recordByMarkLocked(s.Mark) != nil {
		s.Mark = v.nextMarkLocked() // the overlay does not know the marks that do not show
	}
	ids := v.strokeWidgets(s.Tool, s.Points)
	at := attach(s, v.overlay.ContentRect(), v.placesLocked())
	v.strokes = append(v.strokes, pendingStroke{stroke: s, widgetIDs: ids, scope: v.strokeScope(ids), at: at})
	v.restoreOverlayStrokesLocked()
	v.postNoteLocked(&openNote{mark: s.Mark, fresh: true, ticket: v.ticketID}, "")
}

// onMarkSelected opens the note box on a clicked mark: a stored note
// shows its text. Selections the annotator makes itself are muted.
func (v *annotator) onMarkSelected(n int) {
	if v.selecting {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.has || n == 0 {
		return
	}
	if !v.openNoteLocked(n) {
		v.selectMarkLocked(0)
	}
}

// onStrokeErased is the Erase tool: an unsaved mark is discarded, a stored
// note's mark is removed the way Remove removes it, and a mark whose save
// is in flight comes back.
func (v *annotator) onStrokeErased(s inputs.Stroke) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.has {
		return
	}
	if v.note != nil && v.note.mark == s.Mark {
		v.hideNoteLocked()
	} else {
		v.closeNoteLocked(true)
	}
	if !v.noteEditableLocked() {
		v.restoreOverlayStrokesLocked()
		return
	}
	if i := v.pendingIndexLocked(s.Mark); i >= 0 {
		if !v.strokes[i].posting {
			v.discardPendingLocked(s.Mark)
			return
		}
		v.restoreOverlayStrokesLocked()
		return
	}
	if rec := v.openRecordLocked(s.Mark); rec != nil {
		delete(v.drafts, s.Mark)
		v.removeLocked(rec.ID)
		return
	}
	v.restoreOverlayStrokesLocked()
}

// CommitStroke draws a mark with the next number and runs the drawn-mark
// path, so the note box opens on it. The overlay's pointer path calls
// onStrokeCommitted directly; this is the programmatic seam tests drive.
// It returns the mark, 0 when no mark is taken. UI goroutine only.
func (v *annotator) CommitStroke(tool inputs.OverlayTool, pts []inputs.Point) int {
	v.mu.Lock()
	ov := v.overlay
	if !v.has || ov == nil || !v.noteEditableLocked() {
		v.mu.Unlock()
		return 0
	}
	mark := v.nextMarkLocked()
	s := inputs.Stroke{Mark: mark, Tool: tool, Points: append([]inputs.Point(nil), pts...)}
	ov.SetStrokes(append(ov.Strokes(), s))
	v.mu.Unlock()
	v.onStrokeCommitted(s)
	return mark
}

// EraseMark is the Erase tool on mark, the seam tests drive: the overlay
// drops the stroke and the erased-stroke path runs.
func (v *annotator) EraseMark(mark int) {
	v.mu.Lock()
	ov := v.overlay
	if ov == nil {
		v.mu.Unlock()
		return
	}
	var gone *inputs.Stroke
	var kept []inputs.Stroke
	for _, s := range ov.Strokes() {
		if s.Mark == mark {
			s := s
			gone = &s
			continue
		}
		kept = append(kept, s)
	}
	if gone == nil {
		v.mu.Unlock()
		return
	}
	ov.SetStrokes(kept)
	v.mu.Unlock()
	v.onStrokeErased(*gone)
}

// nextMarkLocked assigns the next mark: the maximum mark anywhere (stored
// comments, overlay strokes, staged strokes) plus one.
func (v *annotator) nextMarkLocked() int {
	m := 0
	for _, a := range v.annotations {
		if a.Mark > m {
			m = a.Mark
		}
	}
	if v.overlay != nil {
		for _, s := range v.overlay.Strokes() {
			if s.Mark > m {
				m = s.Mark
			}
		}
	}
	for _, p := range v.strokes {
		if p.stroke.Mark > m {
			m = p.stroke.Mark
		}
	}
	return m + 1
}

// Annotations returns a copy of the parsed annotation records.
func (v *annotator) Annotations() []AnnotationRecord {
	v.mu.Lock()
	defer v.mu.Unlock()
	return append([]AnnotationRecord(nil), v.annotations...)
}

// Overlay exposes the draw overlay for variant and tool assertions.
func (v *annotator) Overlay() *inputs.DrawOverlay { return v.overlay }

// ResolveAnnotation settles a stored note by setting its comment's
// resolution — what Remove and the Erase tool do: the mark comes off the
// board at once and returns if the call fails.
func (v *annotator) ResolveAnnotation(id string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.has || !v.noteEditableLocked() {
		return
	}
	for _, a := range v.annotations {
		if a.ID == id && !a.Resolved && !v.removing[id] {
			if v.note != nil && v.note.recID == id {
				v.hideNoteLocked()
			}
			delete(v.drafts, a.Mark)
			v.removeLocked(id)
			return
		}
	}
}
