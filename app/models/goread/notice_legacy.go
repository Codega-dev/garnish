package goread

import (
	"go/ast"
	"go/token"
	"strconv"
	"strings"

	"example.com/garnish/app/models"
	"example.com/garnish/app/sourcetrip"
)

// legacyNoticeKind identifies which retired notice widget a builder's
// constructor named — Alert, AlertGroup or Snackbar, all folded into
// NotificationList/Notice. handleDefine sets this (and remaps the
// constructor to NewNotificationList) when it sees one of the three
// retired names; the materialise pass in decodeBuild routes a non-zero
// legacyKind through migrateLegacyNotice instead of the generic
// appendParse, since the retired types carry no catalog entry — and so no
// widgetschema — to parse setters against any more.
type legacyNoticeKind int

const (
	legacyNone legacyNoticeKind = iota
	legacyAlert
	legacyAlertGroup
	legacySnackbar
)

// migrateLegacyNotice materialises a legacyKind builder. Returns the node's
// id and props, plus a synthetic Notice child NodeJSON when the builder
// needs one of its own (a standalone Alert or a Snackbar, neither of which
// declared any children in the legacy source) — nil when the builder's
// children already exist as ordinary document nodes (AlertGroup, and a
// legacyGrouped Alert which IS the Notice, not a NotificationList wrapping
// one).
func migrateLegacyNotice(b *nodeBuilder) (string, map[string]interface{}, *models.NodeJSON, error) {
	id, err := legacyCtorID(b.call)
	if err != nil {
		return "", nil, nil, err
	}
	switch b.legacyKind {
	case legacyAlert:
		noticeProps := legacyAlertNoticeProps(b)
		tone, surface := legacyAlertToneAndSurface(b)
		noticeProps["Severity"] = "Notice" + tone
		if b.legacyGrouped {
			// AddAlert'd into an AlertGroup (now the parent
			// NotificationList): this builder materialises as the bare
			// Notice child itself. The surface part folds away — Surface
			// is list-level now (every Stack/Toasts item inherits it), so
			// a grouped member's own surface choice has nowhere to land;
			// the group's own migration (legacyAlertGroup below) picks
			// one Surface for the whole list.
			return id, noticeProps, nil, nil
		}
		listProps := map[string]interface{}{"ListLayout": "NotificationListLayoutStack"}
		if surface != "Standard" {
			listProps["Surface"] = "Notice" + surface
		}
		if open, ok := legacyBoolSetter(b.setters, "Open"); ok {
			listProps["Open"] = open
		}
		noticeID := id + "_notice"
		return id, listProps, &models.NodeJSON{Type: "Notice", ID: noticeID, Props: noticeProps}, nil

	case legacyAlertGroup:
		// Surface was per-Alert before (each member picked its own
		// tone+surface); the list only has one Surface for every member,
		// so collapse to the NoticeStandard default rather than guess
		// from a member that may not agree with its siblings. Severity
		// stays per-item: each grouped Alert keeps its own tone on its
		// migrated Notice (see the legacyGrouped branch above).
		props := map[string]interface{}{"ListLayout": "NotificationListLayoutStack"}
		if v, ok := legacyIntSetter(b.setters, "MaxVisible"); ok {
			props["MaxVisible"] = v
		}
		if v, ok := legacyBoolSetter(b.setters, "Expanded"); ok {
			props["Expanded"] = v
		}
		if v, ok := legacyIntSetter(b.setters, "GapMult"); ok {
			props["GapMult"] = v
		}
		return id, props, nil, nil

	case legacySnackbar:
		noticeProps := map[string]interface{}{}
		if len(b.call.Args) > 1 {
			if s, err := wireStringLit(b.call.Args[1]); err == nil {
				noticeProps["Body"] = s
			}
		}
		if s, ok := legacyStringSetter(b.setters, "Message"); ok {
			noticeProps["Body"] = s
		}
		if s, ok := legacyStringSetter(b.setters, "ActionLabel"); ok {
			noticeProps["ActionLabel"] = s
		}
		// SnackbarStandard (the dark inverse bar, the zero value) maps to
		// NoticeInverse; SnackbarLight maps to NoticeStandard. Both mirror
		// the Toasts/Toasts Light built-in variants exactly.
		listProps := map[string]interface{}{"ListLayout": "NotificationListLayoutToasts", "Surface": "NoticeInverse"}
		if v, ok := legacySelSetter(b.setters, "Variant"); ok && v == "SnackbarLight" {
			listProps["Surface"] = "NoticeStandard"
		}
		if v, ok := legacySelSetter(b.setters, "Anchor"); ok {
			if a, ok := legacySnackbarAnchor(v); ok {
				listProps["Anchor"] = a
			}
		}
		if n, ok := legacyIntSetter(b.setters, "AutoHideDuration"); ok {
			listProps["AutoHideDuration"] = n
		}
		if v, ok := legacyBoolSetter(b.setters, "Open"); ok {
			listProps["Open"] = v
		}
		noticeID := id + "_notice"
		return id, listProps, &models.NodeJSON{Type: "Notice", ID: noticeID, Props: noticeProps}, nil
	}
	return id, map[string]interface{}{}, nil, nil
}

