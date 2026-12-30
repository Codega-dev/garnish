package conformance

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
)

// dualDocCache caches goread parses of .glimmer.go files by absolute path
// and byte-equal content, so CheckDualWiring's repeated runs over the same
// tree parse each designer doc once per distinct content. The document is
// read-only after parse: dualDesignerSignals and dualDocIDs only read it.
var dualDocCache struct {
	sync.Mutex
	m map[string]*dualDocEntry
}

type dualDocEntry struct {
	done  chan struct{}
	src   []byte
	doc   *models.Document
	ready bool
}

// dualDocParse returns the parsed document for path, reusing the cached
// parse when the file's current bytes are byte-equal to the cached ones.
func dualDocParse(path string) *models.Document {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	for {
		dualDocCache.Lock()
		if e, ok := dualDocCache.m[path]; ok {
			if !e.ready {
				done := e.done
				dualDocCache.Unlock()
				<-done
				continue
			}
			if bytes.Equal(e.src, src) {
				doc := e.doc
				dualDocCache.Unlock()
				return doc
			}
		}
		e := &dualDocEntry{done: make(chan struct{})}
		if dualDocCache.m == nil {
			dualDocCache.m = map[string]*dualDocEntry{}
		}
		dualDocCache.m[path] = e
		dualDocCache.Unlock()

		// ParseLenient (the previous call) is Parse over the file on disk,
		// i.e. ParseSource over these same bytes; a parse error yields no
		// document, so callers keep skipping unreadable .glimmer.go files.
		doc, err := goread.ParseSource(path, src, catalog.New())
		if err != nil {
			doc = nil
		}
		dualDocCache.Lock()
		e.src = src
		e.doc = doc
		e.ready = true
		close(e.done)
		dualDocCache.Unlock()
		return doc
	}
}

// This file guards the behaviour-storage boundary: a page's signal→handler
// connections belong in doc.Wires (persisted as canonical Subscribe statements
// in the designer-owned .glimmer.go, parsed back by goread), and a record
// scope exists to bind fields. Both rules exist because the Bugs page shipped
// the counter-example: a hand-written wireReview() no designer surface could
// see, running beside a generated record binding with zero fields that fetched
// a row nobody displayed. Two mechanisms on one click, the visible one empty.

const (
	ruleHandWiring      = "hand-wiring"
	ruleDeadRecordScope = "dead-record-scope"
	ruleDualWiring      = "dual-wiring"
)

// handWiringScope reports whether key is designer-visible UI whose signal
// subscriptions belong in a .glimmer.go: pages/, cards/, docpage/ (the page
// pages/files.go mounts), wikipage/ (the wiki client on it) or chatpanel/. A garnish widget
// subscribing to its own composed children is internal composition, not page
// behaviour, and stays out of scope.
func handWiringScope(key string) bool {
	if strings.Contains(key, "widgets/") {
		return false
	}
	return strings.Contains(key, "pages/") || strings.Contains(key, "cards/") ||
		strings.HasPrefix(key, "docpage/") || strings.HasPrefix(key, "wikipage/") ||
		strings.HasPrefix(key, "chatpanel/") || strings.HasPrefix(key, "servedhost/")
}

// importsAs reports whether name is a package f imports.
func importsAs(f *ast.File, name string) bool {
	for _, imp := range f.Imports {
		p := strings.Trim(imp.Path.Value, `"`)
		if imp.Name != nil && imp.Name.Name == name || imp.Name == nil && p[strings.LastIndex(p, "/")+1:] == name {
			return true
		}
	}
	return false
}

