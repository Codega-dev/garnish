package access

import (
	"errors"
	"fmt"
	"strings"
)

// Entry is one parsed "add people" entry: an email address, or (when Domain
// is set) everyone at a whole domain, written as @domain.
type Entry struct {
	// Address is the lower-cased, trimmed email address; empty for a
	// domain entry.
	Address string
	// Domain is the lower-cased domain without the leading @; empty for
	// an address entry.
	Domain string
}

// IsDomain reports whether the entry names everyone at a domain.
func (e Entry) IsDomain() bool { return e.Domain != "" }

// String renders the entry the way it is written: the address, or @domain.
func (e Entry) String() string {
	if e.IsDomain() {
		return "@" + e.Domain
	}
	return e.Address
}

// ParseEntry parses one add-people entry. An entry is an email address
// (lower-cased and trimmed) or @domain (everyone at that domain). Anything
// else is an error whose text says what is accepted.
func ParseEntry(text string) (Entry, error) {
	s := strings.ToLower(strings.TrimSpace(text))
	if s == "" {
		return Entry{}, errors.New("enter an email address or @domain")
	}
	if strings.HasPrefix(s, "@") {
		domain := strings.TrimPrefix(s, "@")
		if !validDomain(domain) {
			return Entry{}, fmt.Errorf("%q is not an email address or @domain", s)
		}
		return Entry{Domain: domain}, nil
	}
	at := strings.Index(s, "@")
	if at <= 0 || at != strings.LastIndex(s, "@") {
		return Entry{}, fmt.Errorf("%q is not an email address or @domain", s)
	}
	local, domain := s[:at], s[at+1:]
	if local == "" || strings.ContainsAny(local, " \t\r\n") || !validDomain(domain) {
		return Entry{}, fmt.Errorf("%q is not an email address or @domain", s)
	}
	return Entry{Address: s}, nil
}

func validDomain(d string) bool {
	if d == "" || strings.ContainsAny(d, " \t\r\n@") {
		return false
	}
	if strings.HasPrefix(d, ".") || strings.HasSuffix(d, ".") || strings.Contains(d, "..") {
		return false
	}
	for _, r := range d {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= '0' && r <= '9':
		case r == '.' || r == '-':
		default:
			return false
		}
	}
	return true
}

// Account is one user row found for an email address.
type Account struct {
	ID    string
	Name  string
	Email string
	Kind  string
}

// SignupRule is one SignupRules row that could apply to an add-people plan,
// with its role name resolved when the role id names a role.
type SignupRule struct {
	ID       string
	GroupID  string
	Domain   string // email domain, exact address, or *
	Effect   string // allow or deny
	RoleID   string
	RoleName string
}

// PlanInput carries everything PlanAdd needs to decide the steps for one
// dialog confirmation: the parsed entries, the target group and chosen
// role, the accounts found for the addresses, the memberships that already
// exist, the group list, and the sign-up rules that could apply.
type PlanInput struct {
	Entries     []Entry
	Group       Group
	RoleID      string
	RoleName    string
	Accounts    []Account
	Memberships []Member
	Groups      []Group
	Rules       []SignupRule
}

// StepKind names what one planned add-people step will do.
type StepKind string

const (
	StepMembership    StepKind = "membership"
	StepAlreadyMember StepKind = "already-member"
	StepInvite        StepKind = "invite"
	StepDomainRule    StepKind = "domain-rule"
	StepBlocked       StepKind = "blocked"
)

// Step is one planned add-people step: its Kind, the Line shown to the
// user, and what Apply needs to carry it out.
type Step struct {
	Kind     StepKind
	Line     string
	Entry    Entry
	GroupID  string
	RoleID   string
	RoleName string
	// AccountID is the existing account a membership step writes for.
	AccountID string
	// Domain is the SignupRules.domain value a sign-up create writes:
	// the exact address or the bare domain.
	Domain string
	// RuleID is the existing allow rule an invite or domain step updates
	// instead of creating a second rule.
	RuleID string
	// OldRole is the role name of that existing rule, for the
	// " (replaces <old role>)" suffix.
	OldRole string
}

// PlanAdd plans one step per entry. It is pure: it reads only its input and
// returns the lines the dialog shows before anything is written.
func PlanAdd(in PlanInput) []Step {
	steps := make([]Step, 0, len(in.Entries))
	for _, entry := range in.Entries {
		steps = append(steps, planEntry(in, entry))
	}
	return steps
}

