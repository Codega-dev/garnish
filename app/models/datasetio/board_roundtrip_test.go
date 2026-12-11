package datasetio

import (
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/models"
)

// A board dataset must survive the dataset-var round trip: emit the var,
// parse it back, and get the same spec and lanes. A configured board that
// loses its mapping on save is the failure this guards.
func TestEmitParse_BoardDatasetRoundTrip(t *testing.T) {
	want := models.Dataset{
		Name:   "bugsBoard",
		Target: "board",
		Board: &models.BoardSpec{
			TitleField:  "title",
			BadgeField:  "priority",
			LabelsField: "tags",
			ColumnField: "state",
			Move:        models.BoardMoveSave,
		},
		BoardLanes: []models.BoardLane{
			{Key: "todo", Title: "To Do"},
			{Key: "doing", Title: "Doing", WipLimit: 3},
			{Key: "done", Title: "Done"},
		},
	}
	got, err := Parse("roundtrip.go", []byte("package p\n\n"+Emit(want)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("parsed %d datasets, want 1", len(got))
	}
	if !reflect.DeepEqual(got[0].Board, want.Board) {
		t.Errorf("Board = %#v, want %#v", got[0].Board, want.Board)
	}
	if !reflect.DeepEqual(got[0].BoardLanes, want.BoardLanes) {
		t.Errorf("BoardLanes = %#v, want %#v", got[0].BoardLanes, want.BoardLanes)
	}
}

// TestEmitBoardBinding asserts the board wiring: a rows source projecting
// the slot fields, the mapping + lanes literals, the card adapter, and the
// move saver exactly when the spec persists moves.
func TestEmitBoardBinding(t *testing.T) {
	ds := models.Dataset{
		Name:   "bugsBoard",
		Target: "board",
		Board: &models.BoardSpec{
			TitleField:  "title",
			ColumnField: "state",
			Move:        models.BoardMoveSave,
		},
		BoardLanes: []models.BoardLane{
			{Key: "todo", Title: "To Do"},
			{Key: "doing", Title: "Doing", WipLimit: 3},
		},
	}
	out, err := emitBoardBinding(ds, BindContext{}, "boardSrc", "board", "BugsBoardDataset", "", "")
	if err != nil {
		t.Fatalf("emitBoardBinding: %v", err)
	}
	for _, want := range []string{
		`gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), BugsBoardDataset, gqlsource.FieldsFromNames([]string{"title", "state"}))`,
		`inputs.KanbanCardMapping{TitleField: "title", BadgeField: "", LabelsField: "", AssigneesField: "", ColumnField: "state"}`,
		`board.SetCardMapping(`,
		`board.SetColumns([]inputs.KanbanColumn{{Key: "todo", Title: "To Do"}, {Key: "doing", Title: "Doing", WipLimit: 3}})`,
		`gqlsource.NewKanbanAdapter(boardSrc,`,
		`board.SetSource(`,
		`board.SetMoveSource(gqlsource.KanbanSaver{Field: "state", Update: boardSrc.Update})`,
		`board.OnUpdate = `,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("emitted binding is missing %q\n--- got ---\n%s", want, out)
		}
	}
}

