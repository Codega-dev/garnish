package ticketchat

import "testing"

func TestIsQuestion(t *testing.T) {
	yes := []string{
		"why is this slow?",
		"Please summarize this ticket for me",
		"summarize the thread",
		"what changed here",
		"can you re-check",
	}
	for _, q := range yes {
		if !IsQuestion(q) {
			t.Errorf("%q should route to an answer", q)
		}
	}
	no := []string{"looks good", "+1", "thanks", "agreed, ship it"}
	for _, q := range no {
		if IsQuestion(q) {
			t.Errorf("%q should post as plain discussion", q)
		}
	}
}