// legacyAlertNoticeProps extracts the plain data fields a legacy Alert
// (grouped or standalone) carries onto its migrated Notice: Title, Body
// (ctor positional arg, overridden by a later explicit assign — the
// pre-existing Avatar-label-style capture), Icon, ActionLabel and
// Dismissible (from ShowCloseButton). Severity is computed separately by
// legacyAlertToneAndSurface since it also has to fold the retired surface
// selectors together with it.
func legacyAlertNoticeProps(b *nodeBuilder) map[string]interface{} {
	props := map[string]interface{}{}
	// NewAlert(id, body) or the pre-removal NewAlert(id, severity, body):
	// the message is the last positional arg either way.
	idx := 1
	if len(b.call.Args) > 2 {
		idx = 2
	}
	if len(b.call.Args) > idx {
		if s, err := wireStringLit(b.call.Args[idx]); err == nil {
			props["Body"] = s
		}
	}
	if s, ok := legacyStringSetter(b.setters, "Title"); ok {
		props["Title"] = s
	}
	if s, ok := legacyStringSetter(b.setters, "Body"); ok {
		props["Body"] = s
	}
	if s, ok := legacyStringSetter(b.setters, "Icon"); ok {
		props["Icon"] = s
	}
	if s, ok := legacyStringSetter(b.setters, "ActionLabel"); ok {
		props["ActionLabel"] = s
	}
	if v, ok := legacyBoolSetter(b.setters, "ShowCloseButton"); ok {
		props["Dismissible"] = v
	}
	return props
}

// legacyBareVariantNames are the retired Alert surface names a saved
// design may carry as a VariantName setter (captured from
// catalog.ApplyVariant(al, "Alert", …)) — the pre-unification built-ins.
// Mirrors sourcetrip.alertLegacyVariantNames.
var legacyBareVariantNames = map[string]bool{"Standard": true, "Outlined": true, "Filled": true}

// legacyAlertToneAndSurface folds a legacy Alert's tone + surface sources
// into one (tone, surface) pair — the same precedence
// sourcetrip.migrateAlertToneVariant applies to an already-parsed props
// map, run instead over the builder's raw ctor args and setters:
//   - the 3-arg pre-removal NewAlert(id, severity, body) ctor's middle arg
//     (a Severity const or a raw iota ordinal) seeds the tone;
//   - a `Severity = …` assign overrides it;
//   - a `Variant = …` assign (the retired surface enum) selects the
//     surface;
//   - a VariantName setter (from catalog.ApplyVariant) wins outright: a
//     retired bare name ("Standard"/"Outlined"/"Filled") is a surface
//     selector layered with Severity same as above, while anything else
//     is already the unified "<Tone>[ <Surface>]" form and is split and
//     returned immediately, ignoring Severity/Variant.
//
// Defaults to ("Info", "Standard") — Alert's own constructor defaults.
func legacyAlertToneAndSurface(b *nodeBuilder) (tone, surface string) {
	tone, surface = "Info", "Standard"
	if len(b.call.Args) > 2 {
		if name := legacySelName(b.call.Args[1]); name != "" {
			if t, ok := legacyToneFromConst(name); ok {
				tone = t
			}
		} else if n, ok := legacyIntLit(b.call.Args[1]); ok {
			if t, ok := legacyToneFromOrdinal(n); ok {
				tone = t
			}
		}
	}
	for _, s := range b.setters {
		if !s.IsAssign || len(s.Args) != 1 {
			continue
		}
		switch s.Name {
		case "Severity":
			if name := legacySelName(s.Args[0]); name != "" {
				if t, ok := legacyToneFromConst(name); ok {
					tone = t
				}
			}
		case "Variant":
			if name := legacySelName(s.Args[0]); name != "" {
				if sf, ok := legacySurfaceFromConst(name); ok {
					surface = sf
				}
			}
		case "VariantName":
			v, ok := legacyBasicStringLit(s.Args[0])
			if !ok {
				continue
			}
			if legacyBareVariantNames[v] {
				surface = v
				continue
			}
			// Already the unified form ("Warning", "Error Filled", …):
			// wins outright, same as migrateAlertToneVariant.
			parts := strings.SplitN(v, " ", 2)
			tone = parts[0]
			if len(parts) == 2 {
				surface = parts[1]
			} else {
				surface = "Standard"
			}
			return tone, surface
		}
	}
	return tone, surface
}

// legacyToneFromConst maps a retired AlertTone const name ("AlertWarning",
// tolerating the bare "Warning") to the unified tone name.
func legacyToneFromConst(name string) (string, bool) {
	switch strings.TrimPrefix(name, "Alert") {
	case "Success":
		return "Success", true
	case "Info":
		return "Info", true
	case "Warning":
		return "Warning", true
	case "Error":
		return "Error", true
	}
	return "", false
}

