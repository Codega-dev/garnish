package datasetio

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"

	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gql"
)

// RecordVarName returns the package-level identifier for a record binding: the
// exported form of its Target widget id plus "Record" (e.g. "detailDialog" →
// "DetailDialogRecord"). Stable so a re-emit overwrites the same var; the
// identifier is cosmetic, since ParseRecords keys on Target.
func RecordVarName(rb models.RecordBinding) string {
	return exportIdent(rb.Target) + "Record"
}

// EmitRecord renders rb as a gofmt-friendly
// `var <Target>Record = models.RecordBinding{…}` declaration. The output parses
// back to an equal RecordBinding via ParseRecords. It reuses the Dataset
// emitters (emitRef, emitRefresh) so refs and refresh policies serialize
// identically across the two models.
func EmitRecord(rb models.RecordBinding) string {
	var b strings.Builder
	fmt.Fprintf(&b, "var %s = models.RecordBinding{\n", RecordVarName(rb))
	if rb.Target != "" {
		fmt.Fprintf(&b, "\tTarget: %s,\n", strconv.Quote(rb.Target))
	}
	if lq, ok := rb.Op.(gql.ListQuery); ok {
		fmt.Fprintf(&b, "\tOp:   ops.TableQuery{Field: %s},\n", strconv.Quote(lq.QueryField()))
	}
	if rb.Key.Source != "" {
		fmt.Fprintf(&b, "\tKey: %s,\n", emitRef(rb.Key))
	}
	if len(rb.Fields) > 0 {
		b.WriteString("\tFields: []models.RecordFieldBinding{\n")
		for _, f := range rb.Fields {
			fmt.Fprintf(&b, "\t\t{Target: %s, Column: %s",
				strconv.Quote(f.Target), strconv.Quote(f.Column))
			if f.Field != "" {
				fmt.Fprintf(&b, ", Field: %s", strconv.Quote(f.Field))
			}
			if f.Field == "TabBadgeCount" {
				fmt.Fprintf(&b, ", TabIndex: %d", f.TabIndex)
			}
			if f.Display != "" {
				fmt.Fprintf(&b, ", Display: %s", strconv.Quote(f.Display))
			}
			if f.Format != "" {
				fmt.Fprintf(&b, ", Format: %s", strconv.Quote(f.Format))
			}
			if f.Options != nil {
				fmt.Fprintf(&b, ", Options: %s", emitColumnFilterSource(*f.Options))
			}
			if f.Func != nil {
				fmt.Fprintf(&b, ", Func: %s", emitFuncCallValue(f.Func))
			}
			b.WriteString("},\n")
		}
		b.WriteString("\t},\n")
	}
	if refresh := emitRefresh(rb.Refresh); refresh != "" {
		fmt.Fprintf(&b, "\tRefresh: %s,\n", refresh)
	}
	b.WriteString("}\n")
	return b.String()
}

// ParseRecords recovers every `var … = models.RecordBinding{…}` declaration
// from a Go source file's bytes, in declaration order — the record-scope twin
// of Parse. Unrelated declarations are ignored; a malformed literal is an
// error.
func ParseRecords(filename string, src []byte) ([]models.RecordBinding, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		return nil, fmt.Errorf("datasetio: parse %s: %w", filename, err)
	}
	var out []models.RecordBinding
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for _, val := range vs.Values {
				cl, ok := val.(*ast.CompositeLit)
				if !ok || !isQualifiedType(cl.Type, "models", "RecordBinding") {
					continue
				}
				rb, err := decodeRecordBinding(cl)
				if err != nil {
					return nil, err
				}
				out = append(out, rb)
			}
		}
	}
	return out, nil
}

func decodeRecordBinding(cl *ast.CompositeLit) (models.RecordBinding, error) {
	var rb models.RecordBinding
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch key.Name {
		case "Target":
			s, err := decodeString(kv.Value)
			if err != nil {
				return rb, fmt.Errorf("datasetio: RecordBinding.Target: %w", err)
			}
			rb.Target = s
		case "Op":
			op, err := decodeOp(kv.Value)
			if err != nil {
				return rb, err
			}
			rb.Op = op
		case "Key":
			ref, err := decodeRef(kv.Value)
			if err != nil {
				return rb, fmt.Errorf("datasetio: RecordBinding.Key: %w", err)
			}
			rb.Key = ref
		case "Fields":
			rb.Fields = decodeRecordFields(kv.Value)
		case "Refresh":
			rb.Refresh = decodeRefresh(kv.Value)
		}
	}
	return rb, nil
}

// decodeRecordFields reads `[]models.RecordFieldBinding{ {Target:…, Column:…,
// Field:…}, … }`. Malformed entries are skipped rather than failing the
// whole parse — a field binding pointing at a since-deleted widget should
// not break page load.
func decodeRecordFields(e ast.Expr) []models.RecordFieldBinding {
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	var out []models.RecordFieldBinding
	for _, el := range cl.Elts {
		fcl, ok := el.(*ast.CompositeLit)
		if !ok {
			continue
		}
		var f models.RecordFieldBinding
		for _, fe := range fcl.Elts {
			kv, ok := fe.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			id, ok := kv.Key.(*ast.Ident)
			if !ok {
				continue
			}
			// Options is a composite, not a string — decoded before the string
			// gate below, which would otherwise drop it and silently unbind
			// every foreign-key field on the next save.
			if id.Name == "Options" {
				f.Options = decodeColumnFilterSource(kv.Value)
				continue
			}
			// Func is the same shape: a composite the string gate cannot
			// read, so it decodes here or computed titles silently revert
			// to empty columns on the next save.
			if id.Name == "Func" {
				f.Func = decodeFuncCall(kv.Value)
				continue
			}
			// TabIndex is an int, not a string — decoded before the string
			// gate or a tab-badge binding silently re-points at tab 0.
			if id.Name == "TabIndex" {
				if n, err := decodeInt(kv.Value); err == nil {
					f.TabIndex = n
				}
				continue
			}
			s, err := decodeString(kv.Value)
			if err != nil {
				continue
			}
			switch id.Name {
			case "Target":
				f.Target = s
			case "Column":
				f.Column = s
			case "Field":
				f.Field = s
			case "Display":
				f.Display = s
			case "Format":
				f.Format = s
			}
		}
		if f.Target != "" {
			out = append(out, f)
		}
	}
	return out
}
