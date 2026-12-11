// Package pagedesign is the garnish seam over mci's page-model service.
//
// mci runs the model and stores the rounds on a Designs ticket
// (kind = page); garnish never runs inference itself. This package holds
// the typed calls for the five mci.page.* handlers over the shared gql
// plugin transport (POST /plugin/<handler> with the user's bearer), the
// bundle and feedback records they exchange, and the thumbnail renderer
// that draws one alternative's source in-process on the CPU rasteriser at
// a fixed size and the active theme (the page-render code path, never a
// subprocess).
//
// **invariant:** thumbnails render in-process — goread.ParseSource plus
// materialisation plus a CPU surface. Nothing here shells out, and no
// request runs a model on the desktop.
package pagedesign
