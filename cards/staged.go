package cards

import (
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// StageFunc renders one staged node from a scope row: the host is the
// empty container Materialize built for the node, id its widget id, row
// the scope's row (never nil — clearing drops children without calling).
// Stagers build display widgets only; a staged node never edits.
type StageFunc func(host *inputs.Container, id string, row map[string]any)

var stagedNodes = map[string]StageFunc{}

// RegisterStagedNode names a served-doc node type a renderer stages per
// row, like the built-in LiveWidget: pages registers its finding stager
// from init, so the widgets layer never imports page code. Declaring the
// same type twice keeps the first — registration order across init
// functions is not guaranteed, so last-write would be nondeterministic.
func RegisterStagedNode(typeName string, stage StageFunc) {
	if typeName == "" || stage == nil {
		return
	}
	if _, seen := stagedNodes[typeName]; seen {
		return
	}
	stagedNodes[typeName] = stage
}

// stagedHost builds the empty container a staged node fills per row. It
// keeps the layout slot even where no row ever arrives.
func stagedHost(id string) *inputs.Container {
	host := inputs.NewContainer(id)
	host.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))
	return host
}

// boundEvidence is one staged node: the container to fill, the scope that
// owns it, the stager registered for its type, and the row id currently
// staged (so repeat rows never rebuild content the reviewer is reading).
type boundEvidence struct {
	scope  string
	host   *inputs.Container
	stage  StageFunc
	staged string
}

// bindEvidence registers every staged node inside the scope's subtree, so
// arriving rows stage through their registered stager. Hosts resolve
// against the live tree (nil-tolerated: a renamed host simply never
// stages).
func (v *GlimmerView) bindEvidence(scope string) {
	if v.doc == nil {
		return
	}
	sub, ok := findDocNode(v.doc.Root, scope)
	if !ok {
		return
	}
	var walk func(n models.NodeJSON)
	walk = func(n models.NodeJSON) {
		if stage, ok := stagedNodes[n.Type]; ok && stage != nil {
			host, _ := core.FindByID(v, n.ID).(*inputs.Container)
			if host != nil {
				v.evidence = append(v.evidence, boundEvidence{scope: scope, host: host, stage: stage})
			}
		}
		for i := range n.Children {
			walk(n.Children[i])
		}
	}
	walk(sub)
}

// updateEvidence stages the scope's staged nodes from one record row,
// skipping hosts already showing the row — repeat rows never rebuild
// content the reviewer may be reading. A nil row clears every host
// outright.
func (v *GlimmerView) updateEvidence(scope string, row map[string]any) {
	for i := range v.evidence {
		if v.evidence[i].scope != scope {
			continue
		}
		if row == nil {
			for _, ch := range v.evidence[i].host.Children() {
				v.evidence[i].host.RemoveChild(ch)
			}
			v.evidence[i].staged = ""
			continue
		}
		v.stageEvidence(&v.evidence[i], row)
	}
}

// stageEvidence builds the row into one host, unless the host already
// shows this row id. A previous staging is always dropped first, so the
// host never shows two findings for one row.
func (v *GlimmerView) stageEvidence(bound *boundEvidence, row map[string]any) {
	id := databinding.AsString(gqlsource.RecordValue(row, "id"))
	if id != "" && id == bound.staged {
		return
	}
	for _, ch := range bound.host.Children() {
		bound.host.RemoveChild(ch)
	}
	bound.staged = id
	if id == "" {
		id = bound.host.ID()
	}
	bound.stage(bound.host, id, row)
}
