package cards

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// BoardMovesPanel is a Kanban's Actions step ("Moves") in the binding dialog:
// what a card drop does — nothing (local permute), a write of the lane-key
// field back to the table, a call to one of the page's methods, or no moves
// at all (drags disabled). Carved out of the board wizard's Actions step. The
// page-method picker, hand-built there, is designed here.
//
// **invariant:** a function-backed source offers local moves and no moves —
// it has no row update to persist through, so the other kinds would never
// work.
// **invariant:** the method picker shows only for a method move (a method
// control on a local move would be a dead affordance), and leaving the method
// kind clears the stored method.
type BoardMovesPanel struct {
	*core.BaseWidget

	env BindEnv
	ds  *models.Dataset

	movesCombo  *inputs.ComboBox
	methodCombo *inputs.ComboBox
	movesNote   *inputs.Label

	// seeding suppresses the combos' change events while SetDataset mirrors
	// the dataset onto them.
	seeding bool

	changed core.Publisher[BindChange]
}

// boardMoveOptions lists the moves combo entries in order: local permute,
// table save, page-method call, no moves. "No moves" is appended so the
// existing indices keep their meaning.
var boardMoveOptions = []string{"Local only", "Save to table", "Call page method", "No moves"}

// boardMoveFuncOptions lists the moves combo entries over a function-backed
// source: local permute or no moves.
var boardMoveFuncOptions = []string{"Local only", "No moves"}

// NewBoardMovesPanel builds the panel over env. Not nullary: a panel needs the
// host's services, so it is mounted by the binding dialog rather than dropped
// from the palette.
func NewBoardMovesPanel(env BindEnv) *BoardMovesPanel {
	p := &BoardMovesPanel{BaseWidget: core.NewBaseWidget("board-moves-panel"), env: env}
	p.Build()
	p.movesCombo, _ = core.FindByID(p, "BoardMoves").(*inputs.ComboBox)
	p.methodCombo, _ = core.FindByID(p, "BoardMoveMethod").(*inputs.ComboBox)
	p.movesNote, _ = core.FindByID(p, "MovesNote").(*inputs.Label)
	if p.movesCombo != nil {
		p.movesCombo.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			if !p.seeding {
				p.ApplyMoves(ev.Index)
			}
		})
	}
	if p.methodCombo != nil {
		p.methodCombo.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			if !p.seeding {
				p.ApplyMethod(ev.Value)
			}
		})
	}
	return p
}

// SubscribeChanged registers fn for every edit; returns an unsubscribe.
func (p *BoardMovesPanel) SubscribeChanged(fn func(BindChange)) func() {
	return p.changed.Subscribe(fn)
}

// SetDataset mirrors the move kind onto the moves combo, plus the method
// picker when the kind calls one.
func (p *BoardMovesPanel) SetDataset(ds *models.Dataset) {
	p.ds = ds
	if p.movesCombo == nil {
		return
	}
	p.seeding = true
	defer func() { p.seeding = false }()
	funcSrc := ds != nil && ds.SourceFunc != nil
	if funcSrc {
		p.movesCombo.SetOptions(boardMoveFuncOptions)
	} else {
		p.movesCombo.SetOptions(boardMoveOptions)
	}
	sel := 0
	if spec := boardSpec(ds); spec != nil {
		switch spec.Move {
		case models.BoardMoveSave:
			if !funcSrc {
				sel = 1
			}
		case models.BoardMoveMethod:
			if !funcSrc {
				sel = 2
			}
		case models.BoardMoveNone:
			if funcSrc {
				sel = 1
			} else {
				sel = 3
			}
		}
	}
	p.movesCombo.Selected = sel
	p.rebuildMethod(ds, sel == 2)
	switch {
	case ds == nil:
		setLabel(p.movesNote, "Pick a data source first.")
	case funcSrc && sel == 1:
		setLabel(p.movesNote, "Cards cannot be dragged — the board disables its drop targets.")
	case funcSrc:
		setLabel(p.movesNote, "Function sources keep moves local — drops permute immediately with nothing to persist through.")
	case sel == 1:
		setLabel(p.movesNote, "Drops write the lane-key field back through an update. A denied write never echoes, so the card stays put.")
	case sel == 2:
		setLabel(p.movesNote, "Drops call the page method with the card key and the new lane key, which owns persistence itself.")
	case sel == 3:
		setLabel(p.movesNote, "Cards cannot be dragged — the board disables its drop targets and installs no move source.")
	default:
		setLabel(p.movesNote, "Drops permute immediately with no persistence.")
	}
}

// rebuildMethod fills the method picker for a method move: the host's page
// methods, keeping the stored pick.
func (p *BoardMovesPanel) rebuildMethod(ds *models.Dataset, show bool) {
	if p.methodCombo == nil {
		return
	}
	p.methodCombo.SetVisible(show)
	if !show {
		return
	}
	current := ""
	if spec := boardSpec(ds); spec != nil {
		current = spec.MoveMethod
	}
	methods := p.env.methods()
	if current != "" && indexOf(methods, current) < 0 {
		methods = append([]string{current}, methods...)
	}
	p.methodCombo.SetOptions(methods)
	p.methodCombo.SetValue(current)
}

// ApplyMoves stores the moves pick. "No moves" is index 3 over a table
// source and index 1 over a function source. Leaving the method kind clears
// the stored method — a non-method move must not keep a stale method behind.
func (p *BoardMovesPanel) ApplyMoves(idx int) {
	ds := p.env.dataset(p.ds)
	if ds == nil {
		return
	}
	if ds.Board == nil {
		ds.Board = &models.BoardSpec{}
	}
	funcSrc := ds.SourceFunc != nil
	move := models.BoardMoveLocal
	if !funcSrc {
		switch idx {
		case 1:
			move = models.BoardMoveSave
		case 2:
			move = models.BoardMoveMethod
		case 3:
			move = models.BoardMoveNone
		}
	} else if idx == 1 {
		move = models.BoardMoveNone
	}
	ds.Board.Move = move
	if move != models.BoardMoveMethod {
		ds.Board.MoveMethod = ""
	}
	p.changed.Publish(BindChange{Structural: true})
}

// ApplyMethod stores the method a method move calls.
func (p *BoardMovesPanel) ApplyMethod(method string) {
	ds := p.env.dataset(p.ds)
	if ds == nil || ds.Board == nil || ds.Board.Move != models.BoardMoveMethod {
		return
	}
	ds.Board.MoveMethod = method
	p.changed.Publish(BindChange{Structural: true})
}

// MovesCombo is the move-kind picker, for hosts that assert its options.
func (p *BoardMovesPanel) MovesCombo() *inputs.ComboBox { return p.movesCombo }
