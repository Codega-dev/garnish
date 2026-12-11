package ticketchat

import "strings"

// IsQuestion reports whether a chat message should be answered: "?" or a
// request verb. Discussion ("looks good", "+1") posts as a plain comment
// with no model involved.
//
// This is the client half of the comment-router seed: keep in step with
// mci's isQuestion, which applies the same rule before spending a turn.
// The calibrated corpus router from docs/kb replaces both halves.
func IsQuestion(text string) bool {
	t := strings.TrimSpace(text)
	if strings.HasSuffix(t, "?") {
		return true
	}
	lower := strings.ToLower(t)
	for _, v := range []string{
		"please", "summar", "explain", "describ", "what", "why", "how ",
		"which ", "compare", "list ", "show me", "tell me", "is there",
		"are there", "can you", "could you", "would you", "should i", "do you",
	} {
		if strings.Contains(lower, v) {
			return true
		}
	}
	return false
}
