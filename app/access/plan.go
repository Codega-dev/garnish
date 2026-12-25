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

// StepKind names what one server step does.
type StepKind string

const (
	StepMembership    StepKind = "membership"
	StepAlreadyMember StepKind = "already_member"
	StepInvite        StepKind = "invite"
	StepDomainRule    StepKind = "domain_rule"
	StepBlocked       StepKind = "blocked"
)
