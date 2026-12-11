package pagegen

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// The binding rung: design_build's "ask the model how to bind the fields,
// leave it alone if there are questions" step, in deterministic form.
//
// Position: after TranslateAnatomy, before Generate. Input is the
// translated spec plus a source catalog (the anatomy's own datasets arrive
// as spec.Entities; caller-supplied ticket tables and feeds join via
// extra). Output is proposals plus gaps — never a rewritten spec. The
// translator's static regions stay exactly as emitted; every proposal is
// recorded in the returned slice so runs are reviewable and diffable.
//
// Contract (mci/docs/kb/plugins/mci/design.md, "Build side: the binding
// rung"): citation or gap (a proposal names source.field, nothing vaguer),
// exact normalised matches only (no similarity scores — same anatomy,
// same proposals, every run), static is the default. A model rung may
// replace proposeWithCatalog later under the same contract; until then
// this costs no tokens.
type Binding struct {
	// Where names the region, e.g. "page Console / Tree".
	Where string `json:"where"`
	// Field is the region's field or column the proposal binds.
	Field string `json:"field"`
	// Source is the citation: "dataset.field", nothing vaguer.
	Source string `json:"source"`
	// Reason says why the cite resolves, in one line.
	Reason string `json:"reason,omitempty"`
}

// BindingSource is one caller-supplied catalog entry: a ticket table, a feed,
// a file index, or a push source. Kind is table (the default), ticket,
// series, file or rpc; an rpc source is a reverse-RPC reply pushed into the
// page, never queried, and its cites are recorded as "rpc <name>.<path>".
// Fields reuse FieldSpec so enum values ride along for option matching.
//
// A catalog entry that shares a name with one of the anatomy's own datasets
// wins: it is the caller saying what the source really is. Its kind and types
// replace the anatomy's, the anatomy's remaining fields are kept, and the
// disagreement is reported (mergeCatalog).
type BindingSource struct {
	Name   string
	Kind   string
	Fields []FieldSpec
}

// isRPC reports whether the source is a push source.
func (s BindingSource) isRPC() bool {
	return strings.EqualFold(strings.TrimSpace(s.Kind), string(EntityRPC))
}

// RawProposal is one rung suggestion, unverified: either a cited Source
// or a Question (with optional Candidates), never both trusted. The
// verifier (VerifyProposals) decides which it is — proposers propose,
// the verifier disposes.
type RawProposal struct {
	Where      string   `json:"where"`
	Field      string   `json:"field"`
	Source     string   `json:"source,omitempty"`
	Reason     string   `json:"reason,omitempty"`
	Question   string   `json:"question,omitempty"`
	Candidates []string `json:"candidates,omitempty"`
}

// Proposer suggests bindings for a spec against a catalog: the heuristic
// below, or a model rung. Implementations must return regions named
// exactly as ProposeBindingsWith names them ("page X / ..."); anything
// else the verifier drops. A proposal's Source is a claim, not a fact —
// only VerifyProposals admits it.
type Proposer interface {
	Propose(ctx context.Context, spec PageSpec, cat []BindingSource) ([]RawProposal, error)
}

// ProposeBindingsWith runs one proposer and verifies everything it
// returns. A proposer error fails the call — callers that want the
// heuristic fallback make it explicitly, so a spent model call that
// errored never degrades silently into unspent output.
func ProposeBindingsWith(ctx context.Context, spec PageSpec, extra []BindingSource, proposer Proposer) ([]Binding, []Gap, error) {
	cat, clashes := mergeCatalog(spec.Entities, extra)
	raw, err := proposer.Propose(ctx, spec, cat)
	if err != nil {
		return nil, nil, err
	}
	bindings, gaps := VerifyProposals(spec, cat, raw)
	return bindings, append(clashes, gaps...), nil
}