// CheckHandWiring flags widget-signal subscriptions written by hand in a
// consumer page file. A `x.Subscribe<Signal>(…)` call outside the
// designer-owned .glimmer.go is a connection the Connect tab and the wizard's
// Row Behaviour step cannot show, edit, or even know exists — the page behaves,
// the designer lies. The fix is a wire: move the handler body into a page
// method and connect it in Build() (Tree1.RowClicked → bug.SetRecordID on the
// bugs page was the migration that ended the hand-written showBug).
//
// Scope is pages/ and cards/: a card is designer-visible UI exactly like a
// page. A garnish *widget* subscribing to its own composed children is
// internal composition, not page behaviour, and stays legal. A *_shot.go
// file stages bug evidence and is out of scope. The bare `.Subscribe(` of
// a core.Publisher is not a widget signal and is ignored, and neither is a
// function of an imported package; only the generated `Subscribe<Name>` forms
// count.
//
// A `// conformance:ignore hand-wiring -- <reason>` directive on the
// subscription's own line or the line above silences exactly that line, for
// a subscription the wire model cannot express (a non-widget event source,
// a multi-statement handler).
//
// Severity split: handWiringBacklog (conformance/handwiring_backlog.go) is
// the shrink-only file → count snapshot of pre-existing sites. Findings at
// or under a listed file's count stay Advisory (debt being converted);
// any finding in an unlisted file, or beyond its count, is Blocking with
// the "above the hand-wiring backlog" prefix: new code wires in the
// .glimmer.go from the start. Never add an entry; a file leaves the map
// when its subscriptions become wires.
func CheckHandWiring(cfg Config) []Finding {
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if f.Tier != Consumer || cfg.exempt(ruleHandWiring, f.Key) {
			return nil
		}
		if !handWiringScope(f.Key) || strings.HasSuffix(f.Key, ".glimmer.go") ||
			strings.HasSuffix(f.Key, "_shot.go") {
			return nil
		}
		var out []Finding
		ast.Inspect(f.AST, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			name := sel.Sel.Name
			if !strings.HasPrefix(name, "Subscribe") || name == "Subscribe" {
				return true
			}
			// A signal belongs to a widget; browser.SubscribeHistoryChanged is a
			// function of a package, which no wire could name.
			if x, ok := sel.X.(*ast.Ident); ok && importsAs(f.AST, x.Name) {
				return true
			}
			line := f.line(sel.Sel.Pos())
			if ignoredOnLine(f, line, ruleHandWiring) {
				return true
			}
			out = append(out, Finding{
				File: f.Abs, Line: line, Rule: ruleHandWiring, Severity: Advisory,
				Message: "hand-wired signal: ." + name + "(…) in a page file is invisible to the designer — move the handler into a page method and connect it as a wire in Build() (doc.Wires), so the Connect tab and Row Behaviour step can see it",
			})
			return true
		})
		if len(out) == 0 {
			return nil
		}
		sortFindings(out)
		ceiling, listed := handWiringBacklog[f.Key]
		for i := range out {
			if listed && i < ceiling {
				continue
			}
			out[i].Severity = Blocking
			out[i].Message = "above the hand-wiring backlog (new code wires in the .glimmer.go) - " + out[i].Message
		}
		return out
	})
}

// CheckDeadRecordScope flags a persisted record binding that names no fields:
// a `models.RecordBinding{…}` descriptor without a Fields entry re-fetches a
// row on every key change and shows none of it. Either bind fields (the
// inspector's "Bind field" combo on widgets inside the scope) or remove the
// scope. Blocking: a scope is legitimately field-less only mid-configuration;
// it must not survive to a commit.
func CheckDeadRecordScope(cfg Config) []Finding {
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if f.Tier != Consumer || cfg.exempt(ruleDeadRecordScope, f.Key) {
			return nil
		}
		if !strings.HasSuffix(f.Key, ".glimmer.go") {
			return nil
		}
		var out []Finding
		ast.Inspect(f.AST, func(n ast.Node) bool {
			lit, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			sel, ok := lit.Type.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "RecordBinding" {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok || pkg.Name != "models" {
				return true
			}
			var pos token.Pos = lit.Pos()
			for _, el := range lit.Elts {
				if kv, ok := el.(*ast.KeyValueExpr); ok {
					if key, ok := kv.Key.(*ast.Ident); ok && key.Name == "Fields" {
						return true // has fields — a live scope
					}
				}
			}
			out = append(out, Finding{
				File: f.Abs, Line: f.line(pos), Rule: ruleDeadRecordScope, Severity: Blocking,
				Message: "record scope binds no fields — it fetches a row nobody displays; bind fields in the inspector (\"Bind field\" on widgets inside the scope) or remove the scope",
			})
			return true
		})
		return out
	})
}

