package discussion

import (
	"strings"

	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// Window is the page of rows a source answers [offset, offset+limit) with; a
// limit of 0 or less means the rest. The items are a copy.
func Window(rows []inputs.Comment, offset, limit int) data.Page[inputs.Comment] {
	total := len(rows)
	offset = max(0, min(offset, total))
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	return data.Page[inputs.Comment]{Items: append([]inputs.Comment(nil), rows[offset:end]...), Total: total}
}

// Initials renders a name as up to two uppercase letters ("Ada Lovelace" →
// "AL").
func Initials(name string) string {
	got := ""
	for _, w := range strings.Fields(name) {
		for _, r := range w {
			got += strings.ToUpper(string(r))
			break
		}
		if len([]rune(got)) == 2 {
			break
		}
	}
	return got
}
