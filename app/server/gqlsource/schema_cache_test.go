package gqlsource

import (
	"testing"
)

// InvalidateSchema drops exactly one endpoint+query entry: the relearn after
// a schema apply starts from a clean slate, while other queries keep their
// warm introspection.
func TestInvalidateSchemaDropsOneEntry(t *testing.T) {
	ts := &tableSchema{filter: map[string]filterColumn{}, order: map[string]bool{}}
	schemaCache.Store(endpointKey("http://x", "orders"), ts)
	schemaCache.Store(endpointKey("http://x", "lines"), ts)

	InvalidateSchema("http://x", "orders")

	if _, ok := schemaCache.Load(endpointKey("http://x", "orders")); ok {
		t.Error("orders entry survived InvalidateSchema")
	}
	if _, ok := schemaCache.Load(endpointKey("http://x", "lines")); !ok {
		t.Error("lines entry dropped by an unrelated invalidation")
	}
	schemaCache.Delete(endpointKey("http://x", "lines"))

	// Empty arguments never panic and never clear the cache.
	InvalidateSchema("", "orders")
	InvalidateSchema("http://x", "")
}
