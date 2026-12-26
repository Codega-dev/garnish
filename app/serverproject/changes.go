package serverproject

import (
	"slices"
	"strings"
)

// around is how many unchanged lines Changes shows beside a change.
const around = 2

// Changes shows what turned text a into b, for a person: the lines that went ("- "), the
// ones that came ("+ ") and a few around them. It is "" for equal texts.
func Changes(a, b string) string {
	x, y := lines(a), lines(b)
	start := 0
	for start < len(x) && start < len(y) && x[start] == y[start] {
		start++
	}
	end := 0
	for end < len(x)-start && end < len(y)-start && x[len(x)-1-end] == y[len(y)-1-end] {
		end++
	}
	if start == len(x) && start == len(y) {
		return ""
	}
	var all []string
	keep := func(ls []string) {
		for _, l := range ls {
			all = append(all, "  "+l)
		}
	}
	keep(x[:start])
	all = append(all, between(x[start:len(x)-end], y[start:len(y)-end])...)
	keep(x[len(x)-end:])
	return excerpt(all)
}

func lines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// maxCompared bounds the work for two texts that have little in common: beyond it they
// show as one that went and one that came.
const maxCompared = 4_000_000

// between compares by the longest common subsequence of lines.
func between(x, y []string) (out []string) {
	if len(x)*len(y) > maxCompared {
		for _, l := range x {
			out = append(out, "- "+l)
		}
		for _, l := range y {
			out = append(out, "+ "+l)
		}
		return out
	}
	common := make([][]int32, len(x)+1) // of x[i:] and y[j:]
	for i := range common {
		common[i] = make([]int32, len(y)+1)
	}
	for i := len(x) - 1; i >= 0; i-- {
		for j := len(y) - 1; j >= 0; j-- {
			if x[i] == y[j] {
				common[i][j] = common[i+1][j+1] + 1
			} else {
				common[i][j] = max(common[i+1][j], common[i][j+1])
			}
		}
	}
	for i, j := 0, 0; i < len(x) || j < len(y); {
		switch {
		case i < len(x) && j < len(y) && x[i] == y[j]:
			out = append(out, "  "+x[i])
			i, j = i+1, j+1
		case i < len(x) && (j == len(y) || common[i+1][j] >= common[i][j+1]):
			out = append(out, "- "+x[i])
			i++
		default:
			out = append(out, "+ "+y[j])
			j++
		}
	}
	return out
}

// excerpt leaves out what is far from a change.
func excerpt(all []string) string {
	near := make([]bool, len(all))
	for i, l := range all {
		if l[0] != ' ' {
			for j := max(0, i-around); j <= min(len(all)-1, i+around); j++ {
				near[j] = true
			}
		}
	}
	var b strings.Builder
	shown := false
	for i, l := range all {
		switch {
		case near[i]:
			b.WriteString(l + "\n")
			shown = true
		case shown:
			if slices.Contains(near[i:], true) {
				b.WriteString("…\n")
			}
			shown = false
		}
	}
	return b.String()
}
