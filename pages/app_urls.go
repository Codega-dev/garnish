package pages

import (
	"net/url"
	"strings"
)

// ticketAppURL is the app URL ticketsRoute answers by opening ticket id, and
// "" for no ticket.
func ticketAppURL(id string) string {
	if id == "" {
		return ""
	}
	return "#/tickets/" + url.PathEscape(id)
}

// wikiPageAppURL is the app URL wikiRoute answers by opening the page at
// slug. The slug is kept whole, "/_index" included, so it opens before the
// page tree has loaded.
func wikiPageAppURL(slug string) string {
	segs := strings.Split(slug, "/")
	for i, seg := range segs {
		segs[i] = url.PathEscape(seg)
	}
	return "#/wiki/" + strings.Join(segs, "/")
}