// VerifyProposals enforces the citation contract on raw suggestions:
// known regions only, cited sources must resolve exactly (normalised),
// anything else becomes a binding-question or is dropped. It is the
// reason a hallucinating proposer can only ever produce questions —
// never a false binding.
func VerifyProposals(spec PageSpec, cat []BindingSource, raw []RawProposal) ([]Binding, []Gap) {
	known := map[string]bool{}
	for _, page := range spec.Pages {
		walkBlocks(page.Root, func(b Block, path string) {
			known["page "+page.Name+" / "+path+b.Primitive] = true
		})
	}
	var out []Binding
	var gaps []Gap
	for _, r := range raw {
		if !known[r.Where] || strings.TrimSpace(r.Field) == "" {
			continue
		}
		if strings.TrimSpace(r.Source) != "" {
			if binding, ok := admitCited(cat, r); ok {
				out = append(out, binding)
				continue
			}
			gaps = append(gaps, citedMiss(cat, r))
			continue
		}
		if strings.TrimSpace(r.Question) != "" {
			gaps = append(gaps, Gap{
				Where:      r.Where,
				Kind:       GapBindingQuestion,
				Candidates: filterCandidates(r.Candidates, cat),
				Context:    r.Question,
			})
		}
	}
	return out, gaps
}

// admitCited resolves a claimed source against the catalog: the entity
// must exist and the field must name one of its fields (normalised).
// The admitted binding carries the catalog's own spelling, never the
// proposer's.
func admitCited(cat []BindingSource, r RawProposal) (Binding, bool) {
	src, field, canonical, ok := resolveCite(cat, r.Source)
	if !ok {
		return Binding{}, false
	}
	if strings.TrimSpace(field.Name) == "" && r.Field != "rows" {
		// A bare source name cites a whole source, never one field:
		// only the rows-scoped (entity-level) claim may carry it.
		return Binding{}, false
	}
	_ = src
	reason := strings.TrimSpace(r.Reason)
	if reason == "" {
		reason = fmt.Sprintf("cited source resolves in the catalog (%s)", canonical)
	}
	return Binding{Where: r.Where, Field: r.Field, Source: canonical, Reason: reason}, true
}

// resolveCite splits a "source.field" claim and resolves both halves
// (normalised), returning the catalog's canonical spelling.
func resolveCite(cat []BindingSource, source string) (*BindingSource, FieldSpec, string, bool) {
	s := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(source), rpcCitePrefix))
	i := strings.IndexByte(s, '.')
	if i <= 0 || i == len(s)-1 {
		if src := findSource(cat, s); src != nil {
			return src, FieldSpec{}, citeName(src, src.Name), true
		}
		return nil, FieldSpec{}, "", false
	}
	src := findSource(cat, s[:i])
	if src == nil {
		return nil, FieldSpec{}, "", false
	}
	if src.isRPC() {
		// A push source is a structured reply, not a table: its path
		// ("queued.label") names a place in the reply, so the first segment
		// resolves and the rest is the design's to spell.
		path := strings.TrimSpace(s[i+1:])
		return src, FieldSpec{Name: path}, citeName(src, src.Name+"."+path), true
	}
	field, ok := findField(src.Fields, s[i+1:])
	if !ok {
		return nil, FieldSpec{}, "", false
	}
	return src, field, src.Name + "." + field.Name, true
}

// rpcCitePrefix marks a cite whose source is a push source, as the ledger
// records it ("rpc gpuQueue.queued.label"): the reader sees at once that no
// table or query stands behind the binding.
const rpcCitePrefix = "rpc "

// citeName spells a resolved cite: plain for a table, prefixed for a push
// source.
func citeName(src *BindingSource, cite string) string {
	if src.isRPC() {
		return rpcCitePrefix + cite
	}
	return cite
}

// citedMiss turns an unresolvable cite into the honest question: what the
// proposer claimed, plus the closed set it should have picked from (the
// entity's fields when the entity resolves, else the source names).
func citedMiss(cat []BindingSource, r RawProposal) Gap {
	s := strings.TrimSpace(r.Source)
	var cands []string
	if i := strings.IndexByte(s, '.'); i > 0 {
		if src := findSource(cat, s[:i]); src != nil {
			cands = fieldNames(src.Fields)
		}
	}
	if cands == nil {
		cands = sourceNames(cat)
	}
	ctx := strings.TrimSpace(r.Question)
	if ctx == "" {
		if findSource(cat, s) != nil {
			ctx = fmt.Sprintf("cited source %q names a whole source, never one field; kept static", r.Source)
		} else {
			ctx = fmt.Sprintf("cited source %q resolves to nothing; kept static", r.Source)
		}
	}
	return Gap{Where: r.Where, Kind: GapBindingQuestion, Candidates: cands, Context: ctx}
}

