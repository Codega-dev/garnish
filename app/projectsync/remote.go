package projectsync

import (
	"context"
	"errors"
	"fmt"
)

// What can go wrong between here and the server. Every error a Remote returns
// matches one of these or ErrChangedAgain (errors.Is), or is the context's.
var (
	// ErrOffline: no answer came. The request may still have been carried out.
	ErrOffline = errors.New("the server cannot be reached")
	// ErrSignedOut: nobody is signed in, or the server no longer takes the token.
	ErrSignedOut = errors.New("nobody is signed in")
	// ErrDenied: the signed-in person may not do this.
	ErrDenied = errors.New("you are not allowed to do this")
	// ErrTooOld: the server's git plugin is older than this package needs.
	ErrTooOld = errors.New("the server's git plugin is too old for projects in the browser")
	// ErrDraftGone: the draft does not exist (any more): published or discarded.
	ErrDraftGone = errors.New("the draft no longer exists")
	// ErrRefused: the server understood and said no; the message says why.
	ErrRefused = errors.New("the server refused")
	// ErrTooLarge: the request has more bytes than the server takes. Nothing was
	// carried out, and it is no use to send the same again.
	ErrTooLarge = errors.New("that is more than the server takes at once")
)

// RemoteError is a failed call: what was asked, the kind (one of the errors
// above) and the server's own words.
type RemoteError struct {
	Op      string // e.g. "git.commit"
	Kind    error
	Message string
}

// Error implements error.
func (e *RemoteError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("%s: %v", e.Op, e.Kind)
	}
	return fmt.Sprintf("%s: %v: %s", e.Op, e.Kind, e.Message)
}

// Unwrap gives the kind.
func (e *RemoteError) Unwrap() error { return e.Kind }

// Remote is the server's repository. A draft is named by its id; "" is the
// main version. A version is a file's git blob id (Version), "" for no file.
//
// **Requires:** safe for concurrent use.
// **invariant:** an answer means what it says; when the outcome is not known
// the error is ErrOffline, never a guess.
type Remote interface {
	// List lists the files whose path starts with prefix.
	List(ctx context.Context, draft, prefix string) (Listing, error)
	// ReadMany reads files by version, as many as fit in one answer.
	ReadMany(ctx context.Context, versions []string) (Contents, error)
	// Changes lists what a draft changed since it left the main version.
	Changes(ctx context.Context, draft string) ([]DraftChange, error)
	// Commit writes and removes files in one step, or none of them.
	Commit(ctx context.Context, req CommitRequest) (CommitAnswer, error)
	// Drafts lists the drafts.
	Drafts(ctx context.Context) ([]Draft, error)
	// DeleteDraft discards a draft if it is still at head.
	//
	// **On error:** nothing was deleted with ErrChangedAgain (the draft, or the
	// copy of it where the server keeps its repository, is at another commit;
	// asking again at once is no use), nor with ErrTooOld (the server knows no
	// such condition) or ErrDenied.
	DeleteDraft(ctx context.Context, draft, head string) error
	// Contains reports whether the main version has a commit in its history: a
	// draft's commit is there once the draft was published. It costs the server a
	// fetch, so it is not for asking again and again.
	//
	// **On error:** ErrTooOld or ErrDenied from a server that cannot tell. No error
	// means no.
	Contains(ctx context.Context, commit string) (bool, error)
	// Log lists the newest commits, at most limit, that changed path or something in it
	// ("." is everything), newest first. A merge that took one side as it was is not
	// there, nor what only the other side had.
	//
	// **On error:** ErrTooOld or ErrDenied from a server that does not tell.
	Log(ctx context.Context, draft, path string, limit int) ([]LoggedCommit, error)
	// Publish merges a draft into the main version and deletes it, if the
	// draft is still at head, and the main version at trunk ("" = wherever it is).
	Publish(ctx context.Context, draft, head, trunk, message string) (PublishAnswer, error)
}

// Listing is the files of one commit.
type Listing struct {
	Head  string // the commit
	Files []ListedFile
}

// ListedFile is one file of a Listing.
type ListedFile struct {
	Path    string
	Version string
	Size    int64
}

// LoggedCommit is one commit of a Log. Subject is the first paragraph of its message, in
// one line.
type LoggedCommit struct {
	ID, Subject string
}

// Contents answers ReadMany. Each version asked for is in exactly one field.
type Contents struct {
	Files    map[string][]byte
	Rest     []string // ask again for these
	TooLarge []string // too large for one answer
	Unknown  []string // the server has no such version
}

// DraftChange is one file a draft changed. Old is its version in the main
// version the draft started from, New the one in the draft.
type DraftChange struct {
	Path, Old, New string
}

// Op writes Content to Path, or removes Path, if the file's version there is
// Base ("" = there is no such file).
type Op struct {
	Path    string
	Remove  bool
	Content []byte
	Base    string
}

// CommitRequest is one commit to a draft.
type CommitRequest struct {
	Draft      string // "" starts a new draft
	NewDraft   string // the new draft's name
	ExpectHead string // when set, the draft must be at this commit
	MergeTrunk string // when set, also merge this commit of the main version in
	Message    string
	Ops        []Op // applied in order
}

// Commit answers.
const (
	Committed  = "committed"
	Stale      = "stale"       // a Base did not match; nothing was written
	Moved      = "moved"       // the draft is not at ExpectHead; nothing was written
	Conflicted = "conflict"    // MergeTrunk conflicts in files no op covers; nothing was written
	TrunkMoved = "trunk_moved" // MergeTrunk is not on the main version; nothing was written
)

// CommitAnswer answers Commit. Draft, Commit and Versions (by path, "" for a
// removed file) are set for Committed, Trunk and Files as in PublishAnswer for Conflicted.
type CommitAnswer struct {
	Status   string
	Draft    string
	Commit   string
	Versions map[string]string
	Trunk    string
	Files    []MainConflict
}

// Published is Publish's answer when it happened. The others are Moved, TrunkMoved
// and Conflicted.
const Published = "published"

// PublishAnswer answers Publish. Trunk and Files are set for Conflicted.
type PublishAnswer struct {
	Status string
	Trunk  string // the main version's commit
	Files  []MainConflict
}

// MainConflict is a file the draft and the main version both changed: its
// version where they parted, in the draft and in the main version. They are what the
// server's git has in its index: for a moved file a version may be git's own (ownTexts).
type MainConflict struct {
	Path, Base, Draft, Main string
}
