package serverproject

// The pages of the app whose tabs have Edits.
const (
	InDesigner = ""
	InFiles    = "files"
	InWiki     = "wiki"
)

// Edits are what a page's tab held in no file when it had to go from the screen without
// the person being asked, because their sign-in ended for example. app/heldedits keeps them
// for that person. They are no part of the copy, so they do not count as Kept.
type Edits struct {
	In      string  `json:"in,omitempty"` // InDesigner, or where else the tab was
	Project *string `json:"project"`      // the folder of the page's project, nil for none
	Page    string  `json:"page"`         // the page's file
	New     bool    `json:"new"`          // the page never had a file: Page is only a name for it
	// Draft is the draft that the page is in: the project's, or the wiki's outside the
	// Designer. "" is the main version. There Page is the document's path, and Base and Mine
	// have the text of it only.
	Draft string `json:"draft,omitempty"`
	// Base are the files that the tab was loaded from, and Mine what its save would have
	// made of them. All files are relative to the project's Dir.
	Base map[string][]byte `json:"base"`
	Mine map[string][]byte `json:"mine"`
}
