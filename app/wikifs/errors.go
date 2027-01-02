package wikifs

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
)

var (
	// ErrGuideRow refuses a folder in a guide, which has sections only.
	ErrGuideRow = errors.New("wiki: a guide has sections, not folders")
	// ErrNoDraft refuses a write while no draft is set. Nothing was sent.
	ErrNoDraft = errors.New("wiki: no draft is selected, so nothing can be saved")
	// ErrStale marks a *StaleError: a page changed since it was read.
	ErrStale = errors.New("wiki: the page changed since it was opened")
	// ErrMoved marks a *MovedError: the draft changed while saving.
	ErrMoved = errors.New("wiki: the draft changed while saving")
	// ErrInvalid marks an *InvalidError: the save would add errors.
	ErrInvalid = errors.New("wiki: the change would add errors")
	// ErrImagesNotMoved refuses a move that would break image links: only
	// pages can be moved, images stay where they are.
	ErrImagesNotMoved = errors.New("wiki: images cannot be moved with a page, so the move would break image links")
	// ErrSigned refuses a move of a published page that was signed: its
	// signatures are about the page at its old place, and a page may not bring
	// them along.
	ErrSigned = errors.New("wiki: the page is signed, so it cannot be moved")
	// ErrServerSwitched answers a call that was out when the server changed.
	ErrServerSwitched = errors.New("wiki: the server changed meanwhile")
	// ErrNotServed marks a *PluginError for a handler the server does not have,
	// because the plugin is older or not running.
	ErrNotServed = errors.New("wiki: the server does not offer this")
	// ErrReadOnlyStore marks a *PluginError for what the wiki cannot do because its
	// pages are kept where the plugin only reads (its server backend): it has no
	// drafts, no history and no image names of its own.
	ErrReadOnlyStore = errors.New("wiki: the wiki's pages are kept where they can only be read")
	// ErrNoImageLinks answers AddImage on a plugin from before image links, or for
	// somebody whose role is from before them. Nothing was sent.
	ErrNoImageLinks = errors.New("wiki: the server takes no images by link")
	// ErrSignedOut answers every call while there is no token. Nothing was sent.
	ErrSignedOut = errors.New("wiki: nobody is signed in")
	// ErrNotPage refuses a write of something that is no page, no guide file and no data file
	// (IsDataFile), and a rename of one to another.
	ErrNotPage = errors.New("wiki: only pages (.md, .ss), guides and data files can be written, and none can become another")
	// ErrNotUTF8 refuses bytes that are not UTF-8, which would be altered.
	ErrNotUTF8 = errors.New("wiki: the page is not valid UTF-8")
)

// The refusal codes this package acts on (omni's plugin contract).
const (
	codeNotFound   = "NOT_FOUND"
	codeNotAllowed = "NOT_ALLOWED"
)

// PluginError is a non-2xx answer from the server. It matches fs.ErrNotExist
// for a missing page (code NOT_FOUND) and fs.ErrPermission for a refusal.
type PluginError struct {
	Handler string
	Status  int
	Code    string // plugin refusal code, e.g. NOT_ALLOWED; may be ""
	Message string
}

// Error implements error.
func (e *PluginError) Error() string {
	return fmt.Sprintf("%s: %d: %s", e.Handler, e.Status, e.Message)
}

// Is matches the io/fs sentinels.
func (e *PluginError) Is(target error) bool {
	switch target {
	case fs.ErrNotExist:
		return e.Code == codeNotFound
	case ErrNotServed:
		return e.Status == http.StatusServiceUnavailable
	case ErrReadOnlyStore:
		// The plugin gives this no code; the words are its errDraftsNeedGit.
		return e.Status == http.StatusBadGateway && strings.Contains(e.Message, "needs the git backend")
	case fs.ErrPermission:
		return e.Status == http.StatusForbidden || e.Code == codeNotAllowed
	}
	return false
}