// legacyToneFromOrdinal maps a pre-removal AlertSeverity iota ordinal
// (Success=0, Info=1, Warning=2, Error=3) to the unified tone name, for
// the oldest NewAlert(id, 0, "") positional form.
func legacyToneFromOrdinal(n int) (string, bool) {
	switch n {
	case 0:
		return "Success", true
	case 1:
		return "Info", true
	case 2:
		return "Warning", true
	case 3:
		return "Error", true
	}
	return "", false
}

// legacySurfaceFromConst maps a retired AlertVariant const name
// ("AlertFilled", tolerating the bare "Filled") to the unified surface
// name.
func legacySurfaceFromConst(name string) (string, bool) {
	switch strings.TrimPrefix(name, "Alert") {
	case "Standard":
		return "Standard", true
	case "Filled":
		return "Filled", true
	case "Outlined":
		return "Outlined", true
	}
	return "", false
}

// legacySnackbarAnchor maps a retired SnackbarAnchor const name
// ("SnackbarBottomLeft") to the matching NoticeAnchor const name
// ("NoticeAnchorBottomLeft") — the two enums name the same six positions.
func legacySnackbarAnchor(name string) (string, bool) {
	suffix := strings.TrimPrefix(name, "Snackbar")
	switch suffix {
	case "BottomCenter", "BottomLeft", "BottomRight", "TopCenter", "TopLeft", "TopRight":
		return "NoticeAnchor" + suffix, true
	}
	return "", false
}

// legacyCtorID extracts the first constructor argument (every retired
// notice widget's id) as a string.
func legacyCtorID(call *ast.CallExpr) (string, error) {
	if call == nil || len(call.Args) == 0 {
		return "", strconv.ErrSyntax
	}
	return wireStringLit(call.Args[0])
}

// legacyStringSetter returns the string value of the last `name = "…"`
// assign in setters, if any.
func legacyStringSetter(setters []sourcetrip.SetterCall, name string) (string, bool) {
	val, found := "", false
	for _, s := range setters {
		if !s.IsAssign || s.Name != name || len(s.Args) != 1 {
			continue
		}
		if v, err := wireStringLit(s.Args[0]); err == nil {
			val, found = v, true
		}
	}
	return val, found
}

// legacyBoolSetter returns the bool value of the last `name = true/false`
// assign in setters, if any.
func legacyBoolSetter(setters []sourcetrip.SetterCall, name string) (bool, bool) {
	val, found := false, false
	for _, s := range setters {
		if !s.IsAssign || s.Name != name || len(s.Args) != 1 {
			continue
		}
		if v, ok := legacyBoolLit(s.Args[0]); ok {
			val, found = v, true
		}
	}
	return val, found
}

// legacyIntSetter returns the int value of the last `name = N` assign in
// setters, if any.
func legacyIntSetter(setters []sourcetrip.SetterCall, name string) (int, bool) {
	val, found := 0, false
	for _, s := range setters {
		if !s.IsAssign || s.Name != name || len(s.Args) != 1 {
			continue
		}
		if v, ok := legacyIntLit(s.Args[0]); ok {
			val, found = v, true
		}
	}
	return val, found
}

// legacySelSetter returns the bare selector name (e.g. "SnackbarLight")
// of the last `name = pkg.Const` assign in setters, if any.
func legacySelSetter(setters []sourcetrip.SetterCall, name string) (string, bool) {
	val, found := "", false
	for _, s := range setters {
		if !s.IsAssign || s.Name != name || len(s.Args) != 1 {
			continue
		}
		if v := legacySelName(s.Args[0]); v != "" {
			val, found = v, true
		}
	}
	return val, found
}

// legacySelName returns a constant's bare name: the selector's identifier
// ("AlertWarning" from `inputs.AlertWarning`), or the identifier itself when
// the constant is spelled unqualified, as it is inside glimmer's own package
// (`SelectableSizeSmall` in package inputs). It returns "" for any other
// shape.
func legacySelName(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.SelectorExpr:
		return e.Sel.Name
	case *ast.Ident:
		return e.Name
	}
	return ""
}

// legacyBoolLit decodes a bare `true`/`false` identifier.
func legacyBoolLit(e ast.Expr) (bool, bool) {
	id, ok := e.(*ast.Ident)
	if !ok {
		return false, false
	}
	switch id.Name {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	return false, false
}

// legacyIntLit decodes an int literal, optionally negated.
func legacyIntLit(e ast.Expr) (int, bool) {
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.SUB {
		n, ok := legacyIntLit(u.X)
		return -n, ok
	}
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.INT {
		return 0, false
	}
	n, err := strconv.Atoi(lit.Value)
	if err != nil {
		return 0, false
	}
	return n, true
}

// legacyBasicStringLit decodes a plain string literal (not a selector or
// identifier) — used for the VariantName setter, whose value is always a
// string even though Severity/Variant are selectors.
func legacyBasicStringLit(e ast.Expr) (string, bool) {
	s, err := wireStringLit(e)
	if err != nil {
		return "", false
	}
	return s, true
}
