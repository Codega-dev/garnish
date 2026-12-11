package pagegen

import (
	"fmt"
	"strings"

	"example.com/garnish/app/models"
)

// noticeAliases are the names a design model still reaches for when it means
// one message: glimmer retired Alert, AlertGroup and Snackbar into a single
// notice widget, but the vocabulary outlives the widgets. Every one resolves
// to compositeNotice. "Notice" itself is not an alias: it is a catalog
// widget and resolves directly.
var noticeAliases = []string{"alertgroup", "snackbar", "toast", "banner", "callout", "notification"}

func init() {
	// "alert" is the composite's own key (see composites); the rest alias it.
	for _, a := range noticeAliases {
		compositeAliases[a] = "alert"
	}
}

// noticeToasts are the aliases whose message floats above the page rather
// than sitting in the flow: they become a Toasts list, every other alias a
// Stack.
var noticeToasts = map[string]bool{"snackbar": true, "toast": true}

// noticeTextKeys are the folded prop names that carry the message itself,
// best first. The old widgets called it Text, Body (Alert) or Message
// (Snackbar); a Notice calls it Body. When a block carries several (an
// anatomy item has both a body and content: "static"), the best one wins,
// never whichever the map yields last.
var noticeTextKeys = map[string]int{
	"body": 1, "message": 2, "text": 3, "description": 4,
	"content": 5, "label": 6, "value": 7, "caption": 8,
}

// noticeDismissKeys are the folded prop names that ask for a close button.
// The old Alert called it ShowCloseButton; a Notice calls it Dismissible.
var noticeDismissKeys = map[string]bool{
	"showclosebutton": true, "closable": true, "closeable": true,
	"dismissible": true, "dismissable": true,
}

// noticeToneKeys are the folded prop names that name a severity. On the old
// Alert the tone was the variant ("Error", "Warning Filled"); on a Notice it
// is the Severity field, and the surface word moves to the list's variant.
var noticeToneKeys = map[string]bool{
	"variant": true, "variantname": true, "tone": true, "severity": true,
	"kind": true, "type": true, "intent": true, "status": true,
}

// compositeNotice resolves one message to a NotificationList holding a single
// authored Notice — the same shape garnish's own chrome uses since the Alert
// retirement. The list takes the block's identity, layout hints and surface
// ("Stack", "Stack Filled", "Toasts"); the Notice takes everything that
// describes the message: its text, title, severity, icon and action.
func (p *pageBuilder) compositeNotice(b Block, where string) []models.NodeJSON {
	layout := "Stack"
	if noticeToasts[foldKey(b.Primitive)] {
		layout = "Toasts"
	}
	listProps := map[string]any{}
	noticeProps := map[string]any{}
	surface := ""
	textRank := 0
	for k, v := range b.Props {
		f := foldKey(k)
		switch {
		case f == "id":
			listProps[k] = v
		case f == "fill" || f == "stretch" || f == "grow" || f == "expand" || f == "width" || f == "height":
			// Layout verbs and sizes describe where the list sits.
			listProps[k] = v
		case noticeToneKeys[f]:
			s, _ := v.(string)
			tone, surf := splitNoticeTone(s)
			if tone != "" {
				noticeProps["Severity"] = tone
			}
			if surf != "" {
				surface = surf
			}
		case noticeTextKeys[f] > 0:
			if textRank == 0 || noticeTextKeys[f] < textRank {
				noticeProps["Body"] = v
				textRank = noticeTextKeys[f]
			}
		case noticeDismissKeys[f]:
			noticeProps["Dismissible"] = v
		default:
			noticeProps[k] = v
		}
	}
	listProps["Variant"] = layout
	if surface != "" && layout == "Stack" {
		listProps["Variant"] = layout + " " + surface
	}

	list := p.widget("NotificationList", Block{Primitive: "NotificationList", Props: listProps}, where)
	list[0].Props["MaxVisible"] = 1
	// A message with no text is a status slot the page fills at run time
	// (an error banner, a save confirmation): it starts closed, as the
	// hand-written pages' banners do, rather than painting an empty notice.
	_, hasBody := noticeProps["Body"]
	_, hasTitle := noticeProps["Title"]
	if !hasBody && !hasTitle {
		if _, ok := foldMatch("title", keysOf(noticeProps)); !ok {
			list[0].Props["Open"] = false
		}
	}

	sev, hasSev := noticeProps["Severity"].(string)
	delete(noticeProps, "Severity")
	notice := p.widget("Notice", Block{Primitive: "Notice", Props: noticeProps}, where)
	if hasSev {
		opts := p.res.enumOptions("Notice", "Severity")
		if match, ok := foldMatch("Notice"+sev, opts); ok {
			notice[0].Props["Severity"] = match
		} else if match, ok := foldMatch(sev, opts); ok {
			notice[0].Props["Severity"] = match
		} else {
			p.gap(where, GapAmbiguous, fmt.Sprintf("Notice has no severity %q; the notice kept the default (Info)", sev), opts...)
		}
	}
	list[0].Children = append(list[0].Children, notice[0])
	// A Notice holds no children; anything the block nested sits beside the
	// list, as widget() places what a childless widget cannot hold.
	return append(list, p.resolveChildren(b.Children, where)...)
}

// splitNoticeTone separates an old Alert variant name into its tone and its
// surface: "Error" → ("Error", ""), "Warning Filled" → ("Warning", "Filled").
// A bare surface word ("Outlined") has no tone.
func splitNoticeTone(s string) (tone, surface string) {
	for _, w := range strings.Fields(s) {
		switch strings.ToLower(w) {
		case "filled":
			surface = "Filled"
		case "outlined", "outline":
			surface = "Outlined"
		case "standard", "default":
		default:
			if tone == "" {
				tone = w
			}
		}
	}
	return tone, surface
}

// keysOf lists a prop map's keys, for a folded lookup of a name the block
// may have spelled in any case.
func keysOf(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
