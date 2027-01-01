package ratelimited

import (
	"testing"
	"time"
)

func TestTheLatestEndCounts(t *testing.T) {
	Reset()
	t.Cleanup(Reset)
	if _, refused := Until(); refused {
		t.Fatal("refused before any 429")
	}
	Refused(time.Minute)
	Refused(time.Second)
	end, refused := Until()
	if left := time.Until(end); !refused || left < 50*time.Second {
		t.Fatalf("refused = %v with %v left, want the minute of the first refusal", refused, left)
	}
}

func TestARefusalWithoutATimeStillCounts(t *testing.T) {
	Reset()
	t.Cleanup(Reset)
	Refused(0)
	if _, refused := Until(); !refused {
		t.Fatal("a 429 with no Retry-After was not recorded")
	}
}
