package conformance

// ruleTable is the ordered set of rules RunAll executes: the order of the
// former per-file init registrations (file-name order, then source order).
// Add a new rule here, not from an init (see rules()).
func ruleTable() []Rule {
	return []Rule{
		// cellcompose.go
		Rule{Name: ruleComposedCell, Severity: Advisory, Check: CheckComposedCell},
		// childhost.go
		Rule{Name: ruleChildHost, Severity: Blocking, Check: CheckChildHostContract},
		// colors.go
		Rule{Name: ruleRawColor, Severity: Blocking, Check: CheckRawColors},
		// compose.go
		Rule{Name: ruleCompose, Severity: Advisory, Check: CheckComposeDontRepaint},
		// dnd.go
		Rule{Name: ruleDndContract, Severity: Blocking, Check: CheckDndContract},
		Rule{Name: ruleDndDeadTarget, Severity: Advisory, Check: CheckDndDeadTarget},
		// docinvariant.go
		Rule{Name: ruleDocInvariant, Severity: Blocking, Check: CheckDocInvariants},
		// drawing.go
		Rule{Name: ruleHandDrawing, Severity: Blocking, Check: CheckHandDrawing},
		// geometry.go
		Rule{Name: ruleMagicGeometry, Severity: Blocking, Check: CheckMagicGeometry},
		// gobuiltcells.go
		Rule{Name: ruleGoBuiltCells, Severity: Blocking, RLWeight: 0.10, Check: CheckGoBuiltCells},
		// gofmt.go
		Rule{Name: ruleGofmt, Severity: Blocking, Check: CheckGofmt},
		// handcompose.go
		Rule{Name: ruleHandCompose, Severity: Blocking, Check: CheckHandCompose},
		// iconbutton.go
		Rule{Name: ruleIconButtonContent, Severity: Advisory, Check: CheckIconButtonContent},
		// imports.go
		Rule{Name: ruleLeakyImport, Severity: Blocking, Check: CheckLeakyImports},
		// makector.go
		Rule{Name: ruleMakeConstructor, Severity: Blocking, RLWeight: 0.10, Check: CheckMakeConstructor},
		// namedspacing.go
		Rule{Name: ruleNamedSpacing, Severity: Advisory, RLWeight: 0.0, Check: CheckNamedSpacing},
		// nomethodlookup.go
		Rule{Name: ruleNoMethodLookup, Severity: Blocking, Check: CheckNoReflectMethodLookup},
		// noreflect.go
		Rule{Name: ruleNoReflect, Severity: Blocking, Check: CheckNoRuntimeReflect},
		// overrides.go
		Rule{Name: ruleChildrenDraw, Severity: Blocking, Check: CheckChildrenDrawPairing},
		// rawtype.go
		Rule{Name: ruleRawType, Severity: Advisory, RLWeight: 0.0, Check: CheckRawType},
		// redundant_chrome.go
		Rule{Name: ruleRedundantChrome, Severity: Blocking, Check: CheckRedundantChrome},
		// shaperole.go
		Rule{Name: ruleLiteralShapeRole, Severity: Advisory, Check: CheckLiteralShapeRole},
		// single_active.go
		Rule{Name: ruleSingleActiveSignal, Severity: Blocking, Check: CheckSingleActiveSignal},
		// spacing.go
		Rule{Name: ruleCustomSpacing, Severity: Blocking, Check: CheckCustomSpacing},
		// statelayer.go
		Rule{Name: ruleStateLayer, Severity: Blocking, Check: CheckStateLayerOpacity},
		// tabreinvent.go
		Rule{Name: ruleTabReinvent, Severity: Advisory, Check: CheckTabReinvent},
		// unknownicon.go
		Rule{Name: ruleUnknownIcon, Severity: Blocking, RLWeight: 0.10, Check: CheckUnknownIcon},
		// unknowntoken.go
		Rule{Name: ruleUnknownColorToken, Severity: Blocking, RLWeight: 0.10, Check: CheckUnknownColorToken},
		// unknownvariant.go
		Rule{Name: ruleUnknownVariant, Severity: Blocking, RLWeight: 0.10, Check: CheckUnknownVariant},
		// variants.go
		Rule{Name: ruleVariantTable, Severity: Advisory, Check: CheckVariantStyleField},
		// wireconfig.go
		// Advisory with a shrink-only backlog: existing files carry such calls
		// and are converted over time, so unlisted or grown files block while
		// listed files at or under their count stay advisory.
		Rule{Name: ruleWireConfig, Severity: Advisory, RLWeight: 0.0, Check: CheckWireConfig},
		// suppressions.go
		// Blocking: a directive that names no real rule, or omits the reason,
		// suppresses nothing it can be judged on, and a suppression past its
		// budget is a finding someone chose to hide rather than fix.
		Rule{Name: ruleSuppressionReason, Severity: Blocking, Check: CheckSuppressionReason},
		Rule{Name: ruleIgnoreBudget, Severity: Blocking, Check: CheckIgnoreBudget},
		// wiring.go
		// Advisory: pages legitimately hand-wire what the wire model cannot yet
		// express (multi-statement handlers, non-widget event sources), so this
		// surfaces the population for migration rather than gating CI on it.
		Rule{Name: ruleHandWiring, Severity: Advisory, Check: CheckHandWiring},
		Rule{Name: ruleDeadRecordScope, Severity: Advisory, Check: CheckDeadRecordScope},
		// Advisory: dual ownership is always a bug (one gesture, two handlers),
		// but the rule only fires where it can prove both owners, and existing
		// pages may already carry brackets the fix loop has not burnt down.
		Rule{Name: ruleDualWiring, Severity: Advisory, Check: CheckDualWiring},
	}
}
