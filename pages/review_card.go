package pages

import (
	"example.com/garnish/app/fixset"

	"example.com/garnish/cards"
)

// This file builds the review card the app shows: ReviewCardFor is the
// production builder the Review page calls. Shot faces live in
// review_card_shot.go under the shots tag so the shipping binary carries
// only the builder the app calls.

// ReviewCardFor builds the review card for a fix that is (or is not) in the
// working tree. Exported so the shot harness renders the same widget the app
// does, wired the same way.
//
// inTree settles both halves at once, because on a fresh card they agree: it is
// the version you are shown, and it is what makes deciding safe. They come apart
// only later, when an instant preview rotates the display without touching the
// tree — which is why SetShowingFix no longer moves the decision.
func ReviewCardFor(fix fixset.Fix, inTree bool) *cards.ReviewCard {
	card := cards.NewReviewCard()
	card.SetFix(fix)
	card.SetShowingFix(inTree)
	card.SetDecidable(inTree)
	return card
}