func planEntry(in PlanInput, entry Entry) Step {
	target := in.Group
	base := Step{
		Entry:    entry,
		GroupID:  target.ID,
		RoleID:   in.RoleID,
		RoleName: in.RoleName,
	}
	if entry.IsDomain() {
		base.Domain = entry.Domain
		if rule, group, hasGroup, ok := denyRuleFor(entry, in); ok {
			base.Kind = StepBlocked
			base.Line = blockedLine(entry, rule, group, hasGroup)
			return base
		}
		base.Kind = StepDomainRule
		base.Line = fmt.Sprintf("Anyone at %s who signs in for the first time gets %s. People who already have an account are not changed.",
			entry.Domain, in.RoleName)
		applyAllowRule(&base, entry, in)
		return base
	}

	base.Domain = entry.Address
	if acct, ok := findAccount(in.Accounts, entry.Address); ok {
		name := accountName(acct)
		if alreadyMember(in.Memberships, target.ID, acct.ID, in.RoleID, in.RoleName) {
			base.Kind = StepAlreadyMember
			base.Line = fmt.Sprintf("%s already holds %s here. Nothing changes.", name, in.RoleName)
			base.AccountID = acct.ID
			return base
		}
		base.Kind = StepMembership
		base.Line = fmt.Sprintf("%s has an account and gets %s now. Their open sessions end and they sign in again.",
			name, in.RoleName)
		base.AccountID = acct.ID
		return base
	}

	if rule, group, hasGroup, ok := denyRuleFor(entry, in); ok {
		base.Kind = StepBlocked
		base.Line = blockedLine(entry, rule, group, hasGroup)
		return base
	}
	base.Kind = StepInvite
	base.Line = fmt.Sprintf("%s has not signed in yet and gets %s at first sign-in.", entry.Address, in.RoleName)
	applyAllowRule(&base, entry, in)
	return base
}

func applyAllowRule(step *Step, entry Entry, in PlanInput) {
	rule, ok := allowRuleFor(entry, in.Group.ID, in.Rules)
	if !ok {
		return
	}
	step.RuleID = rule.ID
	step.OldRole = oldRoleName(rule)
	if signupRoleDiffers(rule, in.RoleID, in.RoleName) && step.OldRole != "" {
		step.Line += fmt.Sprintf(" (replaces %s)", step.OldRole)
	}
}

func findAccount(accounts []Account, address string) (Account, bool) {
	for _, a := range accounts {
		if strings.EqualFold(strings.TrimSpace(a.Email), address) {
			return a, true
		}
	}
	return Account{}, false
}

func accountName(a Account) string {
	if a.Name != "" {
		return a.Name
	}
	if a.Email != "" {
		return a.Email
	}
	return a.ID
}

func alreadyMember(members []Member, groupID, userID, roleID, roleName string) bool {
	for _, m := range members {
		if m.GroupID != groupID || m.UserID != userID {
			continue
		}
		if roleMatches(roleID, roleName, m.RoleID, m.RoleName) {
			return true
		}
	}
	return false
}

func roleMatches(roleID, roleName, memberRoleID, memberRoleName string) bool {
	if roleID != "" && memberRoleID != "" {
		return roleID == memberRoleID
	}
	if roleName != "" && memberRoleName != "" {
		return roleName == memberRoleName
	}
	return false
}

func allowRuleFor(entry Entry, groupID string, rules []SignupRule) (SignupRule, bool) {
	key := entry.Address
	if entry.IsDomain() {
		key = entry.Domain
	}
	for _, r := range rules {
		if r.GroupID != groupID || !strings.EqualFold(strings.TrimSpace(r.Effect), "allow") {
			continue
		}
		rd := strings.ToLower(strings.TrimSpace(r.Domain))
		if entry.IsDomain() {
			rd = strings.TrimPrefix(rd, "@")
		}
		if rd == key {
			return r, true
		}
	}
	return SignupRule{}, false
}

func oldRoleName(r SignupRule) string {
	if r.RoleName != "" {
		return r.RoleName
	}
	return r.RoleID
}

func signupRoleDiffers(r SignupRule, roleID, roleName string) bool {
	if r.RoleID != "" && roleID != "" {
		return r.RoleID != roleID
	}
	if r.RoleName != "" && roleName != "" {
		return r.RoleName != roleName
	}
	return r.RoleID != roleID
}

func denyRuleFor(entry Entry, in PlanInput) (SignupRule, Group, bool, bool) {
	// Target group first, then its ancestors nearest first, then the
	// global rules with no group.
	type scope struct {
		group    Group
		hasGroup bool
	}
	scopes := []scope{}
	if in.Group.ID != "" {
		scopes = append(scopes, scope{group: in.Group, hasGroup: true})
	}
	for _, a := range Ancestors(in.Groups, in.Group.ID) {
		scopes = append(scopes, scope{group: a, hasGroup: true})
	}
	scopes = append(scopes, scope{hasGroup: false})

	for _, sc := range scopes {
		for _, r := range in.Rules {
			if !strings.EqualFold(strings.TrimSpace(r.Effect), "deny") {
				continue
			}
			if sc.hasGroup {
				if r.GroupID != sc.group.ID {
					continue
				}
			} else if r.GroupID != "" {
				continue
			}
			if ruleMatchesEntry(entry, r.Domain) {
				return r, sc.group, sc.hasGroup, true
			}
		}
	}
	return SignupRule{}, Group{}, false, false
}

func ruleMatchesEntry(entry Entry, ruleDomain string) bool {
	rd := strings.ToLower(strings.TrimSpace(ruleDomain))
	if rd == "*" {
		return true
	}
	if entry.IsDomain() {
		return strings.TrimPrefix(rd, "@") == entry.Domain
	}
	if rd == entry.Address {
		return true
	}
	if at := strings.LastIndex(entry.Address, "@"); at >= 0 {
		return rd == entry.Address[at+1:]
	}
	return false
}

func blockedLine(entry Entry, _ SignupRule, group Group, hasGroup bool) string {
	where := "every group"
	if hasGroup {
		where = group.Name
		if where == "" {
			where = group.ID
		}
	}
	return fmt.Sprintf("%s is blocked by a deny sign-up rule at %s. Nothing is written for it.", entry.String(), where)
}
