package access

import (
	"strings"
	"testing"
)

func TestParseEntryTable(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    Entry
		wantErr bool
	}{
		{name: "address lower-cased and trimmed", in: "Lee@Acme.Example ", want: Entry{Address: "lee@acme.example"}},
		{name: "domain", in: "@acme.example", want: Entry{Domain: "acme.example"}},
		{name: "bare name", in: "lee", wantErr: true},
		{name: "empty", in: "", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseEntry(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("ParseEntry(%q) = %+v, want error", tc.in, got)
				}
				if !strings.Contains(err.Error(), "email address") || !strings.Contains(err.Error(), "@domain") {
					t.Errorf("ParseEntry(%q) error = %q, want it to say an email address or @domain is accepted", tc.in, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseEntry(%q): %v", tc.in, err)
			}
			if got != tc.want {
				t.Fatalf("ParseEntry(%q) = %+v, want %+v", tc.in, got, tc.want)
			}
		})
	}
}

func TestStepLine(t *testing.T) {
	tests := []struct {
		name string
		step ServerStep
		role string
		want string
	}{
		{name: "membership", step: ServerStep{Entry: "lee@acme.example", Kind: "membership"}, role: "editor", want: "lee@acme.example has an account and gets editor now. Their open sessions end and they sign in again."},
		{name: "already_member", step: ServerStep{Entry: "lee@acme.example", Kind: "already_member"}, role: "editor", want: "lee@acme.example already holds editor here. Nothing changes."},
		{name: "invite", step: ServerStep{Entry: "bea@acme.example", Kind: "invite"}, role: "editor", want: "bea@acme.example has not signed in yet and gets editor at first sign-in."},
		{name: "invite replaces", step: ServerStep{Entry: "bea@acme.example", Kind: "invite", ReplacesRole: "viewer"}, role: "editor", want: "bea@acme.example has not signed in yet and gets editor at first sign-in. (replaces viewer)"},
		{name: "domain_rule", step: ServerStep{Entry: "@acme.example", Kind: "domain_rule"}, role: "editor", want: "Anyone at acme.example who signs in for the first time gets editor. People who already have an account are not changed."},
		{name: "domain_rule replaces", step: ServerStep{Entry: "@acme.example", Kind: "domain_rule", ReplacesRole: "viewer"}, role: "editor", want: "Anyone at acme.example who signs in for the first time gets editor. People who already have an account are not changed. (replaces viewer)"},
		{name: "blocked deny_rule at group", step: ServerStep{Entry: "lee@acme.example", Kind: "blocked", Reason: "deny_rule", BlockedAtGroup: "Acme"}, role: "editor", want: "lee@acme.example is blocked by a deny sign-up rule at Acme. Nothing is written for it."},
		{name: "blocked deny_rule no group", step: ServerStep{Entry: "lee@acme.example", Kind: "blocked", Reason: "deny_rule"}, role: "editor", want: "lee@acme.example is blocked by a deny sign-up rule at every group. Nothing is written for it."},
		{name: "blocked cannot_add", step: ServerStep{Entry: "svc@acme.example", Kind: "blocked", Reason: "cannot_add"}, role: "editor", want: "svc@acme.example cannot be added here."},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := StepLine(tc.step, tc.role); got != tc.want {
				t.Fatalf("StepLine(%+v, %q) = %q, want %q", tc.step, tc.role, got, tc.want)
			}
		})
	}
}