// CheckDualWiring flags a (widget, signal) subscribed in BOTH the designer
// doc and hand-written page code. Either surface alone is legal — a designer
// wire is the ideal, a lone code subscription is hand-wiring's advisory
// territory — but together they fire two handlers per gesture with nothing
// arbitrating: the plugins page shipped exactly this, an Enabled checkbox
// that needed a designer wire while code held a subscription on the same
// Changed signal.
//
// The join is deliberately narrow, so the rule proves both owners rather
// than suspecting one:
//
//   - designer side: the page's .glimmer.go parsed by goread; the offering
//     is its doc.Wires as (senderID, signal) pairs, all cases included (a
//     code subscription cannot scope to one case, so it overlaps every
//     case the designer wires).
//   - code side: sibling .go files (never the .glimmer.go itself —
//     designer wires are emitted there as Subscribe calls, and scanning it
//     would flag every designer wire as its own duplicate), scanned for
//     `Subscribe<Signal>` calls whose receiver resolves to a designer
//     widget ID: locals assigned from `core.FindByID(p, "ID")` (any
//     receiver-var name, `:=`/`=`/`if-init` forms), struct fields stored
//     the same way (resolved in one method, subscribed in another), or a
//     chained `core.FindByID(p, "ID").(*inputs.T)` assertion. Only
//     string-literal IDs; anything unresolvable is skipped, never guessed.
//   - match: the receiver must name a node the doc declares (stamped and
//     dynamic widgets carry generated IDs no designer wire can target, so
//     they can never collide) and the signal — the Subscribe prefix
//     stripped — must equal a designer signal on that sender.
//
// Scope is pages/ and cards/, like hand-wiring: a card is designer-visible
// UI, and a garnish widget subscribing to its own composed children is
// internal composition, not page behaviour.
// A .glimmer.go goread cannot read (valid Go outside the designer
// grammar) is skipped silently — that file is roundtrip territory, and a
// wire the reader cannot see is evidence the rule does not have.
func CheckDualWiring(cfg Config) []Finding {
	// Pass 1 (shared walk, so unreadable files are still reported under
	// the scan pseudo-rule like every other rule): collect parsed files
	// per directory.
	byDir := map[string][]parsedFile{}
	walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if f.Tier != Consumer || cfg.exempt(ruleDualWiring, f.Key) {
			return nil
		}
		if !handWiringScope(f.Key) {
			return nil
		}
		dir := filepath.Dir(f.Abs)
		byDir[dir] = append(byDir[dir], f)
		return nil
	})
	var out []Finding
	for _, files := range byDir {
		out = append(out, checkDualWiringDir(files)...)
	}
	sortFindings(out)
	return out
}

// sortFindings orders findings by file then line so multi-doc output is
// deterministic across runs (RunAll re-sorts anyway; unit tests calling
// CheckDualWiring directly get the same promise).
func sortFindings(out []Finding) {
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		return out[i].Rule < out[j].Rule
	})
}

// checkDualWiringDir joins one directory's designer docs against its code
// files: every (sender, signal) the doc wires that code also subscribes is
// one finding at the code site.
func checkDualWiringDir(files []parsedFile) []Finding {
	var out []Finding
	for _, gf := range files {
		if !strings.HasSuffix(gf.Abs, ".glimmer.go") {
			continue
		}
		doc := dualDocParse(gf.Abs)
		if doc == nil {
			continue
		}
		signals := dualDesignerSignals(doc)
		if len(signals) == 0 {
			continue
		}
		ids := dualDocIDs(doc)
		base := filepath.Base(gf.Abs)
		for _, cf := range files {
			if cf.Abs == gf.Abs || strings.HasSuffix(cf.Abs, "_test.go") {
				continue
			}
			for _, sub := range dualCodeSubs(cf) {
				if !ids[sub.widgetID] {
					continue
				}
				if !signals[sub.widgetID][sub.signal] {
					continue
				}
				out = append(out, Finding{
					File: cf.Abs, Line: sub.line, Rule: ruleDualWiring, Severity: Blocking,
					Message: fmt.Sprintf("dual ownership: %s.%s is wired in %s and subscribed in code — one gesture fires both; keep the designer wire (or the code subscription) and remove the other",
						sub.widgetID, sub.signal, base),
				})
			}
		}
	}
	return out
}

// dualDesignerSignals projects a doc's wires to sender → signal set. Every
// wire counts, cased or not: a code subscription cannot scope to one case,
// so it overlaps each case the designer wires.
func dualDesignerSignals(doc *models.Document) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, w := range doc.Wires {
		if w.SenderID == "" || w.SignalName == "" {
			continue
		}
		if out[w.SenderID] == nil {
			out[w.SenderID] = map[string]bool{}
		}
		out[w.SenderID][w.SignalName] = true
	}
	return out
}

