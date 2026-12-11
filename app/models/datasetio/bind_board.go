package datasetio

import (
	"fmt"
	"strconv"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
)

// kanbanRegistryKey is the Go type a lane-grouped board dataset target must
// resolve to — Kanban.SetSource(inputs.KanbanSource) is the only lanes-flow
// seam glimmer ships.
const kanbanRegistryKey = "*inputs.Kanban"

// IsBoardTarget reports whether ds is a lane-grouped board query driving a
// Kanban rather than any rows/series sink.
func IsBoardTarget(ds models.Dataset, reg *catalog.Registry, nodeType func(string) string) bool {
	if !ds.IsBoard() {
		return false
	}
	e := reg.Get(nodeType(ds.Target))
	return e != nil && e.RegistryKey() == kanbanRegistryKey
}

// emitBoardBinding renders the wiring for a Kanban whose cards come from a
// query: the source projects the spec's slot fields, a KanbanAdapter turns
// each row's Record into a card, and SetSource binds it. Lanes arrive as a
// static literal (authored in the Lanes step — lanes are states, not rows),
// as does the slot mapping. Moves persist through a KanbanSaver over the
// board's own query source when the spec asks; otherwise drops permute
// locally. The board pumps the adapter off its own Update each frame.
func emitBoardBinding(ds models.Dataset, bc BindContext, srcVar, targetVar, dsVar, appear, watch string) (string, error) {
	if ds.Board.ColumnField == "" {
		return "", fmt.Errorf("databinding bind: board %q has no lane-key field — pick one in the Cards step", ds.Target)
	}
	if ds.Board.TitleField == "" {
		return "", fmt.Errorf("databinding bind: board %q has no title field — pick one in the Cards step", ds.Target)
	}
	// A function-backed board projects the function's rows through the same
	// mapping and lanes. It has no query source to persist through, so moves
	// stay local — the wizard only offers save on table sources, and a
	// hand-authored persist flag here is refused rather than silently dropped.
	if ds.SourceFunc != nil {
		if ds.Board.Move == models.BoardMoveSave {
			return "", fmt.Errorf("databinding bind: board %q is function-backed and cannot persist moves — pick local moves", ds.Target)
		}
		fn := ds.SourceFunc.Name + "()"
		if ds.SourceFunc.Recv != "" {
			recv := bc.RecvVar
			if recv == "" {
				recv = "recv"
			}
			fn = recv + "." + fn
		}
		return emitBoardFuncBinding(ds, targetVar, fn), nil
	}
	fields := ds.Board.BoardFields()
	quoted := make([]string, len(fields))
	for i, f := range fields {
		quoted[i] = strconv.Quote(f)
	}
	mapVar := strings.TrimSuffix(srcVar, "Src") + "Mapping"
	adapterVar := strings.TrimSuffix(srcVar, "Src") + "Cards"
	var b strings.Builder
	fmt.Fprintf(&b, "\t%s := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), %s, gqlsource.FieldsFromNames([]string{%s}))\n",
		srcVar, dsVar, strings.Join(quoted, ", "))
	fmt.Fprintf(&b, "\t%s.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })\n", srcVar)
	fmt.Fprintf(&b, "\t%s.SetAuthFailFn(authstate.Fail)\n", srcVar)
	fmt.Fprintf(&b, "\t%s := %s\n", mapVar, emitCardMappingValue(*ds.Board))
	fmt.Fprintf(&b, "\t%s.SetCardMapping(%s)\n", targetVar, mapVar)
	fmt.Fprintf(&b, "\t%s.SetColumns(%s)\n", targetVar, emitBoardLanesValue(ds.BoardLanes))
	fmt.Fprintf(&b, "\t%s := gqlsource.NewKanbanAdapter(%s, %s)\n", adapterVar, srcVar, mapVar)
	fmt.Fprintf(&b, "\t%s.SetSource(%s)\n", targetVar, adapterVar)
	switch ds.Board.Move {
	case models.BoardMoveSave:
		fmt.Fprintf(&b, "\t%s.SetMoveSource(gqlsource.KanbanSaver{Field: %s, Update: %s.Update})\n",
			targetVar, strconv.Quote(ds.Board.ColumnField), srcVar)
	case models.BoardMoveMethod:
		if ds.Board.MoveMethod == "" {
			return "", fmt.Errorf("databinding bind: board %q names a method move without a method — pick one in the Moves step", ds.Target)
		}
		recv := bc.RecvVar
		if recv == "" {
			recv = "recv"
		}
		fmt.Fprintf(&b, "\t%s.SetMoveSource(gqlsource.KanbanMethodMove{Call: %s.%s})\n",
			targetVar, recv, ds.Board.MoveMethod)
	case models.BoardMoveNone:
		fmt.Fprintf(&b, "\t%s.SetMovable(false)\n", targetVar)
	}
	fmt.Fprintf(&b, "\t%s.OnUpdate = %s.Poll\n", targetVar, adapterVar)
	b.WriteString(appear)
	b.WriteString(watch)
	return b.String(), nil
}

