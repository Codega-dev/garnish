package pagecheck

import (
	"go/parser"
	"go/token"
	"os"

	"example.com/garnish/app/models"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
)

// panelBuilders maps a bind panel Build receiver type name to its
// constructor, built with a zero cards.BindEnv.
var panelBuilders = map[string]func() core.Widget{
	"BindFilterPanel":      func() core.Widget { return cards.NewBindFilterPanel(cards.BindEnv{}) },
	"BindSourcePanel":      func() core.Widget { return cards.NewBindSourcePanel(cards.BindEnv{}) },
	"BoardBindPanel":       func() core.Widget { return cards.NewBoardBindPanel(cards.BindEnv{}) },
	"BoardMovesPanel":      func() core.Widget { return cards.NewBoardMovesPanel(cards.BindEnv{}) },
	"ButtonGroupBindPanel": func() core.Widget { return cards.NewButtonGroupBindPanel(cards.BindEnv{}) },
	"ChartBindPanel":       func() core.Widget { return cards.NewChartBindPanel(cards.BindEnv{}) },
	"ConditionFieldsPanel": func() core.Widget { return cards.NewConditionFieldsPanel(cards.BindEnv{}) },
	"ContainerBindPanel":   func() core.Widget { return cards.NewContainerBindPanel(cards.BindEnv{}) },
	"DiagramBindPanel":     func() core.Widget { return cards.NewDiagramBindPanel(cards.BindEnv{}) },
	"GraphBindPanel":       func() core.Widget { return cards.NewGraphBindPanel(cards.BindEnv{}) },
	"NotificationsBindPanel": func() core.Widget {
		return cards.NewNotificationsBindPanel(cards.BindEnv{})
	},
	"StepperStepsPanel":    func() core.Widget { return cards.NewStepperStepsPanel(cards.BindEnv{}) },
	"TimelineBindPanel":    func() core.Widget { return cards.NewTimelineBindPanel(cards.BindEnv{}) },
	"ToolbarContentPanel":  func() core.Widget { return cards.NewToolbarContentPanel(cards.BindEnv{}) },
	"ToolbarSectionsPanel": func() core.Widget { return cards.NewToolbarSectionsPanel(cards.BindEnv{}) },
}

// idCardBuilders maps card Build receivers whose constructor takes an id (so
// the generated projectwidgets dispatch cannot call it) to a builder that
// instantiates one with the conformance fixture id.
var idCardBuilders = map[string]func() core.Widget{
	"FontCard": func() core.Widget { return cards.NewFontCard("fontCard") },
}

// liveBuilderForFile maps a cards .glimmer.go file to its registered project
// widget constructor: the file's sole Build receiver type
// (models.OwnBuildReceiver) must be a key of projectwidgets.Builders. A file
// whose receiver is ambiguous or unregistered (bind panels and other cards
// with no builder entry) is not live-checked.
func liveBuilderForFile(path string) (string, func() core.Widget, bool) {
	src, err := os.ReadFile(path)
	if err != nil {
		return "", nil, false
	}
	file, err := parser.ParseFile(token.NewFileSet(), path, src, parser.SkipObjectResolution)
	if err != nil {
		return "", nil, false
	}
	recv := models.OwnBuildReceiver(file)
	if recv == "" {
		return "", nil, false
	}
	build, ok := projectwidgets.Builders[recv]
	if ok {
		return recv, build, ok
	}
	build, ok = idCardBuilders[recv]
	if ok {
		return recv, build, ok
	}
	build, ok = panelBuilders[recv]
	return recv, build, ok
}
