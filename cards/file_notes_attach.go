package cards

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// A note on a file is about a widget. The page around that widget changes, and so does
// the size it is shown at, so the note's mark goes where the widget goes.
//
// **invariant:** a note's Points are never changed: they stay as they were drawn, and
// attachment.place works out from them where the mark is now.

// NodePlace is where one node of the file's document is on the canvas. Shown is false for
// one in a dialog or a tab that is not open.
type NodePlace struct {
	ID    string
	Rect  render.Rect
	Shown bool
}

// attachment is the node that a note is about and where that node was when the note was
// drawn, in 0…1 of the surface like the note's points. The zero value is no node.
type attachment struct {
	ID         string
	X, Y, W, H float64
}

// String is the attachment as it follows the stroke in the anchor's column.
func (a attachment) String() string {
	if a.ID == "" {
		return ""
	}
	return fmt.Sprintf(";%.5f %.5f %.5f %.5f %s", a.X, a.Y, a.W, a.H, a.ID)
}

// cutStroke parts the anchor's stroke column into the stroke and the attachment behind it.
// ok is false for a column without a path.
func cutStroke(column string) (line, at string, ok bool) {
	p := strings.SplitN(column, ";", 3)
	if len(p) < 2 {
		return column, "", false
	}
	if len(p) == 3 {
		at = p[2]
	}
	return p[0] + ";" + p[1], at, true
}

// parseAttachment reads what comes behind a stroke; anything else is no node.
func parseAttachment(text string) attachment {
	f := strings.SplitN(strings.TrimSpace(text), " ", 5)
	if len(f) != 5 {
		return attachment{}
	}
	var n [4]float64
	for i := range n {
		v, err := strconv.ParseFloat(f[i], 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return attachment{}
		}
		n[i] = v
	}
	if n[2] <= 0 || n[3] <= 0 {
		return attachment{}
	}
	return attachment{ID: f[4], X: n[0], Y: n[1], W: n[2], H: n[3]}
}

// attach finds the node that a stroke means: an arrow or a dot the smallest at its tip,
// and a box or a pen line the one whose rectangle is most like its own. cr is the surface.
func attach(s inputs.Stroke, cr render.Rect, places []NodePlace) attachment {
	if len(s.Points) == 0 || cr.W <= 0 || cr.H <= 0 {
		return attachment{}
	}
	x0, y0, x1, y1 := s.Points[0].X, s.Points[0].Y, s.Points[0].X, s.Points[0].Y
	for _, p := range s.Points {
		x0, x1, y0, y1 = min(x0, p.X), max(x1, p.X), min(y0, p.Y), max(y1, p.Y)
	}
	tip := s.Points[len(s.Points)-1]
	best, most := attachment{}, 0.0
	for _, pl := range places {
		if !pl.Shown || pl.Rect.W <= 0 || pl.Rect.H <= 0 {
			continue
		}
		a := onSurface(pl, cr)
		like := 0.0
		if s.Tool == inputs.ToolArrow || x0 == x1 || y0 == y1 {
			if tip.X >= a.X && tip.X <= a.X+a.W && tip.Y >= a.Y && tip.Y <= a.Y+a.H {
				like = 1 / (a.W * a.H)
			}
		} else {
			both := max(0, min(x1, a.X+a.W)-max(x0, a.X)) * max(0, min(y1, a.Y+a.H)-max(y0, a.Y))
			if both > 0 {
				like = both / ((x1-x0)*(y1-y0) + a.W*a.H - both)
			}
		}
		if like > most {
			best, most = a, like
		}
	}
	return best
}

func onSurface(pl NodePlace, cr render.Rect) attachment {
	w, h := float64(cr.W), float64(cr.H)
	return attachment{
		ID: pl.ID, X: float64(pl.Rect.X-cr.X) / w, Y: float64(pl.Rect.Y-cr.Y) / h,
		W: float64(pl.Rect.W) / w, H: float64(pl.Rect.H) / h,
	}
}

// place gives the points where they are now that the node is somewhere else. ok is false
// while the node does not show. A node that is gone leaves them where they were drawn.
func (a attachment) place(pts []inputs.Point, cr render.Rect, places []NodePlace) (_ []inputs.Point, ok bool) {
	if a.ID == "" || cr.W <= 0 || cr.H <= 0 {
		return pts, true
	}
	for _, pl := range places {
		if pl.ID != a.ID {
			continue
		}
		if !pl.Shown || pl.Rect.W <= 0 || pl.Rect.H <= 0 {
			return nil, false
		}
		now := onSurface(pl, cr)
		out := make([]inputs.Point, len(pts))
		for i, p := range pts {
			out[i] = inputs.Point{X: now.X + (p.X-a.X)*now.W/a.W, Y: now.Y + (p.Y-a.Y)*now.H/a.H}
		}
		return out, true
	}
	return pts, true
}

// SetPlaces installs where the file's nodes are. UI thread only.
func (fn *FileNotes) SetPlaces(places func() []NodePlace) {
	fn.mu.Lock()
	defer fn.mu.Unlock()
	fn.places = places
}

// NoteNode is the id of the node that the open note with mark is about, "" for none.
func (fn *FileNotes) NoteNode(mark int) string {
	fn.mu.Lock()
	defer fn.mu.Unlock()
	if r := fn.openRecordLocked(mark); r != nil {
		return r.at.ID
	}
	return ""
}

// placesLocked are the file's nodes, nil when no note can follow one.
func (a *annotator) placesLocked() []NodePlace {
	if a.places == nil || a.overlay == nil {
		return nil
	}
	return a.places()
}

// followNodesLocked moves the marks whose nodes moved since they were last put on the
// overlay. It runs every frame.
func (a *annotator) followNodesLocked() {
	if a.places == nil || a.overlay == nil || len(a.annotations)+len(a.strokes) == 0 {
		return
	}
	if now := a.overlayStrokesLocked(); !sameStrokes(now, a.overlay.Strokes()) {
		a.overlay.SetStrokes(now)
	}
}

func sameStrokes(a, b []inputs.Stroke) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Mark != b[i].Mark || a[i].Tool != b[i].Tool || len(a[i].Points) != len(b[i].Points) {
			return false
		}
		for j, p := range a[i].Points {
			if p != b[i].Points[j] {
				return false
			}
		}
	}
	return true
}
