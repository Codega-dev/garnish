// Edit this file visually:
//
//	GARNISH_OPEN=wikipage/signatures_detail.glimmer.go go run ./cmd/garnish
package wikipage

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (signaturesDetail *SignaturesDetail) Build() {
	signaturesDetail.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	signaturesDetail.SetStretch(1, 0)
	wiki_signatures_status := inputs.NewLabel("wiki-signatures-status", "")
	wiki_signatures_status.Wrap = true
	signaturesDetail.AddChild(wiki_signatures_status)
	wiki_signatures_signers_caption := inputs.NewLabel("wiki-signatures-signers-caption", "Must sign")
	wiki_signatures_signers_caption.Typography = theme.UITextStyleOverline
	signaturesDetail.AddChild(wiki_signatures_signers_caption)
	wiki_signatures_signers := inputs.NewLabel("wiki-signatures-signers", "")
	wiki_signatures_signers.Wrap = true
	signaturesDetail.AddChild(wiki_signatures_signers)
	wiki_signatures_signed_caption := inputs.NewLabel("wiki-signatures-signed-caption", "Signed")
	wiki_signatures_signed_caption.Typography = theme.UITextStyleOverline
	signaturesDetail.AddChild(wiki_signatures_signed_caption)
	wiki_signatures_signed := inputs.NewLabel("wiki-signatures-signed", "")
	wiki_signatures_signed.Wrap = true
	signaturesDetail.AddChild(wiki_signatures_signed)
	wiki_signatures_waiting_caption := inputs.NewLabel("wiki-signatures-waiting-caption", "Waiting for")
	wiki_signatures_waiting_caption.Typography = theme.UITextStyleOverline
	signaturesDetail.AddChild(wiki_signatures_waiting_caption)
	wiki_signatures_waiting := inputs.NewLabel("wiki-signatures-waiting", "")
	wiki_signatures_waiting.Wrap = true
	signaturesDetail.AddChild(wiki_signatures_waiting)
	wiki_signatures_title := inputs.NewTextInput("wiki-signatures-title")
	wiki_signatures_title.SetLabel("Your title")
	wiki_signatures_title.SetStretch(1, 0)
	signaturesDetail.AddChild(wiki_signatures_title)
	wiki_signatures_actions := inputs.NewContainer("wiki-signatures-actions")
	catalog.ApplyVariant(wiki_signatures_actions, "Container", "Plain")
	wiki_signatures_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_signatures_sign := inputs.NewButton("wiki-signatures-sign", "Sign")
	catalog.ApplyVariant(wiki_signatures_sign, "Button", "Filled")
	wiki_signatures_actions.AddChild(wiki_signatures_sign)
	wiki_signatures_withdraw := inputs.NewButton("wiki-signatures-withdraw", "Withdraw")
	catalog.ApplyVariant(wiki_signatures_withdraw, "Button", "Text")
	wiki_signatures_actions.AddChild(wiki_signatures_withdraw)
	wiki_signatures_request := inputs.NewButton("wiki-signatures-request", "Ask for signatures")
	catalog.ApplyVariant(wiki_signatures_request, "Button", "Text")
	wiki_signatures_actions.AddChild(wiki_signatures_request)
	signaturesDetail.AddChild(wiki_signatures_actions)

	// Wires
	wiki_signatures_sign.SubscribeClicked(func() { signaturesDetail.run("signatures.sign") })
	wiki_signatures_withdraw.SubscribeClicked(func() { signaturesDetail.run("signatures.withdraw") })
	wiki_signatures_request.SubscribeClicked(func() { signaturesDetail.run("signatures.request") })
}
