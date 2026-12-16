package main

import "testing"

func TestMemoryGateRequested(t *testing.T) {
	cases := []struct {
		args []string
		want bool
	}{
		{nil, false},
		{[]string{"--project", "x"}, false},
		{[]string{"--memory-gate"}, true},
		{[]string{"--project", "x", "--memory-gate"}, true},
		{[]string{"--memory-gate=1"}, false},
	}
	for _, tc := range cases {
		if got := memoryGateRequested(tc.args); got != tc.want {
			t.Errorf("memoryGateRequested(%v) = %v, want %v", tc.args, got, tc.want)
		}
	}
}
