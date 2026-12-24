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

func TestPlanAddLines(t *testing.T) {
	sales := Group{ID: "sales", Name: "Sales", Path: "system.acme.sales", Kind: "user"}
	tests := []struct {
		name string
		in   PlanInput
		kind StepKind
		line string
	}{
		{
			name: "existing account gets membership now",
			in: PlanInput{
				Entries:  []Entry{{Address: "lee@acme.example"}},
				Group:    sales,
				RoleID:   "r-editor",
				RoleName: "editor",
				Accounts: []Account{{ID: "u1", Name: "Lee", Email: "lee@acme.example"}},
			},
			kind: StepMembership,
			line: "Lee has an account and gets editor now. Their open sessions end and they sign in again.",
		},
		{
			name: "existing account already holds the role",
			in: PlanInput{
				Entries:  []Entry{{Address: "lee@acme.example"}},
				Group:    sales,
				RoleID:   "r-editor",
				RoleName: "editor",
				Accounts: []Account{{ID: "u1", Name: "Lee", Email: "lee@acme.example"}},
				Memberships: []Member{
					{UserID: "u1", GroupID: "sales", RoleID: "r-editor", RoleName: "editor"},
				},
			},
			kind: StepAlreadyMember,
			line: "Lee already holds editor here. Nothing changes.",
		},
		{
			name: "no account yet invites at first sign-in",
			in: PlanInput{
				Entries:  []Entry{{Address: "bea@acme.example"}},
				Group:    sales,
				RoleID:   "r-editor",
				RoleName: "editor",
			},
			kind: StepInvite,
			line: "bea@acme.example has not signed in yet and gets editor at first sign-in.",
		},
		{
			name: "domain entry",
			in: PlanInput{
				Entries:  []Entry{{Domain: "acme.example"}},
				Group:    sales,
				RoleID:   "r-editor",
				RoleName: "editor",
			},
			kind: StepDomainRule,
			line: "Anyone at acme.example who signs in for the first time gets editor. People who already have an account are not changed.",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			steps := PlanAdd(tc.in)
			if len(steps) != 1 {
				t.Fatalf("PlanAdd = %+v, want 1 step", steps)
			}
			if steps[0].Kind != tc.kind {
				t.Errorf("Kind = %q, want %q", steps[0].Kind, tc.kind)
			}
			if steps[0].Line != tc.line {
				t.Errorf("Line = %q, want %q", steps[0].Line, tc.line)
			}
		})
	}
}

func TestPlanAddBlockedByDeny(t *testing.T) {
	sales := Group{ID: "sales", Name: "Sales", Path: "system.acme.sales", Kind: "user"}
	entry := Entry{Address: "lee@acme.example"}

	t.Run("deny at ancestor blocks no-account address", func(t *testing.T) {
		steps := PlanAdd(PlanInput{
			Entries:  []Entry{entry},
			Group:    sales,
			RoleID:   "r-editor",
			RoleName: "editor",
			Groups:   testGroups,
			Rules: []SignupRule{
				{ID: "d1", GroupID: "acme", Domain: "acme.example", Effect: "deny"},
			},
		})
		if len(steps) != 1 || steps[0].Kind != StepBlocked {
			t.Fatalf("steps = %+v, want one blocked step", steps)
		}
		want := "lee@acme.example is blocked by a deny sign-up rule at Acme. Nothing is written for it."
		if steps[0].Line != want {
			t.Errorf("Line = %q, want %q", steps[0].Line, want)
		}
	})

	t.Run("global deny blocks no-account address", func(t *testing.T) {
		steps := PlanAdd(PlanInput{
			Entries:  []Entry{entry},
			Group:    sales,
			RoleID:   "r-editor",
			RoleName: "editor",
			Groups:   testGroups,
			Rules: []SignupRule{
				{ID: "d1", GroupID: "", Domain: entry.Address, Effect: "deny"},
			},
		})
		if len(steps) != 1 || steps[0].Kind != StepBlocked {
			t.Fatalf("steps = %+v, want one blocked step", steps)
		}
		want := "lee@acme.example is blocked by a deny sign-up rule at every group. Nothing is written for it."
		if steps[0].Line != want {
			t.Errorf("Line = %q, want %q", steps[0].Line, want)
		}
	})

	t.Run("an account is not blocked by a deny", func(t *testing.T) {
		steps := PlanAdd(PlanInput{
			Entries:  []Entry{entry},
			Group:    sales,
			RoleID:   "r-editor",
			RoleName: "editor",
			Accounts: []Account{{ID: "u1", Name: "Lee", Email: entry.Address}},
			Groups:   testGroups,
			Rules: []SignupRule{
				{ID: "d1", GroupID: "acme", Domain: "acme.example", Effect: "deny"},
			},
		})
		if len(steps) != 1 || steps[0].Kind != StepMembership {
			t.Fatalf("steps = %+v, want membership, not blocked", steps)
		}
	})
}

func TestPlanAddExistingAllowRuleUpdates(t *testing.T) {
	sales := Group{ID: "sales", Name: "Sales", Path: "system.acme.sales", Kind: "user"}
	in := PlanInput{
		Entries:  []Entry{{Address: "bea@acme.example"}},
		Group:    sales,
		RoleID:   "r-editor",
		RoleName: "editor",
		Rules: []SignupRule{
			{ID: "rule-1", GroupID: "sales", Domain: "bea@acme.example", Effect: "allow", RoleID: "r-viewer", RoleName: "viewer"},
		},
	}
	steps := PlanAdd(in)
	if len(steps) != 1 {
		t.Fatalf("PlanAdd = %+v, want 1 step", steps)
	}
	step := steps[0]
	if step.Kind != StepInvite {
		t.Errorf("Kind = %q, want %q", step.Kind, StepInvite)
	}
	if step.RuleID != "rule-1" {
		t.Errorf("RuleID = %q, want the existing allow rule rule-1", step.RuleID)
	}
	wantLine := "bea@acme.example has not signed in yet and gets editor at first sign-in. (replaces viewer)"
	if step.Line != wantLine {
		t.Errorf("Line = %q, want %q", step.Line, wantLine)
	}

	// Same role: still updates the rule, but does not replace a role.
	in.RoleID, in.RoleName = "r-viewer", "viewer"
	steps = PlanAdd(in)
	if steps[0].RuleID != "rule-1" {
		t.Errorf("RuleID = %q, want rule-1", steps[0].RuleID)
	}
	if strings.Contains(steps[0].Line, "replaces") {
		t.Errorf("Line = %q, want no replaces suffix when the role is unchanged", steps[0].Line)
	}
}
