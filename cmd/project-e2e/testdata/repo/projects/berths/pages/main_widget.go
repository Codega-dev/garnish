package pages

import "github.com/ricochet2200/glimmer/core"

// MainWidget is the page. Its Build is in main_widget.glimmer.go.
type MainWidget struct {
	*core.BaseWidget
}

// NewMainWidget makes the page.
func NewMainWidget() *MainWidget {
	mw := &MainWidget{BaseWidget: core.NewBaseWidget("main")}
	mw.Build()
	return mw
}
