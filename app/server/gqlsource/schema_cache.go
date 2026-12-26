package gqlsource

// Schema-cache invalidation for server-driven column edits.
//
// tableSchemaFor (pushdown.go) learns a list query's filter/order shape once
// by introspection and shares it across every Source for the same endpoint
// and query. A column the schema gains, renames or loses after that first
// load would otherwise keep the old shape until the app restarts: a rule the
// new column supports would fall back to in-memory filtering, and a rule on
// a removed column would keep pushing a filter the server no longer takes.
// InvalidateSchema drops the entry so the next SupportsRule relearns it.
// Call it after every successful schema apply, beside the designer's own
// cache reset.
func InvalidateSchema(endpoint, query string) {
	if endpoint == "" || query == "" {
		return
	}
	schemaCache.Delete(endpointKey(endpoint, query))
	accessCache.Delete(endpointKey(endpoint, query))
}

// endpointKey is the schemaCache key for one endpoint and list query.
func endpointKey(endpoint, query string) string {
	return endpoint + "\x00" + query
}
