package pages

import (
	"net/url"
	"strings"

	"example.com/garnish/app/wikifs"
)

// ticketAppURL is the app URL ticketsRoute answers by opening ticket id, and
// "" for no ticket.
func ticketAppURL(id string) string {
	if id == "" {
		return ""
	}
	return "#/tickets/" + url.PathEscape(id)
}

// wikiAppURL turns a wiki page link into the app URL that opens that page in the
// Wiki: "#/wiki/<slug>" plus "#<heading>" when the href carries a fragment,
// "#/wiki/" for the root page "/", and "" for a target that is not a wiki page
// link.
func wikiAppURL(href string) string {
	slug := wikifs.SlugFromHref(href)
	if slug == "" {
		if at, _, _ := strings.Cut(strings.TrimSpace(href), "#"); at != "/" {
			return ""
		}
		return "#/wiki/"
	}
	at := "#/wiki/" + slug
	if anchor := wikifs.AnchorFromHref(href); anchor != "" {
		at += "#" + anchor
	}
	return at
}
