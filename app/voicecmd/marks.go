package voicecmd

import (
	"fmt"
	"strings"
	"unicode"

	"example.com/garnish/app/voice"
)

// markRadiusMS is how far in time a pointer sample may sit from the middle
// of a pointing word and still mark it.
const markRadiusMS = 500

// pointerSample is one stored pointer position with its time since the
// recorder started, in milliseconds.
type pointerSample struct {
	x, y int
	ms   int
}

// wordMark is one numbered pointer mark: the word that carries it, its
// number, and what it points at.
type wordMark struct {
	word   int // index into the transcript's words
	n      int
	target Target
}

// isPointing reports whether the word is one of the pointing words, compared
// in lower case with surrounding punctuation removed.
func isPointing(word string) bool {
	switch bareWord(word) {
	case "this", "that", "these", "those", "here", "there":
		return true
	}
	return false
}

// bareWord lower-cases a word and removes surrounding punctuation and space.
func bareWord(word string) string {
	return strings.TrimFunc(strings.ToLower(word), func(r rune) bool {
		return unicode.IsPunct(r) || unicode.IsSpace(r)
	})
}

// resolveMarks numbers the pointing words of one transcript: for each, the
// stored pointer sample nearest in time to the middle of the word marks it
// when that sample is within the radius and reports a target; a word
// pointing at the same target as an earlier mark reuses its number. The
// result carries one entry per marked word, in word order.
func resolveMarks(words []voice.Word, samples []pointerSample, s Surface) []wordMark {
	var marks []wordMark
	next := 1
	for i, w := range words {
		if !isPointing(w.Text) {
			continue
		}
		mid := (w.StartMS + w.EndMS) / 2
		best, bestDist := -1, -1
		for j, sm := range samples {
			d := abs(sm.ms - mid)
			if best == -1 || d < bestDist {
				best, bestDist = j, d
			}
		}
		if best == -1 || bestDist > markRadiusMS {
			continue
		}
		t, ok := s.TargetAt(samples[best].x, samples[best].y)
		if !ok {
			continue
		}
		n := 0
		for _, m := range marks {
			if m.target == t {
				n = m.n
				break
			}
		}
		if n == 0 {
			n = next
			next++
		}
		marks = append(marks, wordMark{word: i, n: n, target: t})
	}
	return marks
}

// distinctMarks keeps one entry per mark number, in order of first use: the
// mark lines of the prompt and of a chat message.
func distinctMarks(marks []wordMark) []wordMark {
	var out []wordMark
	seen := map[int]bool{}
	for _, m := range marks {
		if !seen[m.n] {
			seen[m.n] = true
			out = append(out, m)
		}
	}
	return out
}

// markCommandLine rebuilds the transcript with each marked pointing word
// carrying its [n] right after it. A marked word whose text cannot be found
// in the transcript simply carries no mark there.
func markCommandLine(text string, words []voice.Word, marks []wordMark) string {
	if len(marks) == 0 {
		return text
	}
	type insertion struct {
		at int // rune index just past the word
		n  int
	}
	var ins []insertion
	from := 0
	tr := []rune(text)
	for _, m := range marks {
		w := bareWord(words[m.word].Text)
		at := findWord(tr, from, w)
		if at < 0 {
			continue
		}
		end := at + len([]rune(w))
		ins = append(ins, insertion{at: end, n: m.n})
		from = end
	}
	if len(ins) == 0 {
		return text
	}
	var b strings.Builder
	pos := 0
	for _, in := range ins {
		b.WriteString(string(tr[pos:in.at]))
		fmt.Fprintf(&b, "[%d]", in.n)
		pos = in.at
	}
	b.WriteString(string(tr[pos:]))
	return b.String()
}

// findWord returns the rune index of the next whole-word, case-insensitive
// occurrence of the lower-cased word word in tr at or after from, or -1.
func findWord(tr []rune, from int, word string) int {
	wr := []rune(word)
	if len(wr) == 0 {
		return -1
	}
	for i := from; i+len(wr) <= len(tr); i++ {
		if i > 0 && !isBoundary(tr[i-1]) {
			continue
		}
		match := true
		for k, r := range wr {
			if unicode.ToLower(tr[i+k]) != r {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		if i+len(wr) < len(tr) && !isBoundary(tr[i+len(wr)]) {
			continue
		}
		return i
	}
	return -1
}

func isBoundary(r rune) bool {
	return unicode.IsSpace(r) || unicode.IsPunct(r)
}

// targetLine renders one target for the prompt: the node part when there is
// one, then the insert position.
func targetLine(t Target) string {
	var b strings.Builder
	if t.NodeID != "" {
		fmt.Fprintf(&b, "node %s (%s", t.NodeID, t.Type)
		if t.Variant != "" {
			fmt.Fprintf(&b, ", variant %s", t.Variant)
		}
		if t.Text != "" {
			fmt.Fprintf(&b, ", %q", t.Text)
		}
		b.WriteString("); ")
	}
	fmt.Fprintf(&b, "insert position: parent %s (%s), index %d", t.ParentID, t.ParentType, t.Index)
	return b.String()
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
