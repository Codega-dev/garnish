package servedpage

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/token"
	"strconv"
	"strings"
)

// Bindings is the data half of a page. Its JSON is what app/views reads too, which
// knows nothing of Title and Lists and leaves them.
type Bindings struct {
	// Title is what the host calls the page: a dialog's title, an entry of a menu. A
	// parameter of the host stands in it as {name}.
	Title string
	// Width is how wide a host shows the page at most, by the names of glimmer's dialogs
	// ("sm", "md", "lg"), "" for what it does with others.
	Width   string
	Lists   []List
	Records []Record
	Slots   []Slot
	Wires   []Wire
	// Stack are containers with their parts side by side, which are one below the other in
	// a page as narrow as a phone's.
	Stack []string
}

// List fills Target, a Tree, a ComboBox, a chart of points or with Card a container, from
// Handler, which gets Args and the window that is asked for: "offset", "limit", and "parent" for the rows below one. "zone" is the
// name of the person's time zone, such as "Europe/Paris", for the times in rows, and "" when it is not known. It answers an Answer.
type List struct {
	Target  string
	Handler string
	Args    []Arg
	// SelectFirst selects the first row as soon as there is one and none is selected. In a
	// ComboBox it picks the first option.
	SelectFirst bool
	// Card is the widget in Target, a container, that is made for every row. A container
	// without one shows no rows: such a list is there for the columns of its answer. What is bound to a widget in the card is bound in each of them:
	// there a Column without a Widget is the card's row's. A card stays, with what the
	// person did to it, for as long as its row is listed and moves past no other, also while
	// the list cannot be read.
	Card string
	// Lazy asks only once what Target lies in is shown, such as the details of a card.
	Lazy bool
	// On are the channels after whose messages the list is asked again: see
	// Options.Subscribe.
	On []string
	// Column has the rows be those in a column of the card's row that the list lies in, and
	// not a handler's.
	Column string
	// Of is another list, a chart of points, and has the rows be those selected in it.
	Of string
	// First is how many rows show at first, and More how many the command "more" adds each
	// time, as many as First for none. Without First a Tree reads on as the person scrolls,
	// and cards are all made.
	First, More int
	// Needs are the arguments without which there is nothing to ask for: while one is
	// empty or false the list is empty.
	Needs []string
	// Follow has the list be asked again when one of its Args is another than before.
	Follow bool
}

// Record shows columns in widgets: of the last answer that List got, by the id of its
// Target, or without a List of the row the host sets (View.SetRow). A list that could
// not be read has the one column "error". Beside them there are "asking" and "answered"
// (waiting.go), and "left" (List.First). List may be a wire's Answer too.
//
// Selected has it show the row selected in List instead: the columns of its record, and
// its "key", "label" and "detail". Without a selection the columns are empty. In a card of
// List they are those of the card's row.
type Record struct {
	Target   string // the widget that Fields are in
	List     string
	Selected bool
	Table    string // app/views' own: such a record is not shown here
	Fields   []Field
}

// Field shows Column in Property of Target: a name of glimmer's catalog ("Visible",
// "Enabled"), or "" for what the widget is there to show, such as a label's text. Once
// sets it the first time only: after that it is the person's.
type Field struct {
	Target   string
	Column   string
	Property string
	Once     bool
}

// Slot is a container that the host fills with a part of its own, which no page can
// declare: Name says which, and Args what it is about. It is filled again when those
// change.
type Slot struct {
	Target string
	Name   string
	Args   []Arg
}

// Wire runs Command when Signal happens on SenderID, with Confirm once the person agreed.
type Wire struct {
	SenderID string
	Signal   string
	Command  string
	Args     []Arg
	Confirm  *Confirm
	// Answer names what a handler answers to the command, for the List of a Record and of
	// an argument.
	Answer string
	// Then runs one after another once the handler has answered, in place of asking all
	// lists again. An error ends it. An Arg takes from the answer with Answer.
	Then Steps
	// Wait is for how many milliseconds nothing more may have come before it runs, for a
	// field that somebody types in: see typed.go.
	Wait int
	// Menu is what the person chooses from, in place of a Command.
	Menu []Choice
}

// Confirm is the question before a command. Body comes from where an argument may.
type Confirm struct {
	Title string
	Body  Arg
	OK    string
}

// Arg is one argument of a call: Name, and one place its value comes from. Without a
// name it is known by its position, "0" being the first.
type Arg struct {
	Name    string
	Value   any    // a constant; app/views reads text only
	Param   string // of the host: Options.Params
	Widget  string // the Output of a widget, by the catalog's name ("checked", "value"; of a Tree "selectedRow", "checked", "unchecked")
	Output  string // or a property, for a widget that declares no such output
	List    string // the Column of a list's last answer, beside its rows
	Answer  string // the column of the handler's answer, in the Args of a Then
	File    string // the endings of a file that the person is asked for (file.go), such as ".csv .txt"
	FromKey bool   // the row's key
	Column  string // the row's column; with a Tree as Widget, of the row selected there
}

// parseBindings reads the file's Bindings constant. A file without one has none.
func parseBindings(f *ast.File) (Bindings, error) {
	var b Bindings
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		for _, spec := range gd.Specs {
			vs := spec.(*ast.ValueSpec)
			for i, name := range vs.Names {
				if !strings.HasSuffix(name.Name, "Bindings") || i >= len(vs.Values) {
					continue
				}
				lit, ok := vs.Values[i].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				text, err := strconv.Unquote(lit.Value)
				if err == nil && strings.TrimSpace(text) != "" {
					err = json.Unmarshal([]byte(text), &b)
				}
				if err != nil {
					return Bindings{}, fmt.Errorf("%s: %w", name.Name, err)
				}
				return b, nil
			}
		}
	}
	return b, nil
}
