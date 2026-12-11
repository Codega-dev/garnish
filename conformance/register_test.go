package conformance

// register appends a rule to the registry; tests use it to add a throwaway
// rule (they save and restore registry around the call).
func register(r Rule) { rules(); registry = append(registry, r) }
