package gowrite

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"sort"
	"strings"
)

// keepOnRegenMarker is the text a comment must carry to mark a hand statement
// inside a generated bind method that a re-emit must keep: when the data
// section is regenerated, the marked statement (with its comment) is
// re-inserted in its place unless the generator now emits that statement
// itself.
const keepOnRegenMarker = "keep it on regen"

// stmtKey returns the go/format.Node output of s, or "" on error. Two
// statements are the same statement when their keys are equal.
func stmtKey(fset *token.FileSet, s ast.Stmt) string {
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, s); err != nil {
		return ""
	}
	return buf.String()
}

// definedNames returns the names of an *ast.AssignStmt with Tok == token.DEFINE
// declared by its Lhs (*ast.Ident entries other than "_"). Otherwise nil.
func definedNames(s ast.Stmt) []string {
	as, ok := s.(*ast.AssignStmt)
	if !ok || as.Tok != token.DEFINE {
		return nil
	}
	var names []string
	for _, e := range as.Lhs {
		id, ok := e.(*ast.Ident)
		if !ok || id.Name == "_" {
			continue
		}
		names = append(names, id.Name)
	}
	return names
}

// usesAny reports whether s mentions any of names: true when ast.Inspect
// finds an *ast.Ident in s whose Name is in names.
func usesAny(s ast.Stmt, names []string) bool {
	found := false
	ast.Inspect(s, func(n ast.Node) bool {
		if found {
			return false
		}
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		for _, name := range names {
			if id.Name == name {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

// leadComment returns the comment group that sits directly above s: the last
// cg in file.Comments with cg.Pos() > lower, cg.End() < s.Pos() and
// fset.Position(cg.End()).Line == fset.Position(s.Pos()).Line-1. Otherwise
// nil.
func leadComment(fset *token.FileSet, file *ast.File, lower token.Pos, s ast.Stmt) *ast.CommentGroup {
	var best *ast.CommentGroup
	sLine := fset.Position(s.Pos()).Line
	for _, cg := range file.Comments {
		if cg.Pos() > lower && cg.End() < s.Pos() && fset.Position(cg.End()).Line == sLine-1 {
			best = cg
		}
	}
	return best
}

// isMarked reports whether cg carries the keep-on-regen marker: a comment
// whose whitespace-normalised text contains keepOnRegenMarker.
func isMarked(cg *ast.CommentGroup) bool {
	return cg != nil && strings.Contains(strings.Join(strings.Fields(cg.Text()), " "), keepOnRegenMarker)
}

// keepRegenStatements re-inserts the hand statements a regenerated bindData
// must keep. It compares the old bindData method in old with the regenerated
// one in regenerated and, for every statement a marked comment covers — or
// the uncommented next line that uses a name the marked statement declares —
// re-inserts it with its comment after the statement it followed, unless the
// generator now emits that statement itself: a superseded marked statement is
// replaced by the generated one, and its comment is carried over only when
// the two statements are identical.
//
// **invariant:** a statement is never both kept and generated.
func keepRegenStatements(filename string, old, regenerated []byte) ([]byte, error) {
	oldFset := token.NewFileSet()
	oldFile, err := parser.ParseFile(oldFset, filename, old, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse old for keep-regen: %w", err)
	}
	newFset := token.NewFileSet()
	newFile, err := parser.ParseFile(newFset, filename, regenerated, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse regenerated for keep-regen: %w", err)
	}
	ob := findMethodDecl(oldFile, "bindData")
	nb := findMethodDecl(newFile, "bindData")
	if ob == nil || ob.Body == nil || nb == nil || nb.Body == nil {
		return regenerated, nil
	}
	os := ob.Body.List
	ns := nb.Body.List
	lead := make([]*ast.CommentGroup, len(os))
	nlead := make([]*ast.CommentGroup, len(ns))
	for i, s := range os {
		lower := ob.Body.Lbrace
		if i > 0 {
			lower = os[i-1].End()
		}
		lead[i] = leadComment(oldFset, oldFile, lower, s)
	}
	for j, s := range ns {
		lower := nb.Body.Lbrace
		if j > 0 {
			lower = ns[j-1].End()
		}
		nlead[j] = leadComment(newFset, newFile, lower, s)
	}

	offOld := func(p token.Pos) int { return oldFset.Position(p).Offset }
	offNew := func(p token.Pos) int { return newFset.Position(p).Offset }

	// matches reports whether old statement o corresponds to new statement n:
	// the same statement (equal stmtKey), or one declaring a name the other
	// also declares.
	matches := func(o, n ast.Stmt) bool {
		if stmtKey(oldFset, o) == stmtKey(newFset, n) {
			return true
		}
		for _, a := range definedNames(o) {
			for _, b := range definedNames(n) {
				if a == b {
					return true
				}
			}
		}
		return false
	}
	exact := func(o, n ast.Stmt) bool {
		return stmtKey(oldFset, o) == stmtKey(newFset, n)
	}

	// Candidates, in old order: every marked statement, plus every uncommented
	// next line that uses a name the marked statement declares.
	var candidates []int
	seen := map[int]bool{}
	addCandidate := func(i int) {
		if i >= 0 && i < len(os) && !seen[i] {
			seen[i] = true
			candidates = append(candidates, i)
		}
	}
	for i := range os {
		if isMarked(lead[i]) {
			addCandidate(i)
		}
	}
	for i := range os {
		if i+1 >= len(os) || !isMarked(lead[i]) || lead[i+1] != nil {
			continue
		}
		if oldFset.Position(os[i+1].Pos()).Line != oldFset.Position(os[i].End()).Line+1 {
			continue
		}
		if usesAny(os[i+1], definedNames(os[i])) {
			addCandidate(i + 1)
		}
	}

	type edit struct {
		start, end int
		text       string
		order      int
	}
	var edits []edit

	// lineStart returns the offset at the beginning of the line holding off.
	lineStart := func(off int) int {
		i := off
		for i > 0 && regenerated[i-1] != '\n' {
			i--
		}
		return i
	}
	// lineEnd returns the offset just after the '\n' ending the line holding
	// off, or len(regenerated) when that line runs to the end without one.
	lineEnd := func(off int) int {
		i := off
		for i < len(regenerated) && regenerated[i] != '\n' {
			i++
		}
		if i < len(regenerated) {
			return i + 1
		}
		return len(regenerated)
	}

	for _, c := range candidates {
		matchIdx := -1
		for j, n := range ns {
			if matches(os[c], n) {
				matchIdx = j
				break
			}
		}
		if matchIdx >= 0 {
			// Superseded: the generator emits this statement now, so no old
			// statement is inserted. A marked statement identical to the
			// generated one carries its comment over.
			n := ns[matchIdx]
			if !isMarked(lead[c]) || !exact(os[c], n) {
				continue
			}
			text := string(old[offOld(lead[c].Pos()):offOld(lead[c].End())])
			if nlead[matchIdx] == nil {
				off := lineStart(offNew(n.Pos()))
				edits = append(edits, edit{start: off, end: off, text: text + "\n", order: len(edits)})
				continue
			}
			nl := strings.Split(nlead[matchIdx].Text(), "\n")
			lc := strings.Split(lead[c].Text(), "\n")
			lineSet := map[string]bool{}
			for _, l := range lc {
				lineSet[l] = true
			}
			same := true
			for _, l := range nl {
				if !lineSet[l] {
					same = false
					break
				}
			}
			if same {
				edits = append(edits, edit{
					start: offNew(nlead[matchIdx].Pos()),
					end:   offNew(nlead[matchIdx].End()),
					text:  text,
					order: len(edits),
				})
			} else {
				off := lineStart(offNew(n.Pos()))
				edits = append(edits, edit{start: off, end: off, text: text + "\n", order: len(edits)})
			}
			continue
		}
		// Kept: no generated statement replaces this one, so it is re-inserted
		// after the statement it followed in the old body — the last old
		// statement before it that the regenerated body still emits. With no
		// such statement, it goes before the closing brace.
		off := lineStart(offNew(nb.Body.Rbrace))
		found := false
		for k := c - 1; k >= 0 && !found; k-- {
			for _, n := range ns {
				if matches(os[k], n) {
					off = lineEnd(offNew(n.End()))
					found = true
					break
				}
			}
		}
		from := offOld(os[c].Pos())
		if lead[c] != nil {
			from = offOld(lead[c].Pos())
		}
		text := string(old[from:offOld(os[c].End())]) + "\n"
		edits = append(edits, edit{start: off, end: off, text: text, order: len(edits)})
	}

	out := append([]byte(nil), regenerated...)
	sort.SliceStable(edits, func(i, j int) bool {
		if edits[i].start != edits[j].start {
			return edits[i].start > edits[j].start
		}
		return edits[i].order < edits[j].order
	})
	for idx := 0; idx < len(edits); idx++ {
		e := edits[idx]
		text := e.text
		end := e.end
		j := idx + 1
		for j < len(edits) && edits[j].start == e.start {
			text += edits[j].text
			if edits[j].end > end {
				end = edits[j].end
			}
			j++
		}
		newOut := make([]byte, 0, e.start+len(text)+len(out)-end)
		newOut = append(newOut, out[:e.start]...)
		newOut = append(newOut, text...)
		newOut = append(newOut, out[end:]...)
		out = newOut
		idx = j - 1
	}
	return out, nil
}