// TestEmitParse_BoardMethodMoveRoundTrip pins the method move: kind plus
// method survive the round trip, and the pre-method PersistMoves flag still
// parses (as a save) so older boards keep loading.
func TestEmitParse_BoardMethodMoveRoundTrip(t *testing.T) {
	want := models.Dataset{
		Name:   "bugsBoard",
		Target: "board",
		Board: &models.BoardSpec{
			TitleField: "title", ColumnField: "state",
			Move: models.BoardMoveMethod, MoveMethod: "OnCardMoved",
		},
	}
	got, err := Parse("roundtrip.go", []byte("package p\n\n"+Emit(want)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("parsed %d datasets, want 1", len(got))
	}
	if got[0].Board.Move != models.BoardMoveMethod || got[0].Board.MoveMethod != "OnCardMoved" {
		t.Errorf("Board = %#v, want method/OnCardMoved", got[0].Board)
	}

	legacy, err := Parse("legacy.go", []byte("package p\n\nvar b = models.Dataset{Name: \"b\", Board: &models.BoardSpec{PersistMoves: true}}\n"))
	if err != nil {
		t.Fatalf("Parse legacy: %v", err)
	}
	if len(legacy) != 1 || legacy[0].Board.Move != models.BoardMoveSave {
		t.Errorf("legacy PersistMoves should read as a save, got %#v", legacy[0].Board)
	}
}

// TestEmitBoardMethodMoveBinding asserts a method move installs the method
// adapter, and a method move without a method is refused.
func TestEmitBoardMethodMoveBinding(t *testing.T) {
	ds := models.Dataset{
		Name: "bugsBoard", Target: "board",
		Board: &models.BoardSpec{TitleField: "title", ColumnField: "state",
			Move: models.BoardMoveMethod, MoveMethod: "OnCardMoved"},
	}
	out, err := emitBoardBinding(ds, BindContext{RecvVar: "p"}, "boardSrc", "board", "BugsBoardDataset", "", "")
	if err != nil {
		t.Fatalf("emitBoardBinding: %v", err)
	}
	if !strings.Contains(out, "board.SetMoveSource(gqlsource.KanbanMethodMove{Call: p.OnCardMoved})") {
		t.Errorf("method move should install the method adapter\n--- got ---\n%s", out)
	}

	ds.Board.MoveMethod = ""
	if _, err := emitBoardBinding(ds, BindContext{}, "s", "b", "B", "", ""); err == nil {
		t.Error("a method move without a method must be refused")
	}
}

// TestEmitBoardBindingLocalMoves asserts a board that doesn't persist moves
// installs no move source: drops permute locally.
func TestEmitBoardBindingLocalMoves(t *testing.T) {
	ds := models.Dataset{
		Name:   "bugsBoard",
		Target: "board",
		Board:  &models.BoardSpec{TitleField: "title", ColumnField: "state"},
	}
	out, err := emitBoardBinding(ds, BindContext{}, "boardSrc", "board", "BugsBoardDataset", "", "")
	if err != nil {
		t.Fatalf("emitBoardBinding: %v", err)
	}
	if strings.Contains(out, "SetMoveSource") {
		t.Errorf("local-moves board must not install a move source\n--- got ---\n%s", out)
	}
}

// TestEmitBoardBindingRejectsIncompleteDatasets asserts the emitter refuses
// a board with no lane-key or title field rather than emitting a board that
// renders nothing.
func TestEmitBoardBindingRejectsIncompleteDatasets(t *testing.T) {
	noLane := models.Dataset{Name: "b", Target: "board",
		Board: &models.BoardSpec{TitleField: "title"}}
	if _, err := emitBoardBinding(noLane, BindContext{}, "s", "b", "B", "", ""); err == nil {
		t.Error("board without ColumnField must be rejected")
	}
	noTitle := models.Dataset{Name: "b", Target: "board",
		Board: &models.BoardSpec{ColumnField: "state"}}
	if _, err := emitBoardBinding(noTitle, BindContext{}, "s", "b", "B", "", ""); err == nil {
		t.Error("board without TitleField must be rejected")
	}
}

// TestEmitBoardFuncBinding asserts a function-backed board projects the
// function's rows through the same mapping and lanes, with no saver — there
// is no query source to persist through.
func TestEmitBoardFuncBinding(t *testing.T) {
	ds := models.Dataset{
		Name:   "bugsBoard",
		Target: "board",
		Board:  &models.BoardSpec{TitleField: "title", ColumnField: "state"},
		BoardLanes: []models.BoardLane{
			{Key: "todo", Title: "To Do"},
		},
		SourceFunc: &models.FuncSource{Name: "BoardRows"},
	}
	out, err := emitBoardBinding(ds, BindContext{RecvVar: "p"}, "boardSrc", "board", "BugsBoardDataset", "", "")
	if err != nil {
		t.Fatalf("emitBoardBinding: %v", err)
	}
	for _, want := range []string{
		`inputs.KanbanCardMapping{TitleField: "title"`,
		`board.SetColumns([]inputs.KanbanColumn{{Key: "todo", Title: "To Do"}})`,
		`gqlsource.NewKanbanAdapter(BoardRows(), boardMapping)`,
		`board.SetSource(`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("emitted binding is missing %q\n--- got ---\n%s", want, out)
		}
	}
	if strings.Contains(out, "SetMoveSource") {
		t.Errorf("function-backed board must not install a move source\n--- got ---\n%s", out)
	}
}

// TestEmitBoardFuncBindingRejectsPersistMoves asserts a function-backed board
// that persists moves is refused rather than silently emitting local moves.
func TestEmitBoardFuncBindingRejectsPersistMoves(t *testing.T) {
	ds := models.Dataset{
		Name:       "bugsBoard",
		Target:     "board",
		Board:      &models.BoardSpec{TitleField: "title", ColumnField: "state", Move: models.BoardMoveSave},
		SourceFunc: &models.FuncSource{Name: "BoardRows"},
	}
	if _, err := emitBoardBinding(ds, BindContext{}, "s", "b", "B", "", ""); err == nil {
		t.Error("function-backed board with save moves must be rejected")
	}
}

// TestEmitParse_BoardNoMovesRoundTrip pins the no-moves kind: it emits
// SetMovable(false) with no move source and survives the round trip.
func TestEmitParse_BoardNoMovesRoundTrip(t *testing.T) {
	want := models.Dataset{
		Name:   "bugsBoard",
		Target: "board",
		Board: &models.BoardSpec{
			TitleField: "title", ColumnField: "state",
			Move: models.BoardMoveNone,
		},
		BoardLanes: []models.BoardLane{
			{Key: "todo", Title: "To Do"},
		},
	}
	got, err := Parse("roundtrip.go", []byte("package p\n\n"+Emit(want)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("parsed %d datasets, want 1", len(got))
	}
	if got[0].Board.Move != models.BoardMoveNone {
		t.Errorf("Board = %#v, want none", got[0].Board)
	}
	out, err := emitBoardBinding(want, BindContext{}, "boardSrc", "board", "BugsBoardDataset", "", "")
	if err != nil {
		t.Fatalf("emitBoardBinding: %v", err)
	}
	if !strings.Contains(out, "board.SetMovable(false)") {
		t.Errorf("no-moves board must disable drags\n--- got ---\n%s", out)
	}
	if strings.Contains(out, "SetMoveSource") {
		t.Errorf("no-moves board must not install a move source\n--- got ---\n%s", out)
	}
}