// filterCandidates keeps only candidates that resolve as a source name,
// a source.field cite (recanonicalised), or a bare field name present in
// the catalog; the rest is proposer invention, dropped. Bare fields stay
// bare — the gap's Context names the entity they belong to.
func filterCandidates(cands []string, cat []BindingSource) []string {
	fields := map[string]bool{}
	for _, src := range cat {
		for _, f := range src.Fields {
			fields[normIdent(f.Name)] = true
		}
	}
	var out []string
	for _, c := range cands {
		if src := findSource(cat, c); src != nil {
			out = append(out, src.Name)
			continue
		}
		if _, _, canonical, ok := resolveCite(cat, c); ok {
			out = append(out, canonical)
			continue
		}
		if fields[normIdent(c)] {
			out = append(out, c)
		}
	}
	return out
}

// ProposeBindings walks every page block and attempts each bindable:
// bound rows must cite a catalog source, static table columns are matched
// against every catalog field, fixed option lists against enum values. It
// returns proposals and questions; the spec is never modified.
//
// It is ProposeBindingsWith with the heuristic proposer: exact
// normalised cites only, no model calls, same output every run.
func ProposeBindings(spec PageSpec, extra []BindingSource) ([]Binding, []Gap) {
	cat, clashes := mergeCatalog(spec.Entities, extra)
	raw, err := heuristicProposer{}.Propose(context.Background(), spec, cat)
	if err != nil {
		return nil, append(clashes, Gap{
			Where:   "page " + spec.Name,
			Kind:    GapBindingQuestion,
			Context: fmt.Sprintf("heuristic proposer errored: %v; kept static", err),
		})
	}
	bindings, gaps := VerifyProposals(spec, cat, raw)
	return bindings, append(clashes, gaps...)
}

// catalogEntry is one caller-supplied catalog source in JSON: the same
// shape as an anatomy dataset (name plus typed fields), with an optional
// kind defaulting to table.
type catalogEntry struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Fields []struct {
		Name string `json:"name"`
		Type string `json:"type"`
	} `json:"fields"`
}

// ParseBindingCatalog parses a caller-supplied source catalog: a JSON
// array of dataset-shaped entries. Names are required (sources and
// fields); types ride verbatim into SQLType (only enum() is ever parsed,
// which guards). An empty array is a valid catalog that adds nothing.
func ParseBindingCatalog(raw []byte) ([]BindingSource, error) {
	var entries []catalogEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, fmt.Errorf("pagegen: catalog is not a JSON array of sources: %w", err)
	}
	out := make([]BindingSource, 0, len(entries))
	for i, e := range entries {
		if strings.TrimSpace(e.Name) == "" {
			return nil, fmt.Errorf("pagegen: catalog entry %d has no name", i)
		}
		src := BindingSource{Name: strings.TrimSpace(e.Name), Kind: strings.TrimSpace(e.Kind)}
		if src.Kind == "" {
			src.Kind = string(EntityTable)
		}
		for j, f := range e.Fields {
			if strings.TrimSpace(f.Name) == "" {
				return nil, fmt.Errorf("pagegen: catalog %q field %d has no name", e.Name, j)
			}
			src.Fields = append(src.Fields, FieldSpec{
				Name:    strings.TrimSpace(f.Name),
				SQLType: strings.TrimSpace(f.Type),
			})
		}
		out = append(out, src)
	}
	return out, nil
}

