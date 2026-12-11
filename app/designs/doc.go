// Package designs is the garnish seam over mci's design-ticket handlers for
// widget and card designs: mci.design.bundle, mci.design.revise and
// mci.design.approve over the shared gql plugin transport
// (POST /plugin/<handler> with the user's bearer). SaveBrief writes the
// Designs row's description — the brief mci sends the designer every
// round — with an updateDesigns mutation over GraphQL.
//
// mci runs the design rounds on a Designs ticket; garnish never runs
// inference. This package holds the typed calls and the design bundle they
// return: boards with their PNGs decoded, the anatomy, the round's
// questions, decisions and gaps, the running progress and the annotation
// comments (the same contract page designs use, scope kind board).
//
// **invariant:** every call decodes the {"ok": bool, ...} envelope and
// turns ok=false into an error carrying the service's text; a nil
// transport (plugin or GraphQL) fails truthfully instead of panicking.
package designs
