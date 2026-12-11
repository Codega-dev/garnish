//go:build shots

package cards

import (
	"example.com/garnish/app/server/pluginadmin"
	"github.com/ricochet2200/glimmer/core"
)

// PluginConfigShot is the plugins-page Configure form over a search-like
// schema, through the real SetSchema path the page drives: a long-doc
// string (helper-row clipping repro), set and unset secrets, numbers, an
// enum, a bool, and a comma-separated list string.
func PluginConfigShot() core.Widget {
	c := NewPluginConfig("shot-config")
	c.SetSchema(
		[]pluginadmin.PluginConfigField{
			{Name: "OMNI_ENDPOINT", Label: "Omni endpoint", Type: "string", RestartRequired: true,
				Doc: "The omni GraphQL server this plugin connects to."},
			{Name: "SEARCH_SOURCES", Label: "Sources", Type: "string", Format: "csv", RestartRequired: true,
				Doc: "Content sources this plugin indexes, comma-separated: [<id>=]<driver>:<location>[;<key>=<value>...] folder:<path> a directory tree THIS PLUGIN can see."},
			{Name: "SEARCH_DATABASE_URL", Label: "Database URL", Type: "secret", RestartRequired: true,
				Doc: "Postgres URL. Never leaves the plugin process."},
			{Name: "LLM_API_KEY", Label: "LLM API key", Type: "secret", RestartRequired: true,
				Doc: "Never leaves the plugin process."},
			{Name: "CACHE_QUERY_TTL", Label: "Query cache TTL", Type: "string", Default: "5m", RestartRequired: true,
				Doc: "How long query results are cached (Go duration)."},
			{Name: "CACHE_QUERY_MAX", Label: "Query cache max", Type: "int", Default: 200, RestartRequired: true,
				Doc: "Maximum cached queries."},
			{Name: "LLM_INPUT_PRICE_PER_MILLION", Label: "Input price /M", Type: "float", RestartRequired: true,
				Doc: "USD per million input tokens, for spend reporting."},
			{Name: "EMBED_MODEL", Label: "Embed model", Type: "enum", Options: []string{"onnx", "ollama"}, Default: "onnx", RestartRequired: true,
				Doc: "Which embedder serves vectors."},
			{Name: "USE_STARTTLS", Label: "Use STARTTLS", Type: "bool", RestartRequired: true,
				Doc: "On: plain dial then STARTTLS upgrade. Off: implicit TLS on connect."},
		},
		map[string]any{
			"OMNI_ENDPOINT":               "http://localhost:8080/query",
			"SEARCH_SOURCES":              "folder:/srv/checkouts/glimmer, folder:/srv/checkouts/omni",
			"SEARCH_DATABASE_URL":         "postgres://localhost/omni_search",
			"CACHE_QUERY_TTL":             "5m",
			"CACHE_QUERY_MAX":             200,
			"LLM_INPUT_PRICE_PER_MILLION": 0,
			"EMBED_MODEL":                 "onnx",
			"USE_STARTTLS":                true,
		},
		map[string]bool{"SEARCH_DATABASE_URL": true},
		true,
	)
	c.SetOnSave(func(map[string]any) {})
	return c
}
