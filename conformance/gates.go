package conformance

// Gate is one repository-wide gate the conformance suite runs besides the
// per-rule checks: a test that holds a tree-wide invariant or sweeps the real
// repository. Every gate is listed in the "## Gate index" section of
// docs/kb/conformance/rules.md under its plain name; TestRulesDocListsEveryGate
// compares that index with Gates() so a registered gate cannot be left out of
// the docs and a doc row cannot name an unregistered gate.
type Gate struct {
	Name string // plain name in the Gate index (e.g. "advisory ratchet")
	Pkg  string // package directory relative to the garnish root
	Test string // test function name
	What string // one line on what the gate holds
}

// Gates is the registry of every repository-wide gate the conformance suite
// runs. Add a gate here when adding a gate test, and add its row to the Gate
// index in docs/kb/conformance/rules.md (the test checks both directions and
// that the named test function exists in its package).
func Gates() []Gate {
	return []Gate{
		{"main conformance suite", "conformance", "TestConformance", "runs every static rule over the real tree and fails on any Blocking finding"},
		{"advisory ratchet", "conformance", "TestAdvisoryFindingsNeverRise", "advisory (rule, file) counts equal advisoryBaseline exactly"},
		{"exemption hygiene", "conformance", "TestExemptionsAreNotStale", "every file exemption still suppresses a live finding and names a declared rule"},
		{"exact ceilings", "conformance", "TestCeilingsEqualCounts", "every ceiling and per-file backlog count equals its live count exactly"},
		{"exempt directories", "conformance", "TestNoExemptTrackedDirectory", "an exempt directory with tracked Go files states a non-untracked reason"},
		{"gofmt backlog", "conformance", "TestGofmtBacklogExact", "the gofmt backlog is the exact set of unformatted off-limits files"},
		{"package docs", "conformance", "TestEveryGarnishPackageHasADocInvariant", "every garnish package has a doc.go with an **invariant:** line"},
		{"binary invariants", "conformance", "TestEveryCmdPackageStatesAnInvariant", "every cmd/<name> binary states an invariant in main.go"},
		{"scan completeness", "conformance", "TestEveryWidgetBuilderIsScanned", "every widget-building file sits under a scan root or is listed with a reason"},
		{"glimmer build completeness", "conformance", "TestEveryWidgetTypeHasAGlimmerBuild", "every widget type in pages/, cards/, chatpanel/, docpage/, wikipage/ or widgets/ has an own Build() in a .glimmer.go of its package, an own Draw, or an exception entry"},
		{"glimmer round trip", "conformance", "TestGlimmerFilesRoundTrip", "every .glimmer.go file survives a parse and re-emit byte-identically"},
		{"round trip feature set", "conformance", "TestRoundTripFixedSetCoversEmitterFeatures", "the fixed round-trip corpus covers the emitter's feature set"},
		{"browser build deps", "conformance", "TestBrowserBuildDeps", "the browser build keeps its dependency boundary"},
		{"browser build compiles", "conformance", "TestBrowserBuildCompiles", "the webapp build compiles for js/wasm"},
		{"browser build link", "conformance", "TestBrowserBuildLink", "the linked browser binary has no reflective method lookup and stays within its size budget"},
		{"browser reflect callers", "conformance", "TestReflectMethodCallers", "no reflective method lookup is linked into the browser binary"},
		{"no runtime reflect", "conformance", "TestNoRuntimeReflectOnTheRealRepository", "no non-test garnish file imports reflect"},
		{"no runtime reflect exemptions", "conformance", "TestNoRuntimeReflectHasNoExemption", "the reflect rule has no exemption and no backlog"},
		{"lean closures", "conformance", "TestLeanPackagesReachNoDesignerPackage", "a package other applications import reaches no designer package"},
		{"browser go flags", "conformance", "TestBrowserGoFlags", "the browser build passes its required Go flags"},
		{"glyph coverage", "conformance", "TestGarnishGlyphConformance", "every non-test garnish string literal uses runes the bundled font draws"},
		{"glyph backlog hygiene", "conformance", "TestGarnishGlyphBacklogEntriesAreLive", "every glyph backlog entry still flags a live literal"},
		{"claude md pointer", "conformance", "TestClaudeMdIsAPointer", "CLAUDE.md stays a pointer to docs/kb/index.md with resolvable paths"},
		{"legacy token", "conformance", "TestNoLegacyNameInSource", "no source or doc names the retired ground token"},
		{"retired segmented forms", "conformance", "TestNoGarnishReferenceToRetiredSegmentedForms", "nothing references the retired segmented widget forms"},
		{"docs links", "conformance", "TestDocsLinksResolve", "every relative markdown link and anchor under docs/ resolves"},
		{"docs paths", "conformance", "TestDocsPathsExist", "every inline-code repository path under docs/kb exists"},
		{"tool pages", "conformance", "TestEveryToolHasAPage", "every cmd/ tool has a page under docs/kb/tools/ or an exclusion reason"},
		{"page specs", "conformance", "TestEveryPageHasASpec", "every registered application page has a spec under docs/kb/pages/"},
		{"plan statuses", "conformance", "TestPlansCarryAStatus", "every plan document carries a Status line"},
		{"rules doc coverage", "conformance", "TestRulesDocListsEveryRule", "every registered rule is listed in the Rule index"},
		{"rules doc links", "conformance", "TestRulesDocLinksResolve", "every relative link in rules.md resolves"},
		{"rule index backlog", "conformance", "TestRuleIndexBacklog", "a rule with backlog entries says listed in the Rule index"},
		{"rule index parses", "conformance", "TestRuleIndexParses", "the Rule index has exactly one row per AllRuleNames entry"},
		{"rule index scope and check", "conformance", "TestRuleIndexScopeAndCheck", "each Rule index row's Scope and Check name real locations"},
		{"rule index severity", "conformance", "TestRuleIndexSeverityMatchesRegistry", "each Rule index Severity matches its registered rule"},
		{"rule index pages", "conformance", "TestRuleIndexPages", "each Rule index Page links its rule page"},
		{"rule table order", "conformance", "TestRuleTableOrder", "Rules() keeps its stable registration order"},
		{"no init registers rules", "conformance", "TestNoInitRegistersRules", "no init registers a rule or check (browser link boundary)"},
		{"reward weights", "conformance", "TestRLWeightsCoverEveryRule", "DefaultRLWeights is in bijection with AllRuleNames"},
		{"rule names declared once", "conformance", "TestRuleNamesAreDeclaredOnce", "every rule-name constant reaches AllRuleNames"},
		{"pathological corpus", "conformance", "TestEveryRuleSurvivesPathologicalSource", "every rule survives legal pathological Go source and keeps the finding invariant"},
		{"framework discipline", "conformance", "TestFrameworkDisciplineCoversEveryGlimmerPackage", "every glimmer package is covered by the framework-wide discipline rules"},
		{"page-check sweep", "conformance/pagecheck", "TestEveryDesignedPageIsPageChecked", "every designed page is checked and its sweep counts match sweepBacklog exactly"},
		{"live card sweep", "conformance/pagecheck", "TestRegisteredCardsPassLivePageChecks", "every registered card is built and its live counts match liveBacklog exactly"},
		{"button rule gate", "conformance/pagecheck", "TestButtonRulesGate", "the two Blocking button rules match buttonRuleBacklog exactly"},
		{"preview parity sweep", "conformance/pagecheck", "TestRegisteredCardsMatchTheirPreview", "each built preview matches the compiled materialization under parityBacklog exactly"},
		{"preview parity panels", "conformance/pagecheck", "TestPreviewParitySweepCoversTheBindPanels", "every bind panel is covered by the preview-parity sweep"},
		{"page rule index backlog", "conformance/pagecheck", "TestPageRuleIndexBacklog", "a pagecheck rule with backlog entries says listed in the Rule index"},
		{"pages live sweep", "pages", "TestRegisteredPagesPassLivePageChecks", "every registered page builds live and its counts match pagesLiveBacklog exactly"},
		{"pages live sweep coverage", "pages", "TestRegisteredPagesLiveSweepBuildsMostPages", "at least 25 pages build headless"},
		{"rule index all backlogs", "pages", "TestRuleIndexBacklogAllBacklogs", "the Rule index Backlog column matches every backlog across packages"},
		{"designer save loses nothing", "cmd/glimmer-roundtrip", "TestDesignerSaveLosesNothing", "a designer save of a .glimmer.go loses nothing"},
		{"every glimmer file round trips", "cmd/glimmer-roundtrip", "TestEveryGlimmerFileRoundTripsByteIdentically", "every .glimmer.go round-trips byte-identically"},
		{"changed glimmer files pass", "cmd/glimmer-roundtrip", "TestChangedGlimmerFilesPassTheFullGate", "modified .glimmer.go files pass the full round-trip gate"},
		{"no runtime.Caller in conformance tests", "conformance", "TestConformanceTestsNeverCallRuntimeCaller", "no conformance test calls runtime.Caller or runtime.Callers (mci gates build with -trimpath)"},
		{"gate index coverage", "conformance", "TestRulesDocListsEveryGate", "the Gate index matches Gates() and every registered test exists"},
	}
}
