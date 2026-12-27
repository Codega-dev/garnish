package chatpanel

import (
	"context"
	"encoding/json"

	"example.com/garnish/app/chatbackend"
	"example.com/garnish/app/chatprofiles"
	"example.com/garnish/app/server/gql"
	"example.com/omni/omnichat"
)

// Offered reports whether client's server has an assistant that answers this person. A
// server without one, one that is not ready and a person who may not use it are all no.
func Offered(ctx context.Context, client *gql.Client) bool {
	models, err := omnichat.Models(ctx, chatbackend.Config(client.Endpoint, client.APIKey))
	return err == nil && len(models) > 0
}

// Wiki is the "Ask the wiki" panel: conversations that answer from the wiki's pages. The
// ones that were open come back. open follows a link to a page in an answer, and links to
// elsewhere open in the browser. Unmounting the panel closes it.
func Wiki(id string, client func() *gql.Client, open func(href string)) *Tabbed {
	t := NewTabbed(id, func(id string) Tab {
		p := NewPanel(id, chatprofiles.Wiki, client)
		p.chat.SetPlaceholder("Ask the wiki…")
		p.says = wikiCall
		p.open = open
		return p
	}, client)
	t.SetScope("wiki")
	t.AddUnmountCancel(t.Close)
	t.Start()
	return t
}

// wikiCall says what a call of the wiki's tools does. "" for any other tool, and for
// arguments it does not know: the person then sees the call as it is.
func wikiCall(tool, arguments string) string {
	var a struct{ Query, Slug, Path string }
	if json.Unmarshal([]byte(arguments), &a) != nil {
		return ""
	}
	page := a.Slug
	if page == "" {
		page = a.Path
	}
	switch {
	case tool == "wiki_search" && a.Query != "":
		return "Search the wiki for “" + a.Query + "”"
	case tool == "wiki_find_pages" && a.Query != "":
		return "Look for pages named like “" + a.Query + "”"
	case tool == "wiki_get_page" && page != "":
		return "Read the page “" + page + "”"
	}
	return ""
}
