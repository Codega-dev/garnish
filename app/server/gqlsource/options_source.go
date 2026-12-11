package gqlsource

import (
	"context"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/ricochet2200/glimmer/predicate"
)

// DistinctOptionSource is the predicate.OptionSource behind a chart
// wizard's filter step: the distinct values of plain text columns,
// fetched server-side through the table's GroupedBy query. Enum columns
// need no fetch (their schema values are the list); numbers, dates and
// flags keep their typed editors.
//
// The host pumps Poll from its frame/update hook and refreshes its
// editors; columns fetch once, in the background, when Start runs. A
// column whose fetch fails or overflows the cap stays free text - an
// empty option list is otherwise indistinguishable from a table with no
// rows, so failures are logged.
//
// **invariant:** Options and Poll never block and never perform I/O;
// every fetch runs on a background goroutine started by Start.
// **invariant:** a ref reported Ready keeps its list for the source's
// lifetime - lists only arrive, never change.
type DistinctOptionSource struct {
	endpoint string
	apiKey   string
	httpc    *http.Client
	table    string

	mu      sync.Mutex
	started bool
	status  map[string]predicate.OptionStatus
	lists   map[string][]predicate.Option
	ready   chan string
}

// NewDistinctOptionSource builds the option source for table's text
// columns. httpc may be nil (fetches use a default client). Nothing
// fetches until Start runs.
func NewDistinctOptionSource(endpoint, apiKey string, httpc *http.Client, table string, columns []string) *DistinctOptionSource {
	status := make(map[string]predicate.OptionStatus, len(columns))
	for _, c := range columns {
		if c != "" {
			status[c] = predicate.OptionAbsent
		}
	}
	return &DistinctOptionSource{
		endpoint: endpoint,
		apiKey:   apiKey,
		httpc:    httpc,
		table:    table,
		status:   status,
		lists:    map[string][]predicate.Option{},
		ready:    make(chan string, len(columns)+1),
	}
}

// Start warms every column's list in the background: distinct values via
// FetchDistinct, capped. Safe to call twice - the second call is a no-op.
// Columns the table never heard of stay Absent.
func (s *DistinctOptionSource) Start() {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	s.started = true
	for col, st := range s.status {
		if st == predicate.OptionAbsent {
			s.status[col] = predicate.OptionWarming
		}
	}
	cols := make([]string, 0, len(s.status))
	for col := range s.status {
		cols = append(cols, col)
	}
	s.mu.Unlock()
	for _, col := range cols {
		go s.warm(col)
	}
}

// Options reports the live list for ref: the fetched values while Ready,
// nothing otherwise (the editor falls back to the field's static options,
// else free text). Never blocks.
func (s *DistinctOptionSource) Options(ref string) ([]predicate.Option, predicate.OptionStatus) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.status[ref]
	if !ok {
		return nil, predicate.OptionAbsent
	}
	if st != predicate.OptionReady {
		return nil, st
	}
	return append([]predicate.Option(nil), s.lists[ref]...), st
}

// Poll drains the refs whose list arrived since the last Poll. The host
// pumps it and refreshes its editors; editors also converge lazily,
// since every rebuild re-reads Options.
func (s *DistinctOptionSource) Poll() []string {
	var out []string
	for {
		select {
		case ref := <-s.ready:
			out = append(out, ref)
		default:
			return out
		}
	}
}

// warm fetches one column's distinct values: Ready on success (Overflow
// past the cap, so a high-cardinality column stays free text), Absent on
// error (logged - an empty list is otherwise indistinguishable from a
// table with no rows).
func (s *DistinctOptionSource) warm(column string) {
	// Long enough to wait out a 429 or two (optionFetch); one fetch is
	// still bounded by the HTTP client's own timeout.
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	vals, err := optionFetch(ctx, func(ctx context.Context) ([]string, error) {
		return FetchDistinct(ctx, s.httpc, s.endpoint, s.apiKey, s.table, column, optionListCap+1)
	})
	s.mu.Lock()
	if err != nil {
		log.Printf("gqlsource: distinct options for %s.%s: %v", s.table, column, err)
		s.status[column] = predicate.OptionAbsent
	} else if len(vals) > optionListCap {
		s.status[column] = predicate.OptionOverflow
	} else {
		opts := make([]predicate.Option, len(vals))
		for i, v := range vals {
			opts[i] = predicate.Option{Value: v, Label: v}
		}
		s.lists[column] = opts
		s.status[column] = predicate.OptionReady
	}
	s.mu.Unlock()
	select {
	case s.ready <- column:
	default:
	}
}