// emitBoardFuncBinding renders a function-backed board source: the target's
// cards come from calling the chosen Go function (recv.Name() for a page
// method, Name() for a package function), projected through the same mapping
// and lanes as a table board. There is no query source, so no saver, no
// Watch, and no appear wiring — the function owns its own state and the
// board pumps the adapter's Poll each frame from its Update.
func emitBoardFuncBinding(ds models.Dataset, targetVar, fn string) string {
	base := catalog.VarName(ds.Target)
	mapVar := base + "Mapping"
	adapterVar := base + "Cards"
	var b strings.Builder
	fmt.Fprintf(&b, "\t%s := %s\n", mapVar, emitCardMappingValue(*ds.Board))
	fmt.Fprintf(&b, "\t%s.SetCardMapping(%s)\n", targetVar, mapVar)
	fmt.Fprintf(&b, "\t%s.SetColumns(%s)\n", targetVar, emitBoardLanesValue(ds.BoardLanes))
	fmt.Fprintf(&b, "\t%s := gqlsource.NewKanbanAdapter(%s, %s)\n", adapterVar, fn, mapVar)
	fmt.Fprintf(&b, "\t%s.SetSource(%s)\n", targetVar, adapterVar)
	if ds.Board.Move == models.BoardMoveNone {
		fmt.Fprintf(&b, "\t%s.SetMovable(false)\n", targetVar)
	}
	fmt.Fprintf(&b, "\t%s.OnUpdate = %s.Poll\n", targetVar, adapterVar)
	return b.String()
}

// emitCardMappingValue renders an inputs.KanbanCardMapping literal — the
// shape SetCardMapping takes and the adapter projects through.
func emitCardMappingValue(s models.BoardSpec) string {
	return fmt.Sprintf("inputs.KanbanCardMapping{TitleField: %s, BadgeField: %s, LabelsField: %s, AssigneesField: %s, ColumnField: %s}",
		strconv.Quote(s.TitleField), strconv.Quote(s.BadgeField),
		strconv.Quote(s.LabelsField), strconv.Quote(s.AssigneesField), strconv.Quote(s.ColumnField))
}

// emitBoardLanesValue renders a []inputs.KanbanColumn literal for SetColumns.
func emitBoardLanesValue(lanes []models.BoardLane) string {
	parts := make([]string, len(lanes))
	for i, l := range lanes {
		part := fmt.Sprintf("{Key: %s, Title: %s", strconv.Quote(l.Key), strconv.Quote(l.Title))
		if l.WipLimit > 0 {
			part += fmt.Sprintf(", WipLimit: %d", l.WipLimit)
		}
		parts[i] = part + "}"
	}
	return "[]inputs.KanbanColumn{" + strings.Join(parts, ", ") + "}"
}

// boardSpecLiteral renders a `&models.BoardSpec{…}` value — the shape the
// dataset var carries. Empty slots are omitted; the parser tolerates their
// absence.
func boardSpecLiteral(s models.BoardSpec) string {
	var f []string
	add := func(name, v string) {
		if v != "" {
			f = append(f, fmt.Sprintf("%s: %s", name, strconv.Quote(v)))
		}
	}
	add("TitleField", s.TitleField)
	add("BadgeField", s.BadgeField)
	add("LabelsField", s.LabelsField)
	add("AssigneesField", s.AssigneesField)
	add("ColumnField", s.ColumnField)
	if s.Move != "" && s.Move != models.BoardMoveLocal {
		f = append(f, fmt.Sprintf("Move: %s", strconv.Quote(string(s.Move))))
	}
	add("MoveMethod", s.MoveMethod)
	return "models.BoardSpec{" + strings.Join(f, ", ") + "}"
}

// emitBoardLaneValue renders one `models.BoardLane{…}` element literal.
func emitBoardLaneValue(l models.BoardLane) string {
	part := fmt.Sprintf("{Key: %s, Title: %s", strconv.Quote(l.Key), strconv.Quote(l.Title))
	if l.WipLimit > 0 {
		part += fmt.Sprintf(", WipLimit: %d", l.WipLimit)
	}
	return part + "}"
}
