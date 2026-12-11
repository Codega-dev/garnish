package ops

// TableQuery is the generic list-query Op for any DSL table. It replaces the
// old per-table ListXxx types; the server is the canonical source for which
// tables exist, and the data tab discovers them via /schema/describe.
type TableQuery struct{ Field string }

func (q TableQuery) GraphQL() string      { return "" } // gqlsource builds the paginated query
func (q TableQuery) Vars() map[string]any { return nil }
func (q TableQuery) QueryField() string   { return q.Field }