// FormatBindingLedger renders a page's proposals and binding questions
// as a trailing comment block for the emitted source. It sits AFTER
// Build(), never inside it: gowrite regenerates method bodies, but code
// and comments around Build() are preserved (and re-emitted byte-identical
// through the read→write gate), so the ledger survives designer saves
// while per-widget TODOs would not. Empty when the page has neither.
func FormatBindingLedger(pageName string, bindings []Binding, gaps []Gap) string {
	prefix := "page " + pageName + " / "
	var lines []string
	for _, b := range bindings {
		if !strings.HasPrefix(b.Where, prefix) {
			continue
		}
		line := fmt.Sprintf("- %s: bind %q to %s", strings.TrimPrefix(b.Where, prefix), b.Field, b.Source)
		if strings.TrimSpace(b.Reason) != "" {
			line += " (" + b.Reason + ")"
		}
		lines = append(lines, line)
	}
	for _, g := range gaps {
		if g.Kind != GapBindingQuestion || !strings.HasPrefix(g.Where, prefix) {
			continue
		}
		line := fmt.Sprintf("- %s: TODO(binding): %s", strings.TrimPrefix(g.Where, prefix), g.Context)
		if len(g.Candidates) > 0 {
			line += fmt.Sprintf(" (candidates: %s)", strings.Join(g.Candidates, ", "))
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("// bindings: proposed by design_build — recorded, not applied. Static\n")
	sb.WriteString("// regions stay as drawn until a person wires these.\n")
	for _, l := range lines {
		sb.WriteString("// " + l + "\n")
	}
	return sb.String()
}

// mergeCatalog is the binding catalog: the spec's entities in order, then the
// caller's sources that name none of them. A caller's source that names an
// entity replaces it in place — its kind and its field types win, the entity's
// other fields are appended — because the caller is saying what the source
// really is (the design drew gpuQueue as a table; the caller knows it is mci's
// rpc reply). The returned gaps say, per clash, where the two disagreed; a
// clash where they agree reports nothing.
func mergeCatalog(entities []EntitySpec, extra []BindingSource) ([]BindingSource, []Gap) {
	cat := make([]BindingSource, 0, len(entities)+len(extra))
	at := map[string]int{}
	for _, e := range entities {
		at[normIdent(e.Name)] = len(cat)
		cat = append(cat, BindingSource{Name: e.Name, Kind: string(e.Kind), Fields: e.Fields})
	}
	var gaps []Gap
	for _, x := range extra {
		i, clash := at[normIdent(x.Name)]
		if !clash {
			at[normIdent(x.Name)] = len(cat)
			cat = append(cat, x)
			continue
		}
		merged, gap := mergeSource(cat[i], x)
		cat[i] = merged
		if gap != nil {
			gaps = append(gaps, *gap)
		}
	}
	return cat, gaps
}

// mergeSource merges the caller's entry over the anatomy's for one name.
func mergeSource(anatomy, caller BindingSource) (BindingSource, *Gap) {
	out := BindingSource{Name: caller.Name, Kind: caller.Kind, Fields: append([]FieldSpec(nil), caller.Fields...)}
	if strings.TrimSpace(out.Kind) == "" {
		out.Kind = string(EntityTable)
	}
	var notes []string
	if a, c := normKind(anatomy.Kind), normKind(out.Kind); a != c {
		notes = append(notes, fmt.Sprintf("kind %s vs %s", a, c))
	}
	for _, f := range anatomy.Fields {
		if cf, ok := findField(out.Fields, f.Name); ok {
			if !sameSQLType(f.SQLType, cf.SQLType) {
				notes = append(notes, fmt.Sprintf("field %s: type %s vs %s", f.Name, typeWord(f.SQLType), typeWord(cf.SQLType)))
			}
			continue
		}
		out.Fields = append(out.Fields, f)
	}
	if len(notes) == 0 {
		return out, nil
	}
	return out, &Gap{
		Where: "catalog " + caller.Name,
		Kind:  GapAmbiguous,
		Context: fmt.Sprintf("the anatomy and the caller's catalog disagree about %q (%s); the catalog's kind and types win, "+
			"the anatomy's other fields are kept", caller.Name, strings.Join(notes, "; ")),
	}
}

// normKind spells a source kind for comparison: empty is the default table.
func normKind(kind string) string {
	if k := strings.ToLower(strings.TrimSpace(kind)); k != "" {
		return k
	}
	return string(EntityTable)
}

// sameSQLType compares two field types through the DSL mapping, so "number"
// and "numeric" — one type, two spellings — do not read as a disagreement.
func sameSQLType(a, b string) bool {
	ma, mb := MapSQLType(a), MapSQLType(b)
	return ma.Base == mb.Base && strings.Join(ma.EnumValues, ",") == strings.Join(mb.EnumValues, ",")
}

func typeWord(sqlType string) string {
	if t := strings.TrimSpace(sqlType); t != "" {
		return t
	}
	return "text"
}

// ApplyCatalog lays the caller's catalog over the spec's entities, so what
// Generate builds agrees with what the binding rung cited. For a source the
// catalog and the spec both name, the catalog's kind and types replace the
// spec's (the anatomy's extra fields are kept); for a push source (kind rpc)
// that only the catalog names, the entity is added, because a region may cite
// it without the design ever declaring it. A table or ticket the spec does not
// declare is not added: it exists already, and the build must not create it.
// The gaps report each disagreement and any kind the build does not know.
func ApplyCatalog(spec PageSpec, extra []BindingSource) (PageSpec, []Gap) {
	if len(extra) == 0 {
		return spec, nil
	}
	_, gaps := mergeCatalog(spec.Entities, extra)
	out := spec
	out.Entities = append([]EntitySpec(nil), spec.Entities...)
	at := map[string]int{}
	for i, e := range out.Entities {
		at[normIdent(e.Name)] = i
	}
	for _, x := range extra {
		kind, known := datasetKind(x.Kind)
		if !known {
			gaps = append(gaps, Gap{Where: "catalog " + x.Name, Kind: GapUnknownKind,
				Context: fmt.Sprintf("catalog entry %q has kind %q; the build does not know it and leaves the source as the anatomy has it", x.Name, x.Kind)})
			continue
		}
		i, clash := at[normIdent(x.Name)]
		if !clash {
			if kind == EntityRPC {
				at[normIdent(x.Name)] = len(out.Entities)
				out.Entities = append(out.Entities, EntitySpec{Kind: EntityRPC, Name: x.Name, Fields: append([]FieldSpec(nil), x.Fields...)})
			}
			continue
		}
		merged, _ := mergeSource(
			BindingSource{Name: out.Entities[i].Name, Kind: string(out.Entities[i].Kind), Fields: out.Entities[i].Fields}, x)
		e := out.Entities[i]
		e.Kind, e.Name, e.Fields = kind, merged.Name, merged.Fields
		out.Entities[i] = e
	}
	return out, gaps
}

func walkBlocks(b Block, visit func(Block, string)) {
	visit(b, "")
	var walk func(Block, string)
	walk = func(n Block, path string) {
		for _, ch := range n.Children {
			visit(ch, path+n.Primitive+" / ")
			walk(ch, path+n.Primitive+" / ")
		}
	}
	walk(b, "")
}

// BindableRegion is one region a proposer may cite: a bound row set, a static
// table's columns, or a control's fixed options. Where names it exactly
// as the verifier checks it.
type BindableRegion struct {
	Where   string
	Kind    string // "bound", "table", or "options"
	Entity  string
	Fields  []string
	Options []string
}

// Bindables lists every BindableRegion region in spec order. Both the
// heuristic and the model prompt build from it, so a region the prompt
// names always verifies.
func Bindables(spec PageSpec) []BindableRegion {
	var out []BindableRegion
	for _, page := range spec.Pages {
		walkBlocks(page.Root, func(b Block, path string) {
			where := "page " + page.Name + " / " + path + b.Primitive
			if strings.TrimSpace(b.Entity) != "" {
				out = append(out, BindableRegion{Where: where, Kind: "bound", Entity: b.Entity, Fields: b.Fields})
				return
			}
			if isTablePrimitive(b.Primitive) && len(b.Fields) > 0 {
				out = append(out, BindableRegion{Where: where, Kind: "table", Fields: b.Fields})
			}
			if opts := stringOptions(blockProp(b.Props, "options")); len(opts) > 0 {
				out = append(out, BindableRegion{Where: where, Kind: "options", Options: opts})
			}
		})
	}
	return out
}

// heuristicProposer is the deterministic proposer behind ProposeBindings:
// exact normalised cites only, no model calls, same output every run.
type heuristicProposer struct{}

func (heuristicProposer) Propose(_ context.Context, spec PageSpec, cat []BindingSource) ([]RawProposal, error) {
	var raw []RawProposal
	for _, page := range spec.Pages {
		walkBlocks(page.Root, func(b Block, path string) {
			raw = append(raw, proposeBlockRaw("page "+page.Name+" / "+path+b.Primitive, b, cat)...)
		})
	}
	return raw, nil
}

// proposeBlockRaw attempts one block's bindables per the rung order and
// emits raw suggestions: bound rows, static table columns, fixed option
// lists. Verification happens later, in VerifyProposals.
func proposeBlockRaw(where string, b Block, cat []BindingSource) []RawProposal {
	if strings.TrimSpace(b.Entity) != "" {
		return proposeBoundRaw(where, b, cat)
	}
	var raw []RawProposal
	if isTablePrimitive(b.Primitive) && len(b.Fields) > 0 {
		raw = append(raw, proposeColumnsRaw(where, b.Fields, cat)...)
	}
	if opts := stringOptions(blockProp(b.Props, "options")); len(opts) > 0 {
		if proposal, ok := proposeOptionsRaw(where, opts, cat); ok {
			raw = append(raw, proposal)
		}
	}
	return raw
}

// proposeBoundRaw verifies a bound row's cites and emits them raw: the
// entity must exist, every listed field must name one of its fields. The
// translator nils a bound row's fields (the entity's fields drive), so a
// fieldless block emits the rows-scoped claim instead. Anything
// unresolvable emits the question with the closed set attached.
func proposeBoundRaw(where string, b Block, cat []BindingSource) []RawProposal {
	src := findSource(cat, b.Entity)
	if src == nil {
		return []RawProposal{{
			Where:      where,
			Field:      "rows",
			Question:   fmt.Sprintf("entity %q names no catalog source; kept static", b.Entity),
			Candidates: sourceNames(cat),
		}}
	}
	if src.isRPC() {
		return []RawProposal{pushProposal(where, b, src)}
	}
	if len(b.Fields) == 0 {
		return []RawProposal{{
			Where:  where,
			Field:  "rows",
			Source: src.Name,
			Reason: fmt.Sprintf("bound row cites %q; its fields drive", src.Name),
		}}
	}
	var raw []RawProposal
	for _, f := range b.Fields {
		if field, ok := findField(src.Fields, f); ok {
			raw = append(raw, RawProposal{
				Where:  where,
				Field:  f,
				Source: src.Name + "." + field.Name,
				Reason: fmt.Sprintf("bound row cites a listed field of %q", src.Name),
			})
			continue
		}
		raw = append(raw, RawProposal{
			Where:      where,
			Field:      f,
			Question:   fmt.Sprintf("field %q names no field of %q; kept static", f, src.Name),
			Candidates: fieldNames(src.Fields),
		})
	}
	return raw
}

// pushProposal cites a bound region of a push source as the design wrote it:
// the full path ("gpuQueue.queued.label"), against the property the region
// takes it for. There is no field to verify — the source is a reply, not a
// table — only the source, which the verifier has already resolved.
func pushProposal(where string, b Block, src *BindingSource) RawProposal {
	source := strings.TrimSpace(b.Source)
	if source == "" {
		source = src.Name
	}
	return RawProposal{
		Where:  where,
		Field:  pushField(b),
		Source: source,
		Reason: fmt.Sprintf("push source %q: the host hands the page its reply, nothing is queried", src.Name),
	}
}

// pushField names what a push region takes from its source: a list fills the
// widget's rows (or its options, for a choice widget), a single value its text.
func pushField(b Block) string {
	if !strings.EqualFold(strings.TrimSpace(b.Cardinality), "list") {
		return "text"
	}
	switch baseWidgetName(b.Primitive) {
	case "ComboBox", "RadioButton", "Checkbox", "ButtonGroup", "SelectableList":
		return "options"
	}
	return "rows"
}

// proposeColumnsRaw matches static table headers against every catalog
// field and emits the triage raw: exactly one normalised match cites,
// zero or several ask (several carrying the matches as the closed set).
func proposeColumnsRaw(where string, columns []string, cat []BindingSource) []RawProposal {
	var raw []RawProposal
	for _, col := range columns {
		type hit struct {
			src   BindingSource
			field FieldSpec
		}
		var hits []hit
		for _, src := range cat {
			if field, ok := findField(src.Fields, col); ok {
				hits = append(hits, hit{src, field})
			}
		}
		switch len(hits) {
		case 1:
			raw = append(raw, RawProposal{
				Where:  where,
				Field:  col,
				Source: hits[0].src.Name + "." + hits[0].field.Name,
				Reason: fmt.Sprintf("column matches the %q field of %q", hits[0].field.Name, hits[0].src.Name),
			})
		case 0:
			raw = append(raw, RawProposal{
				Where:    where,
				Field:    col,
				Question: fmt.Sprintf("column %q matches no catalog field; kept static", col),
			})
		default:
			cands := make([]string, 0, len(hits))
			for _, h := range hits {
				cands = append(cands, h.src.Name+"."+h.field.Name)
			}
			raw = append(raw, RawProposal{
				Where:      where,
				Field:      col,
				Question:   fmt.Sprintf("column %q matches several fields; kept static", col),
				Candidates: cands,
			})
		}
	}
	return raw
}

// proposeOptionsRaw matches a control's fixed options against enum fields:
// all options must be values of one enum field. No match is silence —
// fixed lists are authored content until proven otherwise.
func proposeOptionsRaw(where string, opts []string, cat []BindingSource) (RawProposal, bool) {
	for _, src := range cat {
		for _, f := range src.Fields {
			values := enumList(f.SQLType)
			if len(values) == 0 || len(values) != len(opts) {
				continue
			}
			all := true
			for _, o := range opts {
				found := false
				for _, v := range values {
					if normIdent(o) == normIdent(v) {
						found = true
						break
					}
				}
				if !found {
					all = false
					break
				}
			}
			if all {
				return RawProposal{
					Where:  where,
					Field:  "options",
					Source: src.Name + "." + f.Name,
					Reason: fmt.Sprintf("options are the values of enum field %q", f.Name),
				}, true
			}
		}
	}
	return RawProposal{}, false
}

func findSource(cat []BindingSource, name string) *BindingSource {
	for i := range cat {
		if normIdent(cat[i].Name) == normIdent(name) {
			return &cat[i]
		}
	}
	return nil
}

func findField(fields []FieldSpec, name string) (FieldSpec, bool) {
	for _, f := range fields {
		if normIdent(f.Name) == normIdent(name) {
			return f, true
		}
	}
	return FieldSpec{}, false
}

func sourceNames(cat []BindingSource) []string {
	out := make([]string, 0, len(cat))
	for _, src := range cat {
		out = append(out, src.Name)
	}
	return out
}

func fieldNames(fields []FieldSpec) []string {
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		out = append(out, f.Name)
	}
	return out
}

// normIdent normalises for matching: lowercased, alphanumerics only. "Base
// model", "base_model" and "baseModel" all read "basemodel".
func normIdent(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// enumList parses the value list out of an enum SQLType ("enum(a,b)" →
// [a b]); anything else yields nothing. (Schemagen's enumValues takes the
// already-checked enum; this one guards, because catalog types are
// arbitrary.)
func enumList(sqlType string) []string {
	t := strings.TrimSpace(sqlType)
	if !strings.HasPrefix(strings.ToLower(t), "enum(") || !strings.HasSuffix(t, ")") {
		return nil
	}
	inner := t[len("enum(") : len(t)-1]
	var out []string
	for _, v := range strings.Split(inner, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// stringOptions reads a Props options value as strings; anything else is
// not an option list.
func stringOptions(raw any) []string {
	list, ok := raw.([]any)
	if !ok {
		strs, ok := raw.([]string)
		if !ok {
			return nil
		}
		return strs
	}
	var out []string
	for _, v := range list {
		s, ok := v.(string)
		if !ok {
			return nil
		}
		out = append(out, s)
	}
	return out
}

// isTablePrimitive names the primitives whose Fields read as columns.
func isTablePrimitive(primitive string) bool {
	switch strings.ToLower(strings.TrimSpace(primitive)) {
	case "table", "tree":
		return true
	}
	return false
}
