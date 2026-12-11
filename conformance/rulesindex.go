package conformance

import (
	"fmt"
	"regexp"
	"strings"
)

// IndexRow is one row of a repository's rule index
// (docs/kb/conformance/rules.md, section "## Rule index").
type IndexRow struct {
	Rule     string   // the backticked name in the Rule column
	Severity string   // the Severity cell, trimmed
	Scope    []string // every backticked token in the Scope cell
	Check    string   // the backticked token in the Check cell
	Backlog  string   // the Backlog cell: "listed" or "empty"
	Page     string   // the link target in the Page cell, as written
}

var (
	rulesIndexToken = regexp.MustCompile("`([^`]+)`")
	rulesIndexLink  = regexp.MustCompile(`\[[^\]]*\]\(([^)]+)\)`)
)

// ParseRuleIndex reads the first markdown table after the "## Rule index" heading.
// Columns are found by header name (Rule, Severity, Scope, Check, Backlog, Page;
// other columns are ignored). It errors when the section, the table or one of the
// six columns is missing, or a Backlog cell is neither "listed" nor "empty".
func ParseRuleIndex(doc string) ([]IndexRow, error) {
	lines := strings.Split(doc, "\n")
	start := -1
	for i, line := range lines {
		if strings.TrimRight(line, " \t\r") == "## Rule index" {
			start = i
			break
		}
	}
	if start == -1 {
		return nil, fmt.Errorf(`ParseRuleIndex: no "## Rule index" section`)
	}
	table := -1
	for i := start + 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if strings.HasPrefix(trimmed, "## ") {
			return nil, fmt.Errorf(`ParseRuleIndex: no table after "## Rule index"`)
		}
		if strings.HasPrefix(trimmed, "|") {
			table = i
			break
		}
	}
	if table == -1 {
		return nil, fmt.Errorf(`ParseRuleIndex: no table after "## Rule index"`)
	}
	header := rulesIndexSplitRow(lines[table])
	col := make(map[string]int, len(header))
	for i, name := range header {
		if _, dup := col[name]; !dup {
			col[name] = i
		}
	}
	for _, name := range []string{"Rule", "Severity", "Scope", "Check", "Backlog", "Page"} {
		if _, ok := col[name]; !ok {
			return nil, fmt.Errorf("ParseRuleIndex: table has no %q column", name)
		}
	}
	var rows []IndexRow
	for i := table + 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(line, "|") {
			break
		}
		cells := rulesIndexSplitRow(line)
		if rulesIndexSeparator(cells) {
			continue
		}
		if len(cells) < len(header) {
			return nil, fmt.Errorf("ParseRuleIndex: row %d has %d cells, want at least %d", i-table, len(cells), len(header))
		}
		ruleCell := cells[col["Rule"]]
		token := rulesIndexToken.FindStringSubmatch(ruleCell)
		if token == nil {
			return nil, fmt.Errorf("ParseRuleIndex: row %d: Rule cell %q has no backticked token", i-table, ruleCell)
		}
		rule := token[1]
		var scope []string
		for _, match := range rulesIndexToken.FindAllStringSubmatch(cells[col["Scope"]], -1) {
			scope = append(scope, match[1])
		}
		check := ""
		if match := rulesIndexToken.FindStringSubmatch(cells[col["Check"]]); match != nil {
			check = match[1]
		}
		backlog := cells[col["Backlog"]]
		if backlog != "listed" && backlog != "empty" {
			return nil, fmt.Errorf("ParseRuleIndex: rule %q: Backlog cell %q is neither \"listed\" nor \"empty\"", rule, backlog)
		}
		page := ""
		if match := rulesIndexLink.FindStringSubmatch(cells[col["Page"]]); match != nil {
			page = match[1]
		}
		rows = append(rows, IndexRow{
			Rule:     rule,
			Severity: cells[col["Severity"]],
			Scope:    scope,
			Check:    check,
			Backlog:  backlog,
			Page:     page,
		})
	}
	return rows, nil
}

func rulesIndexSplitRow(line string) []string {
	trimmed := strings.TrimSpace(line)
	trimmed = strings.TrimPrefix(trimmed, "|")
	trimmed = strings.TrimSuffix(trimmed, "|")
	cells := strings.Split(trimmed, "|")
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	return cells
}

func rulesIndexSeparator(cells []string) bool {
	for _, cell := range cells {
		if strings.Trim(cell, "-: ") != "" {
			return false
		}
	}
	return true
}
