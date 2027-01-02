package servedpage

import (
	"go/parser"
	"strings"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
)

// Construct makes a widget as a page does that gives its constructor the id alone.
func Construct(name, id string) core.Widget {
	b := builder{page: &page{root: core.NewBaseWidget("root"), made: map[string]catalog.Widget{}, declared: map[string]bool{}, names: map[string]string{}, words: NewVocabulary(name)}}
	e, _ := parser.ParseExpr("inputs.New" + name + "(\"" + id + "\")")
	return b.construct(e)
}

// ConstructorFields has constructorFields by the name of the widget.
func ConstructorFields() map[string][]string {
	out := map[string][]string{}
	for name, fields := range constructorFields {
		out[strings.TrimPrefix(name, "inputs.New")] = fields
	}
	return out
}