// StaleFile is one page whose base version no longer matches. BaseVersion ""
// means the save would have created it; CurrentVersion "" means it is gone.
type StaleFile struct {
	Path           string // FS path
	BaseVersion    string
	CurrentVersion string
}

// StaleError is a save refused because pages changed. Nothing was written. It
// matches ErrStale, and fs.ErrExist when every page only stood in the way of a
// create.
type StaleError struct {
	Draft string
	Files []StaleFile
}

// Error implements error.
func (e *StaleError) Error() string {
	paths := make([]string, len(e.Files))
	for i, f := range e.Files {
		paths[i] = f.Path
	}
	return ErrStale.Error() + ": " + strings.Join(paths, ", ")
}

// Is matches ErrStale and fs.ErrExist.
func (e *StaleError) Is(target error) bool {
	if target == fs.ErrExist {
		for _, f := range e.Files {
			if f.BaseVersion != "" || f.CurrentVersion == "" {
				return false
			}
		}
		return len(e.Files) > 0
	}
	return target == ErrStale
}

// MovedError is a save refused because the draft kept moving. Nothing was
// written; saving again is safe. It matches ErrMoved.
type MovedError struct {
	Draft, Head string
}

// Error implements error.
func (e *MovedError) Error() string { return ErrMoved.Error() }

// Is matches ErrMoved.
func (e *MovedError) Is(target error) bool { return target == ErrMoved }

// Anchor locates a finding within its page.
type Anchor struct {
	Kind       string `json:"kind"`
	Key        string `json:"key"`
	Target     string `json:"target"`
	Occurrence int    `json:"occurrence"`
}

// Fix is one offered repair.
type Fix struct {
	Label   string `json:"label"`
	Replace string `json:"replace"`
}

// Finding is one problem the plugin's validator reports. Path is an FS path.
type Finding struct {
	Path     string `json:"path"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
	Code     string `json:"code"`
	Anchor   Anchor `json:"anchor"`
	Fixes    []Fix  `json:"fixes"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
	New      bool   `json:"new"`
}

// FileFindings are one page's findings.
type FileFindings struct {
	Path     string    `json:"path"`
	Findings []Finding `json:"findings"`
}

// Counts totals a change's findings.
type Counts struct {
	Errors    int `json:"errors"`
	Warnings  int `json:"warnings"`
	NewErrors int `json:"new_errors"`
}

// InvalidError is a save refused because it would add errors. Nothing was
// written. It matches ErrInvalid, and ErrImagesNotMoved when a move would
// leave an image behind.
type InvalidError struct {
	Draft, Head    string
	NewErrors      []Finding
	Diagnostics    []FileFindings
	Counts         Counts
	ImagesNotMoved bool
}

// Error implements error.
func (e *InvalidError) Error() string {
	msg := ErrInvalid.Error()
	if len(e.NewErrors) > 0 {
		f := e.NewErrors[0]
		msg += fmt.Sprintf(": %s: %s", f.Path, f.Message)
		if n := len(e.NewErrors) - 1; n > 0 {
			msg += fmt.Sprintf(" (and %d more)", n)
		}
	}
	if e.ImagesNotMoved {
		msg += "; " + ErrImagesNotMoved.Error()
	}
	return msg
}

// Is matches ErrInvalid and ErrImagesNotMoved.
func (e *InvalidError) Is(target error) bool {
	return target == ErrInvalid || (target == ErrImagesNotMoved && e.ImagesNotMoved)
}

// SaveResult is an accepted save. Versions maps each touched FS path to its new
// version, "" for a removed page. Pushed false means the commit has not reached
// the origin yet.
type SaveResult struct {
	Draft    string
	Commit   string
	Created  bool
	Pushed   bool
	Versions map[string]string
	// Reviews are the comments and suggestions of the pages whose reviews the
	// save changed or moved, by path, as stored after it.
	Reviews map[string]ReviewState
	// ReviewError says why no review was written, "" when they were or there was
	// nothing to write. The pages themselves are saved.
	ReviewError string
	Diagnostics []FileFindings
	Counts      Counts
}