// dualDocIDs is every node ID the doc declares, root included. A code
// subscription only collides when it names one of these — stamped and
// dynamic widgets carry generated IDs no designer wire can target.
func dualDocIDs(doc *models.Document) map[string]bool {
	out := map[string]bool{}
	var visit func(n *models.NodeJSON)
	visit = func(n *models.NodeJSON) {
		if n == nil {
			return
		}
		if n.ID != "" {
			out[n.ID] = true
		}
		for i := range n.Children {
			visit(&n.Children[i])
		}
	}
	visit(&doc.Root)
	return out
}

// dualCodeSub is one `Subscribe<Signal>` call in page code resolved to the
// designer widget ID it targets.
type dualCodeSub struct {
	widgetID string
	signal   string
	line     int
}

// dualCodeSubs lists a code file's widget-signal subscriptions with
// resolved designer IDs. Receivers it cannot resolve to a string-literal
// widget ID (parameters, range variables, cross-function locals) are
// skipped, never guessed.
func dualCodeSubs(f parsedFile) []dualCodeSub {
	// Struct fields stored from FindByID resolve across methods (the
	// wireShell pattern: resolved in one, subscribed in another), so
	// they are collected file-wide. Locals are per-function: two
	// methods reusing one variable name for different widgets must not
	// alias.
	fields := map[string]string{}
	ast.Inspect(f.AST, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		id, ok := dualFindByID(as)
		if !ok {
			return false
		}
		for _, lhs := range as.Lhs {
			if sel, ok := lhs.(*ast.SelectorExpr); ok {
				fields[sel.Sel.Name] = id
			}
		}
		return false
	})
	var out []dualCodeSub
	for _, decl := range f.AST.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		locals := map[string]string{}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				id, ok := dualFindByID(n)
				if !ok {
					return true
				}
				for _, lhs := range n.Lhs {
					if ident, ok := lhs.(*ast.Ident); ok && ident.Name != "_" {
						locals[ident.Name] = id
					}
				}
				return false
			case *ast.CallExpr:
				sel, ok := n.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				name := sel.Sel.Name
				if !strings.HasPrefix(name, "Subscribe") || name == "Subscribe" {
					return true
				}
				id, ok := dualReceiverID(sel.X, locals, fields)
				if !ok {
					return true
				}
				out = append(out, dualCodeSub{
					widgetID: id,
					signal:   strings.TrimPrefix(name, "Subscribe"),
					line:     f.line(sel.Sel.Pos()),
				})
				return true
			}
			return true
		})
	}
	return out
}

// dualFindByID reports whether as assigns from a `FindByID(p, "ID")` call,
// returning the literal ID. The receiver argument is ignored (conventionally
// the page receiver); the package qualifier is ignored too — a same-named
// lookup from another package is not a shape page code uses. A trailing type
// assertion (`core.FindByID(p, "ID").(*inputs.T)`, the dominant wireShell
// form) is unwrapped before matching.
func dualFindByID(as *ast.AssignStmt) (string, bool) {
	if len(as.Rhs) != 1 {
		return "", false
	}
	rhs := as.Rhs[0]
	if ta, ok := rhs.(*ast.TypeAssertExpr); ok {
		rhs = ta.X
	}
	if par, ok := rhs.(*ast.ParenExpr); ok {
		rhs = par.X
	}
	call, ok := rhs.(*ast.CallExpr)
	if !ok {
		return "", false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "FindByID" || len(call.Args) < 2 {
		return "", false
	}
	lit, ok := call.Args[1].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	id, err := strconv.Unquote(lit.Value)
	if err != nil || id == "" {
		return "", false
	}
	return id, true
}

// dualReceiverID resolves a Subscribe receiver to its designer widget ID:
// a tracked local, a tracked struct field, or a chained
// `FindByID(p, "ID").(*inputs.T)` assertion. Anything else is unresolvable
// and skipped.
func dualReceiverID(recv ast.Expr, locals, fields map[string]string) (string, bool) {
	switch recv := recv.(type) {
	case *ast.Ident:
		id, ok := locals[recv.Name]
		return id, ok
	case *ast.SelectorExpr:
		// p.field — the receiver variable itself carries no meaning, only
		// the field name (fields are tracked file-wide by name).
		id, ok := fields[recv.Sel.Name]
		return id, ok
	case *ast.TypeAssertExpr:
		call, ok := recv.X.(*ast.CallExpr)
		if !ok {
			return "", false
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "FindByID" || len(call.Args) < 2 {
			return "", false
		}
		lit, ok := call.Args[1].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return "", false
		}
		id, err := strconv.Unquote(lit.Value)
		if err != nil || id == "" {
			return "", false
		}
		return id, true
	}
	return "", false
}
